// Copyright (c) 2026 lingbyte. All rights reserved.

package goofish

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"
	"github.com/LingByte/TorpedoDetect/internal/radar/collect"
	"github.com/LingByte/TorpedoDetect/pkg/common/logger"
	"go.uber.org/zap"
)

// Collector fetches public Goofish listings via a page-driven browser session.
// It warms the search page, then calls window.lib.mtop.request in-page
// (signatures are produced by the site itself; no hand-rolled bypass).
type Collector struct {
	session *Session
}

// NewCollector wraps a Session as a collect.Collector.
func NewCollector(session *Session) *Collector {
	return &Collector{session: session}
}

func (c *Collector) Name() string { return "goofish" }

// Search implements collect.Collector.
func (c *Collector) Search(ctx context.Context, q collect.Query) ([]collect.Item, error) {
	if c.session == nil {
		return nil, ErrBrowser
	}
	c.session.mu.Lock()
	defer c.session.mu.Unlock()

	if time.Now().Before(c.session.cooldownUntil) {
		return nil, fmt.Errorf("%w until %s", ErrRiskControl, c.session.cooldownUntil.Format(time.RFC3339))
	}
	if err := c.session.ensureBrowser(c.session.cfg.Headless); err != nil {
		return nil, err
	}
	if cookies, err := c.session.readCookies(false); err == nil {
		if _, ok := parseAccountFromCookies(cookies); !ok {
			return nil, ErrNotLoggedIn
		}
	}

	pages := q.Pages
	if pages < 1 {
		pages = 1
	}
	if pages > 5 {
		pages = 5
	}

	searchURL := "https://www.goofish.com/search?q=" + url.QueryEscape(q.Keyword)
	logger.Lg.Info("goofish search warm-up", zap.String("url", searchURL))
	c.session.throttle()
	if err := chromedp.Run(c.session.tabCtx,
		chromedp.Navigate(searchURL),
		chromedp.WaitReady("body", chromedp.ByQuery),
		chromedp.Sleep(2*time.Second),
	); err != nil {
		return nil, fmt.Errorf("%w: navigate: %v", ErrBrowser, err)
	}

	var all []collect.Item
	seen := map[string]struct{}{}
	for page := 1; page <= pages; page++ {
		select {
		case <-ctx.Done():
			return all, ctx.Err()
		default:
		}
		c.session.throttle()
		raw, err := c.requestSearchPage(ctx, q, page)
		if err != nil {
			return all, err
		}
		items, ret, err := ParseSearchResponse(raw)
		if err != nil {
			switch {
			case err == ErrRiskControl || err == ErrNeedCaptcha || err == ErrRateLimited:
				c.session.markCooldown(15 * time.Minute)
				logger.Lg.Warn("goofish stopped by platform", zap.Error(err), zap.String("ret", ret))
			case err == ErrSessionExpired:
				logger.Lg.Warn("goofish session expired", zap.String("ret", ret))
			}
			return all, err
		}
		for _, it := range items {
			if _, ok := seen[it.ItemID]; ok {
				continue
			}
			seen[it.ItemID] = struct{}{}
			all = append(all, it)
		}
		if len(items) == 0 {
			break
		}
	}

	// Search cards usually lack want/browse; fill from item detail mtop.
	c.enrichEngagement(ctx, all)
	return all, nil
}

// enrichEngagement calls mtop.taobao.idle.pc.detail for want/browse/collect.
// Caps work per scan to avoid hammering the platform.
func (c *Collector) enrichEngagement(ctx context.Context, items []collect.Item) {
	const maxEnrich = 30
	n := len(items)
	if n > maxEnrich {
		n = maxEnrich
	}
	for i := 0; i < n; i++ {
		select {
		case <-ctx.Done():
			return
		default:
		}
		if items[i].WantCount > 0 && items[i].BrowseCount > 0 {
			continue
		}
		c.session.throttle()
		want, browse, favor, err := c.fetchItemEngagement(items[i].ItemID)
		if err != nil {
			logger.Lg.Debug("goofish detail enrich skipped",
				zap.String("itemId", items[i].ItemID),
				zap.Error(err),
			)
			continue
		}
		if want > 0 {
			items[i].WantCount = want
		}
		if browse > 0 {
			items[i].BrowseCount = browse
		}
		if favor > 0 {
			items[i].CollectCount = favor
		}
	}
}

func (c *Collector) fetchItemEngagement(itemID string) (want, browse, favor int, err error) {
	js := fmt.Sprintf(`
(() => {
  const itemId = %q;
  return new Promise((resolve) => {
    const done = (obj) => resolve(JSON.stringify(obj || {}));
    const waitMtop = (deadline) => {
      if (window.lib && window.lib.mtop && typeof window.lib.mtop.request === 'function') {
        return Promise.resolve(true);
      }
      if (Date.now() > deadline) return Promise.resolve(false);
      return new Promise((r) => setTimeout(r, 250)).then(() => waitMtop(deadline));
    };
    waitMtop(Date.now() + 8000).then((ok) => {
      if (!ok) {
        done({ret:['FAIL::mtop_unavailable'], data:{}});
        return;
      }
      window.lib.mtop.request({
        api: 'mtop.taobao.idle.pc.detail',
        v: '1.0',
        type: 'get',
        dataType: 'json',
        data: { itemId }
      }).then((resp) => done(resp)).catch((e) => {
        done({ret:['FAIL::' + String((e && (e.message || e.msg)) || e || 'unknown')], data:{}});
      });
    });
  });
})()
`, itemID)

	var result any
	runCtx, cancel := context.WithTimeout(c.session.tabCtx, 25*time.Second)
	defer cancel()
	if err := chromedp.Run(runCtx, chromedp.Evaluate(js, &result, func(p *runtime.EvaluateParams) *runtime.EvaluateParams {
		return p.WithAwaitPromise(true)
	})); err != nil {
		return 0, 0, 0, err
	}
	raw, err := normalizeEvaluateResult(result)
	if err != nil {
		return 0, 0, 0, err
	}
	return parseDetailEngagement(raw)
}

func (c *Collector) requestSearchPage(ctx context.Context, q collect.Query, page int) ([]byte, error) {
	payload := buildSearchPayload(q, page)
	payloadJSON, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	js := fmt.Sprintf(`
(() => {
  const payload = %s;
  return new Promise((resolve) => {
    const done = (obj) => resolve(JSON.stringify(obj || {}));
    const waitMtop = (deadline) => {
      if (window.lib && window.lib.mtop && typeof window.lib.mtop.request === 'function') {
        return Promise.resolve(true);
      }
      if (Date.now() > deadline) return Promise.resolve(false);
      return new Promise((r) => setTimeout(r, 250)).then(() => waitMtop(deadline));
    };
    waitMtop(Date.now() + 12000).then((ok) => {
      if (!ok) {
        done({ret:['FAIL::mtop_unavailable'], data:{}});
        return;
      }
      window.lib.mtop.request({
        api: 'mtop.taobao.idlemtopsearch.pc.search',
        v: '1.0',
        type: 'post',
        dataType: 'json',
        data: payload
      }).then((resp) => done(resp)).catch((err) => {
        done({ret:['FAIL::' + String((err && (err.message || err.msg)) || err || 'unknown')], data:{}});
      });
    });
  });
})()
`, string(payloadJSON))

	var result any
	runCtx, cancel := context.WithTimeout(c.session.tabCtx, 45*time.Second)
	defer cancel()
	if err := chromedp.Run(runCtx, chromedp.Evaluate(js, &result, func(p *runtime.EvaluateParams) *runtime.EvaluateParams {
		return p.WithAwaitPromise(true)
	})); err != nil {
		return nil, fmt.Errorf("%w: mtop evaluate: %v", ErrBrowser, err)
	}
	raw, err := normalizeEvaluateResult(result)
	if err != nil {
		return nil, err
	}
	if len(bytesTrimSpace(raw)) == 0 {
		return nil, fmt.Errorf("%w: empty mtop response", ErrBrowser)
	}
	return raw, nil
}

func normalizeEvaluateResult(result any) ([]byte, error) {
	switch v := result.(type) {
	case nil:
		return nil, fmt.Errorf("%w: nil mtop response", ErrBrowser)
	case string:
		return []byte(v), nil
	case []byte:
		return v, nil
	default:
		b, err := json.Marshal(v)
		if err != nil {
			return nil, fmt.Errorf("%w: marshal mtop response: %v", ErrBrowser, err)
		}
		return b, nil
	}
}

func bytesTrimSpace(b []byte) []byte {
	return []byte(strings.TrimSpace(string(b)))
}

func buildSearchPayload(q collect.Query, page int) map[string]any {
	filter := "quickFilter:filterPersonal;"
	if q.MinPrice != nil || q.MaxPrice != nil {
		lo := "undefined"
		hi := "undefined"
		if q.MinPrice != nil {
			lo = fmt.Sprintf("%.0f", *q.MinPrice)
		}
		if q.MaxPrice != nil {
			hi = fmt.Sprintf("%.0f", *q.MaxPrice)
		}
		filter = fmt.Sprintf("priceRange:%s,%s;quickFilter:filterPersonal;", lo, hi)
	}
	return map[string]any{
		"pageNumber":         page,
		"keyword":            q.Keyword,
		"fromFilter":         true,
		"rowsPerPage":        30,
		"sortField":          "create",
		"sortValue":          "desc",
		"propValueStr":       map[string]any{"searchFilter": filter},
		"searchReqFromPage":  "pcSearch",
		"extraFilterValue":   "{}",
		"userPositionJson":   "{}",
	}
}

// Session exposes the underlying session for login/status handlers.
func (c *Collector) Session() *Session { return c.session }
