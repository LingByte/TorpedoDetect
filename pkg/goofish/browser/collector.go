package browser

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/LingByte/TorpedoDetect/pkg/goofish"
	"github.com/LingByte/TorpedoDetect/pkg/goofish/parse"
	"github.com/LingByte/TorpedoDetect/pkg/goofish/session"
)

// Collector implements goofish.Collector via a logged-in browser session.
type Collector struct {
	session *session.Session
	// MaxEnrich caps EnrichDetails work per call (<=0 → 30).
	MaxEnrich int
}

// New wraps a session as a Collector.
func New(sess *session.Session) *Collector {
	return &Collector{session: sess}
}

// Session exposes the underlying session.
func (c *Collector) Session() *session.Session { return c.session }

func (c *Collector) Name() string { return "goofish" }

// Search returns list cards only (no detail round-trip).
func (c *Collector) Search(ctx context.Context, q goofish.Query) ([]goofish.Item, error) {
	if c.session == nil {
		return nil, goofish.ErrBrowser
	}

	var all []goofish.Item
	err := c.session.WithLock(func() error {
		if err := c.session.CheckGate(); err != nil {
			return err
		}
		if err := c.session.EnsureReady(); err != nil {
			return err
		}
		if err := c.session.RequireLogin(); err != nil {
			return err
		}

		pages := q.Pages
		if pages < 1 {
			pages = 1
		}
		if pages > 5 {
			pages = 5
		}

		searchURL := "https://www.goofish.com/search?q=" + url.QueryEscape(q.Keyword)
		c.session.Throttle()
		if err := c.session.Navigate(searchURL, 45*time.Second); err != nil {
			return err
		}

		seen := map[string]struct{}{}
		for page := 1; page <= pages; page++ {
			select {
			case <-ctx.Done():
				return ctx.Err()
			default:
			}

			var items []goofish.Item
			var err error
			var raw []byte
			for attempt := 0; attempt < 3; attempt++ {
				if attempt > 0 {
					backoff := time.Duration(1<<uint(attempt-1)) * 2 * time.Second
					time.Sleep(backoff)
					c.session.Throttle()
				}
				raw, err = c.requestSearchPage(q, page)
				if err != nil {
					continue
				}
				items, _, _, err = parse.ParseSearchResponse(raw)
				if err == nil || (!errors.Is(err, goofish.ErrTimeout) && !goofish.IsRiskErr(err)) {
					break
				}
				if goofish.IsRiskErr(err) {
					break
				}
			}
			if err != nil {
				switch {
				case goofish.IsRiskErr(err):
					vurl := c.session.ApplyRiskFromRaw(15*time.Minute, raw)
					return goofish.WrapRisk(err, vurl)
				case errors.Is(err, goofish.ErrTimeout):
					c.session.ApplyCooldown(5 * time.Minute)
				}
				return err
			}
			for _, it := range items {
				if _, ok := seen[it.ItemID]; ok {
					continue
				}
				if !matchQuery(it, q) {
					continue
				}
				seen[it.ItemID] = struct{}{}
				all = append(all, it)
			}
			if len(items) == 0 {
				break
			}
		}
		return nil
	})
	return all, err
}

func matchQuery(it goofish.Item, q goofish.Query) bool {
	if q.Region != "" && !strings.Contains(it.Location, q.Region) {
		return false
	}
	// Condition is often empty on list cards; only drop when we know it mismatches.
	if q.Condition != "" && it.Condition != "" && !strings.Contains(it.Condition, q.Condition) {
		return false
	}
	return true
}

var _ goofish.Collector = (*Collector)(nil)
