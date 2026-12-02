// Copyright (c) 2026 lingbyte. All rights reserved.

package goofish

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/LingByte/TorpedoDetect/internal/radar/collect"
	"github.com/LingByte/TorpedoDetect/pkg/common/logger"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"
	"go.uber.org/zap"
)

// Collector fetches public Goofish listings via a page-driven browser session.
// It warms the search page, then calls window.lib.mtop.request in-page
// (signatures are produced by the site itself; no hand-rolled bypass).
type Collector struct {
	session   *Session
	MaxEnrich int // 0 = default 30
}

// NewCollector wraps a Session as a collect.Collector.
func NewCollector(session *Session) *Collector {
	return &Collector{session: session, MaxEnrich: 30}
}

func (c *Collector) Name() string { return "goofish" }

// Search implements collect.Collector.
func (c *Collector) Search(ctx context.Context, q collect.Query) ([]collect.Item, error) {
	if c.session == nil {
		return nil, ErrBrowser
	}
	c.session.mu.Lock()
	defer c.session.mu.Unlock()

	if c.session.needVerify {
		return nil, ErrNeedCaptcha
	}
	if time.Now().Before(c.session.cooldownUntil) {
		return nil, fmt.Errorf("%w until %s", ErrRiskControl, c.session.cooldownUntil.Format(time.RFC3339))
	}
	clearProfileLocks(c.session.cfg.ProfileDir)
	if err := c.session.ensureBrowser(c.session.cfg.Headless); err != nil {
		time.Sleep(400 * time.Millisecond)
		clearProfileLocks(c.session.cfg.ProfileDir)
		if err2 := c.session.ensureBrowser(c.session.cfg.Headless); err2 != nil {
			return nil, err2
		}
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
	skippedTotal := 0
	for page := 1; page <= pages; page++ {
		select {
		case <-ctx.Done():
			return all, ctx.Err()
		default:
		}
		var items []collect.Item
		var ret string
		var skipped int
		var err error
		var raw []byte
		for attempt := 0; attempt < 3; attempt++ {
			if attempt > 0 {
				backoff := time.Duration(1<<uint(attempt-1)) * 2 * time.Second
				logger.Lg.Warn("goofish search retry",
					zap.Int("page", page), zap.Int("attempt", attempt+1),
					zap.Duration("backoff", backoff), zap.Error(err))
				time.Sleep(backoff)
				c.session.throttle()
			}
			raw, err = c.requestSearchPage(ctx, q, page)
			if err != nil {
				continue
			}
			items, ret, skipped, err = ParseSearchResponse(raw)
			if err == nil || (!errors.Is(err, ErrTimeout) && !IsRiskErr(err)) {
				break
			}
			if IsRiskErr(err) {
				break
			}
		}
		if err != nil {
			switch {
			case IsRiskErr(err):
				c.session.markRiskLocked(15*time.Minute, ExtractVerifyURL(raw))
				logger.Lg.Warn("goofish stopped by platform", zap.Error(err), zap.String("ret", ret))
			case errors.Is(err, ErrTimeout):
				c.session.markCooldown(5 * time.Minute)
				logger.Lg.Warn("goofish search timeout exhausted", zap.Error(err), zap.String("ret", ret))
			case errors.Is(err, ErrSessionExpired):
				logger.Lg.Warn("goofish session expired", zap.String("ret", ret))
			}
			return all, err
		}
		if skipped > 0 {
			skippedTotal += skipped
			logger.Lg.Warn("goofish search skipped unmapped cards",
				zap.Int("page", page), zap.Int("skipped", skipped), zap.Int("ok", len(items)))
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
	if skippedTotal > 0 && logger.Lg != nil {
		logger.Lg.Info("goofish search card skip summary", zap.Int("skipped", skippedTotal), zap.Int("items", len(all)))
	}
	return all, nil
}

// EnrichDetails implements collect.Collector — separate from Search, slow & throttled.
func (c *Collector) EnrichDetails(ctx context.Context, items []collect.Item, onProgress collect.EnrichProgress) error {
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
	// Per-item navigation happens inside fetchItemDetail; just ensure browser is up.
	logger.Lg.Info("goofish detail enrich start", zap.Int("items", len(items)))
	c.enrichEngagement(ctx, homeURL, items, onProgress)
	return nil
}

// enrichEngagement calls mtop.taobao.idle.pc.detail for want/browse/desc/images.
// Caps work per scan; uses a longer gap than search to reduce风控.
func (c *Collector) enrichEngagement(ctx context.Context, searchURL string, items []collect.Item, onProgress collect.EnrichProgress) {
	maxEnrich := c.MaxEnrich
	if maxEnrich <= 0 {
		maxEnrich = 30
	}
	n := len(items)
	if n > maxEnrich {
		n = maxEnrich
	}
	revivesLeft := 3
	for i := 0; i < n; i++ {
		if err := ctx.Err(); err != nil {
			logger.Lg.Info("goofish detail enrich stopped",
				zap.Error(err), zap.Int("filled", i), zap.Int("total", n))
			return
		}
		if items[i].Description != "" && items[i].WantCount > 0 {
			if onProgress != nil {
				onProgress(items[i], i, n, true)
			}
			continue
		}
		logger.Lg.Info("goofish detail enrich item",
			zap.Int("i", i+1), zap.Int("total", n), zap.String("itemId", items[i].ItemID))
		c.session.throttleDetail()
		detail, err := c.fetchItemDetailWithRetry(items[i].ItemID, 2)
		if err != nil && isContextDead(err) && revivesLeft > 0 {
			nav := searchURL
			if nav == "" {
				nav = homeURL
			}
			revivesLeft--
			if rerr := c.session.reviveTabLocked(nav); rerr != nil {
				logger.Lg.Warn("goofish detail enrich aborted (tab dead)",
					zap.Error(err), zap.NamedError("revive", rerr))
				if onProgress != nil {
					onProgress(items[i], i, n, false)
				}
				return
			}
			detail, err = c.fetchItemDetailWithRetry(items[i].ItemID, 1)
		}
		if err != nil {
			if IsRiskErr(err) {
				c.session.markRiskLocked(15*time.Minute, c.session.verifyURL)
				logger.Lg.Warn("goofish detail enrich stopped by platform",
					zap.String("itemId", items[i].ItemID), zap.Error(err))
				if onProgress != nil {
					onProgress(items[i], i, n, false)
				}
				return
			}
			logger.Lg.Warn("goofish detail enrich skipped",
				zap.String("itemId", items[i].ItemID),
				zap.Error(err),
			)
			if onProgress != nil {
				onProgress(items[i], i, n, false)
			}
			continue
		}
		applyItemDetail(&items[i], detail)
		ok := items[i].DetailFetchedAt != nil || items[i].Description != "" || items[i].WantCount > 0
		if !ok {
			logger.Lg.Warn("goofish detail empty payload",
				zap.String("itemId", items[i].ItemID),
				zap.String("title", detail.Title),
				zap.Int("want", detail.WantCount),
				zap.Int("descLen", len([]rune(detail.Description))),
			)
		}
		if onProgress != nil {
			onProgress(items[i], i, n, ok)
		}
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
	// Only mark fetched when we actually got engagement or body; empty shells should retry.
	if d.Description != "" || d.WantCount > 0 || d.BrowseCount > 0 || len(d.ImageURLs) > 0 || d.Title != "" {
		now := time.Now()
		it.DetailFetchedAt = &now
	}
}

func isContextDead(err error) bool {
	return errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) ||
		(err != nil && strings.Contains(err.Error(), "context canceled"))
}

func (c *Collector) fetchItemDetailWithRetry(itemID string, retries int) (itemDetail, error) {
	if retries < 0 {
		retries = 0
	}
	var last error
	for attempt := 0; attempt <= retries; attempt++ {
		if attempt > 0 {
			backoff := time.Duration(attempt) * 2 * time.Second
			logger.Lg.Info("goofish detail retry",
				zap.String("itemId", itemID),
				zap.Int("attempt", attempt+1),
				zap.Duration("backoff", backoff),
			)
			time.Sleep(backoff)
			c.session.throttleDetail()
		}
		d, err := c.fetchItemDetail(itemID)
		if err == nil {
			return d, nil
		}
		last = err
		if !errors.Is(err, ErrTimeout) && !isContextDead(err) {
			return itemDetail{}, err
		}
	}
	return itemDetail{}, last
}

func (c *Collector) fetchItemDetail(itemID string) (itemDetail, error) {
	// Prefer the detail response the item page fires itself (correct type/spm/sign).
	// Manual lib.mtop with type=GET often comes back as TIMEOUT::接口超时.
	itemURL := "https://www.goofish.com/item?id=" + url.QueryEscape(itemID)
	c.session.throttle()

	if raw, ok := c.captureDetailFromItemPage(itemID, itemURL); ok {
		d, err := parseItemDetail(raw)
		if err == nil {
			return d, nil
		}
		if IsRiskErr(err) {
			c.session.markRiskLocked(15*time.Minute, ExtractVerifyURL(raw))
			logger.Lg.Warn("goofish detail page-capture blocked",
				zap.String("itemId", itemID),
				zap.Error(err),
				zap.String("raw", truncateRunes(string(raw), 400)),
			)
			return itemDetail{}, err
		}
		if !errors.Is(err, ErrTimeout) {
			logger.Lg.Warn("goofish detail page-capture parse failed",
				zap.String("itemId", itemID),
				zap.Error(err),
				zap.String("raw", truncateRunes(string(raw), 400)),
			)
			return itemDetail{}, err
		}
		logger.Lg.Warn("goofish detail page-capture timeout, falling back to mtop post",
			zap.String("itemId", itemID), zap.Error(err))
	}

	raw, err := c.requestDetailMtop(itemID)
	if err != nil {
		return itemDetail{}, err
	}
	d, err := parseItemDetail(raw)
	if err != nil {
		if IsRiskErr(err) {
			c.session.markRiskLocked(15*time.Minute, ExtractVerifyURL(raw))
		}
		if errors.Is(err, ErrTimeout) {
			logger.Lg.Warn("goofish detail timeout",
				zap.String("itemId", itemID),
				zap.Error(err),
			)
		} else {
			logger.Lg.Warn("goofish detail parse failed",
				zap.String("itemId", itemID),
				zap.Error(err),
				zap.String("raw", truncateRunes(string(raw), 400)),
			)
		}
		return itemDetail{}, err
	}
	return d, nil
}

// captureDetailFromItemPage navigates to the item URL and sniffs idle.pc.detail traffic.
func (c *Collector) captureDetailFromItemPage(itemID, itemURL string) ([]byte, bool) {
	if c.session.tabCtx == nil || c.session.tabCtx.Err() != nil {
		if err := c.session.reviveTabLocked(homeURL); err != nil {
			logger.Lg.Warn("goofish detail capture revive failed",
				zap.String("itemId", itemID), zap.Error(err))
			return nil, false
		}
	}

	rawCh := make(chan []byte, 1)
	var done atomic.Bool
	var wantIDs sync.Map // network.RequestID -> struct{}

	chromedp.ListenTarget(c.session.tabCtx, func(ev any) {
		if done.Load() {
			return
		}
		switch e := ev.(type) {
		case *network.EventResponseReceived:
			u := e.Response.URL
			if strings.Contains(u, "mtop.taobao.idle.pc.detail") {
				wantIDs.Store(e.RequestID, struct{}{})
			}
		case *network.EventLoadingFinished:
			if _, ok := wantIDs.Load(e.RequestID); !ok {
				return
			}
			reqID := e.RequestID
			go func() {
				var body []byte
				err := chromedp.Run(c.session.tabCtx, chromedp.ActionFunc(func(ctx context.Context) error {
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

	if err := c.session.runTab(35*time.Second,
		network.Enable(),
		chromedp.Navigate(itemURL),
		chromedp.WaitReady("body", chromedp.ByQuery),
		chromedp.Sleep(1500*time.Millisecond),
	); err != nil {
		logger.Lg.Warn("goofish detail item page navigate failed",
			zap.String("itemId", itemID), zap.Error(err))
	}

	wait := time.NewTimer(12 * time.Second)
	defer wait.Stop()
	select {
	case raw := <-rawCh:
		done.Store(true)
		logger.Lg.Info("goofish detail captured from item page",
			zap.String("itemId", itemID), zap.Int("bytes", len(raw)))
		return raw, true
	case <-wait.C:
		done.Store(true)
		logger.Lg.Debug("goofish detail page-capture missed",
			zap.String("itemId", itemID))
		return nil, false
	}
}

func (c *Collector) requestDetailMtop(itemID string) ([]byte, error) {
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
    waitMtop(Date.now() + 12000).then((ok) => {
      if (!ok) {
        done({ret:['FAIL::mtop_unavailable'], data:{}});
        return;
      }
      // Match search + official PC clients: POST/originaljson, not GET.
      window.lib.mtop.request({
        api: 'mtop.taobao.idle.pc.detail',
        v: '1.0',
        type: 'post',
        dataType: 'json',
        timeout: 40000,
        data: { itemId: String(itemId) }
      }).then((resp) => done(resp || {})).catch((e) => done(packFail(e)));
    });
  });
})()
`, itemID)

	var result any
	if err := c.session.runTab(50*time.Second, chromedp.Evaluate(js, &result, func(p *runtime.EvaluateParams) *runtime.EvaluateParams {
		return p.WithAwaitPromise(true)
	})); err != nil {
		return nil, err
	}
	return normalizeEvaluateResult(result)
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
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
        timeout: 35000,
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
	var raw []byte
	switch v := result.(type) {
	case nil:
		return nil, fmt.Errorf("%w: nil mtop response", ErrBrowser)
	case string:
		raw = []byte(v)
	case []byte:
		raw = v
	default:
		b, err := json.Marshal(v)
		if err != nil {
			return nil, fmt.Errorf("%w: marshal mtop response: %v", ErrBrowser, err)
		}
		raw = b
	}
	return unwrapJSONString(raw), nil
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
