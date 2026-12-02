// Copyright (c) 2026 lingbyte. All rights reserved.

package goofish

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/LingByte/TorpedoDetect/internal/radar/collect"
	"github.com/LingByte/TorpedoDetect/pkg/common/logger"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"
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
	if err := c.session.runTab(45*time.Second,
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
	return all, nil
}

// EnrichDetails implements collect.Collector — separate from Search, slow & throttled.
func (c *Collector) EnrichDetails(ctx context.Context, items []collect.Item) error {
	if c.session == nil {
		return ErrBrowser
	}
	if len(items) == 0 {
		return nil
	}
	c.session.mu.Lock()
	defer c.session.mu.Unlock()

	if time.Now().Before(c.session.cooldownUntil) {
		return fmt.Errorf("%w until %s", ErrRiskControl, c.session.cooldownUntil.Format(time.RFC3339))
	}
	if err := c.session.ensureBrowser(c.session.cfg.Headless); err != nil {
		return err
	}
	// Detail mtop needs goofish page with lib.mtop; home is enough.
	c.session.throttle()
	if err := c.session.runTab(30*time.Second,
		chromedp.Navigate(homeURL),
		chromedp.WaitReady("body", chromedp.ByQuery),
		chromedp.Sleep(1500*time.Millisecond),
	); err != nil {
		return fmt.Errorf("%w: detail warm-up: %v", ErrBrowser, err)
	}
	c.enrichEngagement(ctx, homeURL, items)
	return nil
}

// enrichEngagement calls mtop.taobao.idle.pc.detail for want/browse/desc/images.
// Caps work per scan; uses a longer gap than search to reduce风控.
func (c *Collector) enrichEngagement(ctx context.Context, searchURL string, items []collect.Item) {
	const maxEnrich = 15
	n := len(items)
	if n > maxEnrich {
		n = maxEnrich
	}
	revived := false
	for i := 0; i < n; i++ {
		if err := ctx.Err(); err != nil {
			logger.Lg.Info("goofish detail enrich stopped",
				zap.Error(err), zap.Int("filled", i), zap.Int("total", n))
			return
		}
		if items[i].Description != "" && items[i].WantCount > 0 {
			continue
		}
		c.session.throttleDetail()
		detail, err := c.fetchItemDetail(items[i].ItemID)
		if err != nil && isContextDead(err) {
			if !revived {
				nav := searchURL
				if nav == "" {
					nav = homeURL
				}
				if rerr := c.session.reviveTabLocked(nav); rerr != nil {
					logger.Lg.Warn("goofish detail enrich aborted (tab dead)",
						zap.Error(err), zap.NamedError("revive", rerr))
					return
				}
				revived = true
				detail, err = c.fetchItemDetail(items[i].ItemID)
			} else {
				logger.Lg.Warn("goofish detail enrich aborted after revive",
					zap.String("itemId", items[i].ItemID), zap.Error(err))
				return
			}
		}
		if err != nil {
			logger.Lg.Warn("goofish detail enrich skipped",
				zap.String("itemId", items[i].ItemID),
				zap.Error(err),
			)
			continue
		}
		applyItemDetail(&items[i], detail)
	}
}

func applyItemDetail(it *collect.Item, d itemDetail) {
	if d.WantCount > 0 {
		it.WantCount = d.WantCount
	}
	if d.BrowseCount > 0 {
		it.BrowseCount = d.BrowseCount
	}
	if d.CollectCount > 0 {
		it.CollectCount = d.CollectCount
	}
	if d.Title != "" {
		it.Title = d.Title
	}
	if d.Description != "" {
		it.Description = d.Description
	}
	if d.Price > 0 {
		it.Price = d.Price
	}
	if d.OriginalPrice > 0 {
		it.OriginalPrice = d.OriginalPrice
	}
	if d.Condition != "" {
		it.Condition = d.Condition
	}
	if d.Location != "" {
		it.Location = d.Location
	}
	if d.SellerNick != "" {
		it.SellerNick = d.SellerNick
	}
	if d.SellerID != "" {
		it.SellerID = d.SellerID
	}
	if d.ImageURL != "" {
		it.ImageURL = d.ImageURL
	}
	if len(d.ImageURLs) > 0 {
		it.ImageURLs = d.ImageURLs
	}
	if d.Category != "" {
		it.Category = d.Category
	}
	now := time.Now()
	it.DetailFetchedAt = &now
}

func isContextDead(err error) bool {
	return errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) ||
		(err != nil && strings.Contains(err.Error(), "context canceled"))
}

func (c *Collector) fetchItemDetail(itemID string) (itemDetail, error) {
	// mtop often rejects with the response object itself (has .ret), not an Error.
	js := fmt.Sprintf(`
(() => {
  const itemId = %q;
  const packFail = (e) => {
    if (e && (Array.isArray(e.ret) || e.data != null)) return e;
    let msg = 'unknown';
    try {
      if (e == null) msg = 'null';
      else if (typeof e === 'string') msg = e;
      else if (typeof e === 'object') msg = e.message || e.msg || (Array.isArray(e.ret) ? e.ret.join(',') : JSON.stringify(e));
      else msg = String(e);
    } catch (_) { msg = 'stringify_failed'; }
    return {ret:['FAIL::' + msg], data:{}};
  };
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
        type: 'GET',
        dataType: 'json',
        timeout: 20000,
        data: { itemId: String(itemId), needFlash: false }
      }).then((resp) => done(resp || {})).catch((e) => done(packFail(e)));
    });
  });
})()
`, itemID)

	var result any
	if err := c.session.runTab(25*time.Second, chromedp.Evaluate(js, &result, func(p *runtime.EvaluateParams) *runtime.EvaluateParams {
		return p.WithAwaitPromise(true)
	})); err != nil {
		return itemDetail{}, err
	}
	raw, err := normalizeEvaluateResult(result)
	if err != nil {
		return itemDetail{}, err
	}
	return parseItemDetail(raw)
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
      const packFail = (e) => {
        if (e && (Array.isArray(e.ret) || e.data != null)) return e;
        let msg = 'unknown';
        try {
          if (e == null) msg = 'null';
          else if (typeof e === 'string') msg = e;
          else if (typeof e === 'object') msg = e.message || e.msg || (Array.isArray(e.ret) ? e.ret.join(',') : JSON.stringify(e));
          else msg = String(e);
        } catch (_) { msg = 'stringify_failed'; }
        return {ret:['FAIL::' + msg], data:{}};
      };
      window.lib.mtop.request({
        api: 'mtop.taobao.idlemtopsearch.pc.search',
        v: '1.0',
        type: 'post',
        dataType: 'json',
        data: payload
      }).then((resp) => done(resp || {})).catch((err) => done(packFail(err)));
    });
  });
})()
`, string(payloadJSON))

	var result any
	if err := c.session.runTab(45*time.Second, chromedp.Evaluate(js, &result, func(p *runtime.EvaluateParams) *runtime.EvaluateParams {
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
