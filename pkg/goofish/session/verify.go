package session

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/LingByte/TorpedoDetect/pkg/goofish"
	"github.com/LingByte/TorpedoDetect/pkg/goofish/parse"
	"github.com/chromedp/chromedp"
)

// ResolveVerifyURL prefers URL from mtop raw, else current tab if it looks like captcha.
// Call under WithLock.
func (s *Session) ResolveVerifyURL(raw []byte) string {
	if u := parse.ExtractVerifyURL(raw); u != "" {
		return u
	}
	if loc := s.currentLocationLocked(); parse.LooksLikeVerifyURL(loc) {
		return loc
	}
	return s.verifyURL
}

// ApplyRiskFromRaw applies risk using URL extracted from payload / current page.
// Call under WithLock.
func (s *Session) ApplyRiskFromRaw(d time.Duration, raw []byte) string {
	return s.ApplyRisk(d, s.ResolveVerifyURL(raw))
}

func (s *Session) currentLocationLocked() string {
	if s.tabCtx == nil || s.tabCtx.Err() != nil {
		return ""
	}
	var loc string
	ctx, cancel := context.WithTimeout(s.tabCtx, 3*time.Second)
	defer cancel()
	if err := chromedp.Run(ctx, chromedp.Location(&loc)); err != nil {
		return ""
	}
	return loc
}

// OpenVerify opens a visible Chrome with this profile so the user can pass captcha.
// target empty → stored VerifyURL, else goofish home.
func (s *Session) OpenVerify(ctx context.Context, target string) (string, error) {
	var opened string
	err := s.WithLock(func() error {
		if target == "" {
			target = s.verifyURL
		}
		if target == "" {
			target = homeURL
		}
		opened = target

		// Force visible window for human verification.
		if err := s.ensureBrowser(false); err != nil {
			return err
		}
		s.cfg.Headless = false
		if err := s.runTab(45*time.Second,
			chromedp.Navigate(target),
			chromedp.WaitReady("body", chromedp.ByQuery),
		); err != nil {
			return fmt.Errorf("%w: open verify page: %v", goofish.ErrBrowser, err)
		}
		return nil
	})
	if err != nil {
		return opened, err
	}
	fmt.Fprintf(os.Stderr, "已打开验证页（可见窗口）:\n  %s\n请在窗口内完成验证，然后执行: go run ./cmd/search -clear-risk\n", opened)
	select {
	case <-ctx.Done():
		return opened, ctx.Err()
	case <-time.After(500 * time.Millisecond):
		return opened, nil
	}
}
