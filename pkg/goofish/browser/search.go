package browser

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/LingByte/TorpedoDetect/pkg/goofish"
	"github.com/LingByte/TorpedoDetect/pkg/goofish/parse"
)

func (c *Collector) requestSearchPage(q goofish.Query, page int) ([]byte, error) {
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

	raw, err := c.session.EvaluateJSON(js, 45*time.Second)
	if err != nil {
		return nil, err
	}
	raw = parse.UnwrapJSONString(raw)
	if len(strings.TrimSpace(string(raw))) == 0 {
		return nil, fmt.Errorf("%w: empty mtop response", goofish.ErrBrowser)
	}
	return raw, nil
}

func buildSearchPayload(q goofish.Query, page int) map[string]any {
	var parts []string
	if q.MinPrice != nil || q.MaxPrice != nil {
		lo := "undefined"
		hi := "undefined"
		if q.MinPrice != nil {
			lo = fmt.Sprintf("%.0f", *q.MinPrice)
		}
		if q.MaxPrice != nil {
			hi = fmt.Sprintf("%.0f", *q.MaxPrice)
		}
		parts = append(parts, fmt.Sprintf("priceRange:%s,%s", lo, hi))
	}
	// Default: personal sellers only. -business / IncludeShops omits this.
	if !q.IncludeShops {
		parts = append(parts, "quickFilter:filterPersonal")
	}
	filter := ""
	if len(parts) > 0 {
		filter = strings.Join(parts, ";") + ";"
	}
	return map[string]any{
		"pageNumber":        page,
		"keyword":           q.Keyword,
		"fromFilter":        filter != "",
		"rowsPerPage":       30,
		"sortField":         "create",
		"sortValue":         "desc",
		"propValueStr":      map[string]any{"searchFilter": filter},
		"searchReqFromPage": "pcSearch",
		"extraFilterValue":  "{}",
		"userPositionJson":  "{}",
	}
}
