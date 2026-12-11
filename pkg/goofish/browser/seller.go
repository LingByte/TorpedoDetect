package browser

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/LingByte/TorpedoDetect/pkg/goofish"
	"github.com/LingByte/TorpedoDetect/pkg/goofish/parse"
)

// FetchSeller loads personal-page head info for sellerID.
func (c *Collector) FetchSeller(ctx context.Context, sellerID string) (goofish.Seller, error) {
	sellerID = strings.TrimSpace(sellerID)
	if sellerID == "" {
		return goofish.Seller{}, fmt.Errorf("%w: empty seller id", goofish.ErrBizFail)
	}
	if c.session == nil {
		return goofish.Seller{}, goofish.ErrBrowser
	}

	var out goofish.Seller
	err := c.session.WithLock(func() error {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		if err := c.session.CheckGate(); err != nil {
			return err
		}
		if err := c.session.EnsureReady(); err != nil {
			return err
		}
		if err := c.session.RequireLogin(); err != nil {
			return err
		}
		if err := c.ensurePersonalPage(sellerID); err != nil {
			return err
		}
		c.session.Throttle()
		raw, err := c.requestSellerHead(sellerID)
		if err != nil {
			return err
		}
		s, err := parse.ParseSellerHead(raw, sellerID)
		if err != nil {
			if goofish.IsRiskErr(err) {
				vurl := c.session.ApplyRiskFromRaw(15*time.Minute, raw)
				return goofish.WrapRisk(err, vurl)
			}
			return err
		}
		out = s
		return nil
	})
	return out, err
}

// ListSellerItems lists cards on a seller's personal page.
func (c *Collector) ListSellerItems(ctx context.Context, q goofish.SellerItemsQuery) ([]goofish.Item, error) {
	sellerID := strings.TrimSpace(q.SellerID)
	if sellerID == "" {
		return nil, fmt.Errorf("%w: empty seller id", goofish.ErrBizFail)
	}
	if c.session == nil {
		return nil, goofish.ErrBrowser
	}
	pages := q.Pages
	if pages < 1 {
		pages = 1
	}
	if pages > 5 {
		pages = 5
	}
	onSaleOnly := q.OnSaleOnly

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
		if err := c.ensurePersonalPage(sellerID); err != nil {
			return err
		}
		// 加密 seller_id（含 /+=）对 item.list 会 FAIL_BIZ_BAD_REQUEST；先走 head 解析成数字 userId。
		if resolved, err := c.resolveSellerUserID(sellerID); err == nil && resolved != "" {
			sellerID = resolved
		}

		var (
			groupID       int64
			groupName     string
			nextPageModel string
			nextPageNum   string
		)

		seen := map[string]struct{}{}
		for page := 1; page <= pages; page++ {
			select {
			case <-ctx.Done():
				return ctx.Err()
			default:
			}
			c.session.Throttle()
			needGroups := page == 1
			raw, err := c.requestSellerItemList(sellerID, page, groupID, groupName, nextPageModel, nextPageNum, needGroups)
			if err != nil {
				return err
			}
			parsed, err := parse.ParseSellerItemList(raw, sellerID)
			if err != nil {
				if goofish.IsRiskErr(err) {
					vurl := c.session.ApplyRiskFromRaw(15*time.Minute, raw)
					return goofish.WrapRisk(err, vurl)
				}
				return err
			}
			if page == 1 && onSaleOnly && groupID == 0 {
				if g, ok := parse.PickOnSaleGroup(parsed.Groups); ok && g.GroupID != 0 {
					groupID = g.GroupID
					groupName = g.GroupName
					// First response may be default/综合; pin 在售 and re-fetch page 1.
					c.session.Throttle()
					raw2, err2 := c.requestSellerItemList(sellerID, 1, groupID, groupName, "", "", false)
					if err2 == nil {
						if p2, err3 := parse.ParseSellerItemList(raw2, sellerID); err3 == nil {
							parsed = p2
						}
					}
				}
			}
			for _, it := range parsed.Items {
				if _, ok := seen[it.ItemID]; ok {
					continue
				}
				seen[it.ItemID] = struct{}{}
				all = append(all, it)
			}
			nextPageModel = parsed.NextPageModel
			nextPageNum = parsed.NextPageNum
			if !parsed.HasNext || len(parsed.Items) == 0 {
				break
			}
		}
		return nil
	})
	return all, err
}

func (c *Collector) ensurePersonalPage(sellerID string) error {
	u := "https://www.goofish.com/personal?userId=" + url.QueryEscape(sellerID)
	c.session.Throttle()
	return c.session.Navigate(u, 45*time.Second)
}

// resolveSellerUserID maps encrypted search seller_id → numeric kcUserId via page.head.
func (c *Collector) resolveSellerUserID(sellerID string) (string, error) {
	sellerID = strings.TrimSpace(sellerID)
	if sellerID == "" {
		return "", fmt.Errorf("empty seller id")
	}
	if isNumericUserID(sellerID) {
		return sellerID, nil
	}
	c.session.Throttle()
	raw, err := c.requestSellerHead(sellerID)
	if err != nil {
		return "", err
	}
	s, err := parse.ParseSellerHead(raw, sellerID)
	if err != nil {
		return "", err
	}
	id := strings.TrimSpace(s.SellerID)
	if id == "" {
		return "", fmt.Errorf("resolved seller id empty")
	}
	return id, nil
}

func isNumericUserID(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func (c *Collector) requestSellerHead(sellerID string) ([]byte, error) {
	payload := map[string]any{
		"self":   false,
		"userId": sellerID,
	}
	return c.mtopRequest("mtop.idle.web.user.page.head", "1.0", payload, 45*time.Second)
}

func (c *Collector) requestSellerItemList(sellerID string, page int, groupID int64, groupName, nextPageModel, nextPageNum string, needGroupInfo bool) ([]byte, error) {
	payload := map[string]any{
		"needGroupInfo": needGroupInfo,
		"pageNumber":    page,
		"userId":        sellerID,
		"pageSize":      20,
	}
	if groupName != "" {
		payload["groupName"] = groupName
	}
	if groupID != 0 {
		payload["groupId"] = groupID
		payload["defaultGroup"] = true
	}
	if nextPageModel != "" {
		payload["nextPageModel"] = nextPageModel
	}
	if nextPageNum != "" {
		payload["nextPageNum"] = nextPageNum
	}
	return c.mtopRequest("mtop.idle.web.xyh.item.list", "1.0", payload, 45*time.Second)
}

func (c *Collector) mtopRequest(api, version string, data map[string]any, timeout time.Duration) ([]byte, error) {
	payloadJSON, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}
	js := fmt.Sprintf(`
(() => {
  const payload = %s;
  const api = %q;
  const version = %q;
  return new Promise((resolve) => {
    const done = (obj) => resolve(JSON.stringify(obj || {}));
    const waitMtop = (deadline) => {
      if (window.lib && window.lib.mtop && typeof window.lib.mtop.request === 'function') {
        return Promise.resolve(true);
      }
      if (Date.now() > deadline) return Promise.resolve(false);
      return new Promise((r) => setTimeout(r, 250)).then(() => waitMtop(deadline));
    };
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
    waitMtop(Date.now() + 12000).then((ok) => {
      if (!ok) {
        done({ret:['FAIL::mtop_unavailable'], data:{}});
        return;
      }
      window.lib.mtop.request({
        api: api,
        v: version,
        type: 'post',
        dataType: 'json',
        timeout: 35000,
        data: payload
      }).then((resp) => done(resp || {})).catch((err) => done(packFail(err)));
    });
  });
})()
`, string(payloadJSON), api, version)

	raw, err := c.session.EvaluateJSON(js, timeout)
	if err != nil {
		return nil, err
	}
	raw = parse.UnwrapJSONString(raw)
	if len(strings.TrimSpace(string(raw))) == 0 {
		return nil, fmt.Errorf("%w: empty mtop response", goofish.ErrBrowser)
	}
	return raw, nil
}
