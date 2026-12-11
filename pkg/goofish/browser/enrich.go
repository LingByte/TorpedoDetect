package browser

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/LingByte/TorpedoDetect/pkg/goofish"
	"github.com/LingByte/TorpedoDetect/pkg/goofish/parse"
)

// FetchDetail loads one listing by item ID (want/browse/desc/images/condition).
func (c *Collector) FetchDetail(ctx context.Context, itemID string) (goofish.Item, error) {
	itemID = strings.TrimSpace(itemID)
	if itemID == "" {
		return goofish.Item{}, fmt.Errorf("%w: empty item id", goofish.ErrBizFail)
	}
	items := []goofish.Item{{
		ItemID:  itemID,
		ItemURL: "https://www.goofish.com/item?id=" + url.QueryEscape(itemID),
	}}
	prev := c.MaxEnrich
	c.MaxEnrich = 1
	defer func() { c.MaxEnrich = prev }()
	err := c.EnrichDetails(ctx, items, nil)
	return items[0], err
}

// EnrichDetails fills want/browse/description/images via detail mtop (throttled).
func (c *Collector) EnrichDetails(ctx context.Context, items []goofish.Item, onProgress goofish.EnrichProgress) error {
	if c.session == nil {
		return goofish.ErrBrowser
	}
	if len(items) == 0 {
		return nil
	}
	maxEnrich := c.MaxEnrich
	if maxEnrich <= 0 {
		maxEnrich = 30
	}
	n := len(items)
	if n > maxEnrich {
		n = maxEnrich
	}

	return c.session.WithLock(func() error {
		if err := c.session.CheckGate(); err != nil {
			return err
		}
		if err := c.session.EnsureReady(); err != nil {
			return err
		}
		if err := c.session.RequireLogin(); err != nil {
			return err
		}

		for i := 0; i < n; i++ {
			select {
			case <-ctx.Done():
				return ctx.Err()
			default:
			}
			if items[i].ItemID == "" {
				if onProgress != nil {
					onProgress(items[i], i, n, false)
				}
				continue
			}
			if items[i].Description != "" && items[i].WantCount > 0 {
				if onProgress != nil {
					onProgress(items[i], i, n, true)
				}
				continue
			}

			c.session.ThrottleDetail()
			detail, err := c.fetchItemDetail(items[i].ItemID)
			if err != nil {
				if goofish.IsRiskErr(err) {
					if onProgress != nil {
						onProgress(items[i], i, n, false)
					}
					return err
				}
				if onProgress != nil {
					onProgress(items[i], i, n, false)
				}
				continue
			}
			parse.ApplyDetail(&items[i], detail)
			ok := items[i].Description != "" || items[i].WantCount > 0 ||
				items[i].BrowseCount > 0 || len(items[i].ImageURLs) > 0
			if ok {
				now := time.Now()
				items[i].DetailFetchedAt = &now
			}
			if onProgress != nil {
				onProgress(items[i], i, n, ok)
			}
		}
		return nil
	})
}

func (c *Collector) fetchItemDetail(itemID string) (parse.ItemDetail, error) {
	// Prefer page-fired detail when possible; fall back to in-page mtop POST.
	itemURL := "https://www.goofish.com/item?id=" + url.QueryEscape(itemID)
	if raw, ok := c.captureDetailFromItemPage(itemID, itemURL); ok {
		d, err := parse.ParseItemDetail(raw)
		if err == nil {
			return d, nil
		}
		if goofish.IsRiskErr(err) {
			vurl := c.session.ApplyRiskFromRaw(15*time.Minute, raw)
			return parse.ItemDetail{}, goofish.WrapRisk(err, vurl)
		}
		if !errors.Is(err, goofish.ErrTimeout) {
			return parse.ItemDetail{}, err
		}
	}

	raw, err := c.requestDetailMtop(itemID)
	if err != nil {
		return parse.ItemDetail{}, err
	}
	d, err := parse.ParseItemDetail(raw)
	if err != nil {
		if goofish.IsRiskErr(err) {
			vurl := c.session.ApplyRiskFromRaw(15*time.Minute, raw)
			return parse.ItemDetail{}, goofish.WrapRisk(err, vurl)
		}
		return parse.ItemDetail{}, err
	}
	return d, nil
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
	return c.session.EvaluateJSON(js, 50*time.Second)
}
