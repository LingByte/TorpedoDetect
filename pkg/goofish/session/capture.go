package session

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
)

// CaptureNetworkJSON navigates to pageURL and returns the first response body
// whose URL contains urlContains. Call under WithLock.
func (s *Session) CaptureNetworkJSON(pageURL, urlContains string, navTimeout, waitTimeout time.Duration) ([]byte, bool) {
	if s.tabCtx == nil || s.tabCtx.Err() != nil {
		if err := s.reviveTabLocked(homeURL); err != nil {
			return nil, false
		}
	}
	if navTimeout <= 0 {
		navTimeout = 35 * time.Second
	}
	if waitTimeout <= 0 {
		waitTimeout = 12 * time.Second
	}

	rawCh := make(chan []byte, 1)
	var done atomic.Bool
	var wantIDs sync.Map

	chromedp.ListenTarget(s.tabCtx, func(ev any) {
		if done.Load() {
			return
		}
		switch e := ev.(type) {
		case *network.EventResponseReceived:
			if strings.Contains(e.Response.URL, urlContains) {
				wantIDs.Store(e.RequestID, struct{}{})
			}
		case *network.EventLoadingFinished:
			if _, ok := wantIDs.Load(e.RequestID); !ok {
				return
			}
			reqID := e.RequestID
			go func() {
				var body []byte
				err := chromedp.Run(s.tabCtx, chromedp.ActionFunc(func(ctx context.Context) error {
					b, err := network.GetResponseBody(reqID).Do(ctx)
					if err != nil {
						return err
					}
					body = b
					return nil
				}))
				if err != nil || len(body) == 0 || done.Load() {
					return
				}
				select {
				case rawCh <- body:
				default:
				}
			}()
		}
	})

	_ = s.runTab(navTimeout,
		network.Enable(),
		chromedp.Navigate(pageURL),
		chromedp.WaitReady("body", chromedp.ByQuery),
		chromedp.Sleep(1500*time.Millisecond),
	)

	timer := time.NewTimer(waitTimeout)
	defer timer.Stop()
	select {
	case raw := <-rawCh:
		done.Store(true)
		return unwrapCaptureJSON(raw), true
	case <-timer.C:
		done.Store(true)
		return nil, false
	}
}

func unwrapCaptureJSON(raw []byte) []byte {
	raw = []byte(strings.TrimSpace(string(raw)))
	if len(raw) >= 2 && raw[0] == '"' {
		var s string
		if err := json.Unmarshal(raw, &s); err == nil {
			s = strings.TrimSpace(s)
			if strings.HasPrefix(s, "{") || strings.HasPrefix(s, "[") {
				return []byte(s)
			}
		}
	}
	return raw
}
