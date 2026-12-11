// Command goofish-search runs Goofish keyword search. Use -login to scan QR first.
//
//	go run ./cmd/goofish-search -q 键盘 -login
//	go run ./cmd/goofish-search -q 键盘 -enrich -max-enrich 5
//	go run ./cmd/goofish-search -item 1107126093131
//	go run ./cmd/goofish-search -seller 2218307652680
//	go run ./cmd/goofish-search -health
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/LingByte/TorpedoDetect/pkg/goofish"
	"github.com/LingByte/TorpedoDetect/pkg/goofish/browser"
	"github.com/LingByte/TorpedoDetect/pkg/goofish/session"
)

func main() {
	os.Exit(run())
}

func run() int {
	keyword := flag.String("q", "", "search keyword (required unless -health / -item / -seller)")
	pages := flag.Int("pages", 1, "search pages (1-5)")
	profile := flag.String("profile", "data/goofish-profile", "Chrome user-data dir")
	chromePath := flag.String("chrome", "", "Chrome binary (empty = auto-find / download)")
	noDownload := flag.Bool("no-download", false, "do not auto-download Chrome for Testing")
	cacheDir := flag.String("chrome-cache", "data/browsers/chrome-for-testing", "Chrome for Testing cache")
	headless := flag.Bool("headless", true, "headless Chrome for search (QR login needs no window)")
	doLogin := flag.Bool("login", false, "scan QR with 闲鱼 App before search")
	loginTimeout := flag.Duration("login-timeout", 3*time.Minute, "QR login timeout")
	timeout := flag.Duration("timeout", 5*time.Minute, "overall timeout (includes login/enrich)")
	doHealth := flag.Bool("health", false, "check login/browser health and exit")
	clearRisk := flag.Bool("clear-risk", false, "clear captcha/cooldown gate after manual verify")
	doVerify := flag.Bool("verify", false, "open visible Chrome for manual captcha (same profile)")
	verifyTimeout := flag.Duration("verify-timeout", 10*time.Minute, "how long -verify keeps the window before exit")
	doEnrich := flag.Bool("enrich", false, "fetch item details (want/browse/desc/images)")
	maxEnrich := flag.Int("max-enrich", 10, "max items to enrich when -enrich")
	itemIDs := flag.String("item", "", "fetch detail for item id(s), comma-separated (no -q needed)")
	sellerID := flag.String("seller", "", "fetch seller profile + on-sale items by userId")
	sellerPages := flag.Int("seller-pages", 1, "seller item list pages (1-5)")
	region := flag.String("region", "", "keep items whose Location contains this (e.g. 上海)")
	condition := flag.String("condition", "", "keep items whose Condition contains this (e.g. 几乎全新)")
	business := flag.Bool("business", false, "include shop sellers (default: personal only)")
	minPrice := flag.Float64("min-price", -1, "min price filter (<=0 means unset)")
	maxPrice := flag.Float64("max-price", -1, "max price filter (<=0 means unset)")
	flag.Parse()

	ids := splitIDs(*itemIDs)
	seller := strings.TrimSpace(*sellerID)
	if !*doHealth && !*clearRisk && !*doVerify && *keyword == "" && len(ids) == 0 && seller == "" {
		fmt.Fprintln(os.Stderr, "usage: go run ./cmd/goofish-search -q <keyword> [options]")
		fmt.Fprintln(os.Stderr, "       go run ./cmd/goofish-search -item <id>[,id2...]")
		fmt.Fprintln(os.Stderr, "       go run ./cmd/goofish-search -seller <userId> [-seller-pages 2]")
		fmt.Fprintln(os.Stderr, "       go run ./cmd/goofish-search -health")
		fmt.Fprintln(os.Stderr, "       go run ./cmd/goofish-search -verify")
		fmt.Fprintln(os.Stderr, "       go run ./cmd/goofish-search -clear-risk")
		fmt.Fprintln(os.Stderr, "")
		fmt.Fprintln(os.Stderr, "  -item          按商品 ID 拉详情（可逗号多个）")
		fmt.Fprintln(os.Stderr, "  -seller        卖家资料 + 在售列表")
		fmt.Fprintln(os.Stderr, "  -seller-pages  卖家在售列表页数（1-5）")
		fmt.Fprintln(os.Stderr, "  -enrich        搜索后补详情（想要/浏览/正文/图），慢")
		fmt.Fprintln(os.Stderr, "  -health        检查登录态 / 浏览器 / 风控冷却")
		fmt.Fprintln(os.Stderr, "  -verify        打开可见 Chrome（同 profile）做人机验证")
		fmt.Fprintln(os.Stderr, "  -clear-risk    人工验证完成后清除风控门闩")
		fmt.Fprintln(os.Stderr, "  -login         扫码登录")
		fmt.Fprintln(os.Stderr, "  -region        地区子串过滤")
		fmt.Fprintln(os.Stderr, "  -condition     成色子串过滤（建议配合 -enrich）")
		fmt.Fprintln(os.Stderr, "  -business      包含店铺（默认只要个人）")
		return 2
	}

	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()

	sess, err := session.New(session.Config{
		ProfileDir:         *profile,
		Headless:           *headless,
		ChromePath:         *chromePath,
		AutoDownloadChrome: !*noDownload,
		ChromeCacheDir:     *cacheDir,
	})
	if err != nil {
		return fail("session", err)
	}
	defer sess.Close()

	if *clearRisk {
		url := sess.VerifyURL()
		sess.ClearVerify()
		fmt.Println("risk gate cleared")
		if url != "" {
			fmt.Printf("previous verifyURL was: %s\n", url)
		} else {
			fmt.Println("(之前没有存到独立验证链接；这很常见，风控包经常只有 ret 没有 URL)")
		}
		return 0
	}

	if *doVerify {
		vctx, vcancel := context.WithTimeout(ctx, *verifyTimeout)
		defer vcancel()
		opened, err := sess.OpenVerify(vctx, "")
		if err != nil {
			return fail("verify", err)
		}
		fmt.Printf("verify window open: %s\n", opened)
		fmt.Fprintln(os.Stderr, "完成滑块后另开终端执行: go run ./cmd/goofish-search -clear-risk")
		fmt.Fprintln(os.Stderr, "本进程将保持窗口直到超时或 Ctrl+C…")
		<-vctx.Done()
		return 0
	}

	if *doHealth {
		h, err := sess.CheckHealth(ctx)
		printHealth(h)
		if err != nil {
			return fail("health", err)
		}
		if h.NeedVerify || h.InCooldown {
			return 4
		}
		if !h.LoggedIn {
			return 3
		}
		return 0
	}

	if *doLogin {
		qrPath := filepath.Join(*profile, "login-qr.png")
		fmt.Fprintln(os.Stderr, "正在获取登录二维码…")
		acc, err := sess.LoginWithQR(ctx, qrPath, *loginTimeout)
		if err != nil {
			return fail("login", err)
		}
		fmt.Fprintf(os.Stderr, "已登录: userId=%s nick=%s\n", acc.UserID, acc.Nick)
	}

	col := browser.New(sess)
	col.MaxEnrich = *maxEnrich

	if seller != "" {
		fmt.Printf("fetching seller=%s pages=%d profile=%s\n", seller, *sellerPages, sess.ProfilePath())
		info, err := col.FetchSeller(ctx, seller)
		if err != nil {
			return fail("seller", err)
		}
		printSeller(info)

		items, err := col.ListSellerItems(ctx, goofish.SellerItemsQuery{
			SellerID:   seller,
			Pages:      *sellerPages,
			OnSaleOnly: true,
		})
		if err != nil {
			return fail("seller-items", err)
		}
		fmt.Printf("on-sale items: %d\n", len(items))
		for i, it := range items {
			fmt.Printf("%3d. ¥%.0f  %s\n     id=%s  %s\n",
				i+1, it.Price, it.Title, it.ItemID, it.ItemURL)
		}
		return 0
	}

	// Direct detail by item id(s).
	if len(ids) > 0 {
		fmt.Printf("fetching detail for %d item(s) profile=%s\n", len(ids), sess.ProfilePath())
		for i, id := range ids {
			fmt.Fprintf(os.Stderr, "[%d/%d] detail id=%s…\n", i+1, len(ids), id)
			it, err := col.FetchDetail(ctx, id)
			if err != nil {
				return fail("detail "+id, err)
			}
			printItemDetail(i+1, it)
		}
		return 0
	}

	q := goofish.Query{
		Keyword:      *keyword,
		Pages:        *pages,
		IncludeShops: *business,
		Region:       *region,
		Condition:    *condition,
	}
	if *minPrice >= 0 {
		v := *minPrice
		q.MinPrice = &v
	}
	if *maxPrice >= 0 {
		v := *maxPrice
		q.MaxPrice = &v
	}

	fmt.Printf("searching keyword=%q pages=%d personalOnly=%v region=%q condition=%q profile=%s\n",
		*keyword, *pages, !q.IncludeShops, q.Region, q.Condition, sess.ProfilePath())

	items, err := col.Search(ctx, q)
	if err != nil {
		return fail("search", err)
	}

	if *doEnrich && len(items) > 0 {
		fmt.Fprintf(os.Stderr, "enriching up to %d items…\n", minInt(len(items), col.MaxEnrich))
		err := col.EnrichDetails(ctx, items, func(it goofish.Item, index, total int, ok bool) {
			status := "ok"
			if !ok {
				status = "skip"
			}
			fmt.Fprintf(os.Stderr, "  [%d/%d] %s id=%s want=%d browse=%d desc=%d\n",
				index+1, total, status, it.ItemID, it.WantCount, it.BrowseCount, len([]rune(it.Description)))
			items[index] = it
		})
		if err != nil {
			return fail("enrich", err)
		}
		if q.Condition != "" {
			filtered := make([]goofish.Item, 0, len(items))
			for _, it := range items {
				if strings.Contains(it.Condition, q.Condition) {
					filtered = append(filtered, it)
				}
			}
			items = filtered
		}
	}

	fmt.Printf("got %d items\n", len(items))
	for i, it := range items {
		if *doEnrich {
			printItemDetail(i+1, it)
			continue
		}
		extra := ""
		if it.WantCount > 0 || it.BrowseCount > 0 || it.Condition != "" {
			extra = fmt.Sprintf("  want=%d browse=%d condition=%s loc=%s",
				it.WantCount, it.BrowseCount, it.Condition, it.Location)
		}
		fmt.Printf("%3d. ¥%.0f  %s\n     id=%s  seller=%s  %s%s\n",
			i+1, it.Price, it.Title, it.ItemID, it.SellerNick, it.ItemURL, extra)
	}
	return 0
}

func splitIDs(s string) []string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	parts := strings.FieldsFunc(s, func(r rune) bool {
		return r == ',' || r == ' ' || r == ';' || r == '\n' || r == '\t'
	})
	out := make([]string, 0, len(parts))
	seen := map[string]struct{}{}
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if _, ok := seen[p]; ok {
			continue
		}
		seen[p] = struct{}{}
		out = append(out, p)
	}
	return out
}

func printSeller(s goofish.Seller) {
	fmt.Printf("seller:\n")
	fmt.Printf("  id:       %s\n", s.SellerID)
	fmt.Printf("  nick:     %s\n", s.Nick)
	fmt.Printf("  location: %s\n", s.Location)
	fmt.Printf("  items:    %d  sold≈%d  fans=%d  following=%d\n",
		s.ItemCount, s.SoldCount, s.Fans, s.Following)
	fmt.Printf("  shop:     %v\n", s.HasShop)
	if s.CreditText != "" {
		fmt.Printf("  credit:   %s\n", s.CreditText)
	}
	if s.Intro != "" {
		fmt.Printf("  intro:    %s\n", s.Intro)
	}
	fmt.Printf("  profile:  %s\n", s.ProfileURL)
	if s.Avatar != "" {
		fmt.Printf("  avatar:   %s\n", s.Avatar)
	}
}

func printItemDetail(n int, it goofish.Item) {
	fmt.Printf("%3d. ¥%.0f  %s\n", n, it.Price, it.Title)
	fmt.Printf("     id=%s  seller=%s (%s)\n", it.ItemID, it.SellerNick, it.SellerID)
	fmt.Printf("     want=%d  browse=%d  collect=%d  condition=%s  loc=%s\n",
		it.WantCount, it.BrowseCount, it.CollectCount, it.Condition, it.Location)
	fmt.Printf("     url=%s\n", it.ItemURL)
	if it.ImageURL != "" {
		fmt.Printf("     cover=%s\n", it.ImageURL)
	}
	if len(it.ImageURLs) > 1 {
		fmt.Printf("     images=%d\n", len(it.ImageURLs))
	}
	if it.Description != "" {
		fmt.Printf("     desc:\n%s\n", indentBlock(it.Description, "       "))
	}
}

func indentBlock(s, prefix string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	for i, line := range lines {
		lines[i] = prefix + line
	}
	return strings.Join(lines, "\n")
}

func printHealth(h session.Health) {
	fmt.Printf("health:\n")
	fmt.Printf("  profile:   %s\n", h.ProfileDir)
	fmt.Printf("  browser:   %v\n", h.BrowserOK)
	fmt.Printf("  loggedIn:  %v\n", h.LoggedIn)
	if h.LoggedIn {
		fmt.Printf("  account:   userId=%s nick=%s\n", h.Account.UserID, h.Account.Nick)
	}
	fmt.Printf("  needVerify:%v\n", h.NeedVerify)
	if h.VerifyURL != "" {
		fmt.Printf("  verifyURL: %s\n", h.VerifyURL)
		fmt.Fprintln(os.Stderr, "提示: 浏览器打开 verifyURL 完成验证后执行: go run ./cmd/goofish-search -clear-risk")
	}
	fmt.Printf("  cooldown:  %v", h.InCooldown)
	if h.InCooldown {
		fmt.Printf(" until %s", h.CooldownUntil.Format(time.RFC3339))
	}
	fmt.Println()
	if h.Error != "" {
		fmt.Printf("  error:     %s\n", h.Error)
	}
}

func fail(step string, err error) int {
	fmt.Fprintf(os.Stderr, "%s: %v\n", step, err)
	if msg := goofish.UserMessage(err); msg != "" {
		fmt.Fprintf(os.Stderr, "%s\n", msg)
	}
	if goofish.IsRiskErr(err) {
		if u := goofish.RiskVerifyURL(err); u != "" {
			fmt.Fprintf(os.Stderr, "验证链接: %s\n", u)
		} else {
			fmt.Fprintln(os.Stderr, "本次没有独立验证链接（常见）。请: go run ./cmd/goofish-search -verify")
		}
		fmt.Fprintln(os.Stderr, "流程: -verify 完成滑块 → -clear-risk → 重试原命令")
	}
	return 1
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
