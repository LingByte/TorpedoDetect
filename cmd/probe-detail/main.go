// Copyright (c) 2026 lingbyte. All rights reserved.
// One-shot probe: reuse goofish profile, call search + idle.pc.detail, print raw JSON.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/LingByte/TorpedoDetect/internal/radar/collect"
	"github.com/LingByte/TorpedoDetect/internal/radar/goofish"
	"github.com/LingByte/TorpedoDetect/pkg/common/logger"
)

func main() {
	itemID := ""
	if len(os.Args) > 1 {
		itemID = os.Args[1]
	}
	_ = logger.Init(&logger.LogConfig{Level: "warn", Filename: "logs/probe.log"}, "dev")

	sess, err := goofish.NewSession(goofish.SessionConfig{
		ProfileDir:     "/tmp/goofish-probe-profile",
		Headless:       true,
		CallInterval:   800 * time.Millisecond,
		DetailInterval: 4 * time.Second,
	})
	if err != nil {
		fmt.Printf("session: %v\n", err)
		os.Exit(1)
	}
	defer func() { _ = sess.Close() }()

	col := goofish.NewCollector(sess)
	fmt.Println("== search seedance (1 page) ==")
	items, err := col.Search(context.Background(), collect.Query{Keyword: "seedance", Pages: 1})
	if err != nil {
		fmt.Printf("search error: %v\n", err)
	} else {
		fmt.Printf("search ok: %d items\n", len(items))
		for i, it := range items {
			if i >= 3 {
				break
			}
			fmt.Printf("  [%d] id=%s price=%.2f title=%q\n", i, it.ItemID, it.Price, trunc(it.Title, 40))
		}
		if itemID == "" && len(items) > 0 {
			itemID = items[0].ItemID
		}
	}
	if itemID == "" {
		fmt.Println("no itemId — pass one as argv or fix search/login first")
		os.Exit(1)
	}

	for _, method := range []string{"GET", "POST"} {
		fmt.Printf("\n== raw detail %s itemId=%s ==\n", method, itemID)
		raw, err := goofish.ProbeEval(sess, detailJS(itemID, method), 45*time.Second)
		if err != nil {
			fmt.Printf("%s error: %v\n", method, err)
			continue
		}
		printJSON(raw)
		time.Sleep(3 * time.Second)
	}
}

func detailJS(itemID, method string) string {
	return fmt.Sprintf(`
(() => {
  const itemId = %q;
  const method = %q;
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
      if (window.lib && window.lib.mtop && typeof window.lib.mtop.request === 'function') return Promise.resolve(true);
      if (Date.now() > deadline) return Promise.resolve(false);
      return new Promise((r) => setTimeout(r, 250)).then(() => waitMtop(deadline));
    };
    waitMtop(Date.now() + 10000).then((ok) => {
      if (!ok) { done({ret:['FAIL::mtop_unavailable'], data:{}}); return; }
      window.lib.mtop.request({
        api: 'mtop.taobao.idle.pc.detail',
        v: '1.0',
        type: method,
        dataType: 'json',
        timeout: 35000,
        data: { itemId: String(itemId) }
      }).then((resp) => done(resp || {})).catch((e) => done(packFail(e)));
    });
  });
})()
`, itemID, method)
}

func printJSON(raw []byte) {
	var pretty any
	if err := json.Unmarshal(raw, &pretty); err != nil {
		fmt.Println(string(raw))
		return
	}
	b, _ := json.MarshalIndent(pretty, "", "  ")
	s := string(b)
	if len(s) > 3000 {
		s = s[:3000] + "\n…(truncated)"
	}
	fmt.Println(s)
}

func trunc(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}
