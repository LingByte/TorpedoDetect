package session

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/LingByte/TorpedoDetect/pkg/goofish"
	"github.com/LingByte/TorpedoDetect/pkg/goofish/chrome"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"
)

const (
	homeURL   = "https://www.goofish.com/"
	desktopUA = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36"
	desktopW  = 1440
	desktopH  = 900
)

// Session owns a Chromium profile and serializes Goofish page operations.
type Session struct {
	cfg Config

	mu            sync.Mutex
	allocCtx      context.Context
	cancel        context.CancelFunc
	tabCtx        context.Context
	tabCancel     context.CancelFunc
	lastCall      time.Time
	cooldownUntil time.Time
	needVerify    bool
	verifyURL     string
	visible       bool
}

// New prepares a Goofish browser session (lazy start).
func New(cfg Config) (*Session, error) {
	if cfg.ProfileDir == "" {
		cfg.ProfileDir = "data/goofish-profile"
	}
	// Windows + chromedp: relative UserDataDir often fails with empty
	// "chrome failed to start:"; always pin an absolute profile path.
	absProfile, err := filepath.Abs(cfg.ProfileDir)
	if err != nil {
		return nil, fmt.Errorf("profile dir: %w", err)
	}
	cfg.ProfileDir = absProfile
	if cfg.CallInterval <= 0 {
		cfg.CallInterval = 800 * time.Millisecond
	}
	if cfg.DetailInterval <= 0 {
		cfg.DetailInterval = 2500 * time.Millisecond
	}
	if cfg.UserAgent == "" {
		cfg.UserAgent = desktopUA
	}
	if cfg.ChromeCacheDir == "" {
		cfg.ChromeCacheDir = chrome.DefaultCacheDir
	}
	if absCache, err := filepath.Abs(cfg.ChromeCacheDir); err == nil {
		cfg.ChromeCacheDir = absCache
	}
	if err := os.MkdirAll(cfg.ProfileDir, 0o700); err != nil {
		return nil, err
	}
	s := &Session{cfg: cfg}
	s.loadRiskStateLocked()
	return s, nil
}

// Close shuts down the browser.
func (s *Session) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closeLocked()
	return nil
}

// WithLock serializes all page operations. Browser collectors must use this.
func (s *Session) WithLock(fn func() error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return fn()
}

// CheckGate returns captcha/cooldown errors. Call under WithLock.
func (s *Session) CheckGate() error {
	if s.needVerify {
		return goofish.WrapRisk(goofish.ErrNeedCaptcha, s.verifyURL)
	}
	if time.Now().Before(s.cooldownUntil) {
		err := fmt.Errorf("%w until %s", goofish.ErrRiskControl, s.cooldownUntil.Format(time.RFC3339))
		return goofish.WrapRisk(err, s.verifyURL)
	}
	return nil
}

// EnsureReady starts Chrome if needed. Call under WithLock.
func (s *Session) EnsureReady() error {
	return s.ensureBrowser(s.cfg.Headless)
}

// RequireLogin checks cookie unb. Call under WithLock.
func (s *Session) RequireLogin() error {
	cookies, err := s.readCookiesForGoofish()
	if err != nil {
		return nil // soft: cookie read failure does not block; mtop will fail clearly
	}
	if _, ok := parseAccountFromCookies(cookies); ok {
		return nil
	}
	// Profile jar often empty after force-kill; restore sidecar from last -login.
	if rerr := s.restoreAuthCookiesLocked(); rerr == nil {
		cookies, err = s.readCookiesForGoofish()
		if err == nil {
			if _, ok := parseAccountFromCookies(cookies); ok {
				return nil
			}
		}
	}
	return goofish.ErrNotLoggedIn
}

// Throttle waits CallInterval since last call. Call under WithLock.
func (s *Session) Throttle() {
	wait := s.cfg.CallInterval - time.Since(s.lastCall)
	if wait > 0 {
		time.Sleep(wait)
	}
	s.lastCall = time.Now()
}

// Navigate opens url and waits for body. Call under WithLock.
func (s *Session) Navigate(url string, timeout time.Duration) error {
	if timeout <= 0 {
		timeout = 45 * time.Second
	}
	if err := s.runTab(timeout,
		chromedp.Navigate(url),
		chromedp.WaitReady("body", chromedp.ByQuery),
		chromedp.Sleep(2*time.Second),
	); err != nil {
		return fmt.Errorf("%w: navigate: %v", goofish.ErrBrowser, err)
	}
	return nil
}

// EvaluateJSON runs JS that returns a JSON string/object. Call under WithLock.
func (s *Session) EvaluateJSON(js string, timeout time.Duration) ([]byte, error) {
	if timeout <= 0 {
		timeout = 45 * time.Second
	}
	var result any
	if err := s.runTab(timeout, chromedp.Evaluate(js, &result, func(p *runtime.EvaluateParams) *runtime.EvaluateParams {
		return p.WithAwaitPromise(true)
	})); err != nil {
		return nil, fmt.Errorf("%w: evaluate: %v", goofish.ErrBrowser, err)
	}
	return normalizeEvaluateResult(result)
}

// ApplyRisk sets need-verify + cooldown and persists to profile. Call under WithLock.
// Returns the effective verify URL retained on the session.
func (s *Session) ApplyRisk(d time.Duration, verifyURL string) string {
	s.needVerify = true
	if verifyURL != "" {
		s.verifyURL = verifyURL
	}
	if d > 0 {
		s.cooldownUntil = time.Now().Add(d)
	}
	s.saveRiskStateLocked()
	return s.verifyURL
}

// ApplyCooldown sets cooldown only (no captcha gate). Call under WithLock.
func (s *Session) ApplyCooldown(d time.Duration) {
	s.cooldownUntil = time.Now().Add(d)
	s.saveRiskStateLocked()
}

// MarkRisk locks and applies risk (safe from outside WithLock).
func (s *Session) MarkRisk(d time.Duration, verifyURL string) {
	_ = s.WithLock(func() error {
		s.ApplyRisk(d, verifyURL)
		return nil
	})
}

// ClearVerify clears captcha/cooldown gate after the user confirms they passed it.
func (s *Session) ClearVerify() {
	_ = s.WithLock(func() error {
		s.needVerify = false
		s.verifyURL = ""
		s.cooldownUntil = time.Time{}
		s.clearRiskStateFile()
		return nil
	})
}

// GateError returns ErrNeedCaptcha / ErrRiskControl when the session is gated,
// wrapped with VerifyURL when known. Call under WithLock or use CheckGate.
func (s *Session) GateError() error {
	if err := s.CheckGate(); err != nil {
		return goofish.WrapRisk(err, s.verifyURL)
	}
	return nil
}

// CooldownUntil returns the in-memory cooldown deadline.
func (s *Session) CooldownUntil() time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cooldownUntil
}

// NeedVerify reports whether human verification is required.
func (s *Session) NeedVerify() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.needVerify
}

// VerifyURL returns the last known punish / captcha URL.
func (s *Session) VerifyURL() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.verifyURL
}

// ProfilePath returns absolute profile directory.
func (s *Session) ProfilePath() string {
	p, err := filepath.Abs(s.cfg.ProfileDir)
	if err != nil {
		return s.cfg.ProfileDir
	}
	return p
}

// Headless reports the configured headless mode.
func (s *Session) Headless() bool { return s.cfg.Headless }

func (s *Session) closeLocked() {
	// Best-effort: dump cookies to sidecar before tearing Chrome down.
	if s.tabCtx != nil && s.tabCtx.Err() == nil {
		if cookies, err := s.readCookies(false); err == nil {
			_ = s.saveNetworkAuthCookies(cookies)
		}
	}
	if s.tabCancel != nil {
		s.tabCancel()
		s.tabCancel = nil
		s.tabCtx = nil
	}
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
		s.allocCtx = nil
	}
	s.visible = false
	// Give Chrome time to flush profile before we clear locks / kill orphans.
	time.Sleep(1200 * time.Millisecond)
	releaseProfile(s.cfg.ProfileDir)
}

func (s *Session) ensureBrowser(headless bool) error {
	wantVisible := !headless
	if s.tabCtx != nil && s.tabCtx.Err() == nil {
		if s.visible == wantVisible {
			return nil
		}
		s.closeLocked()
	} else if s.allocCtx != nil && s.allocCtx.Err() == nil && s.visible == wantVisible {
		return s.reviveTabLocked("")
	} else if s.tabCtx != nil {
		s.closeLocked()
	}

	releaseProfile(s.cfg.ProfileDir)

	chromePath, err := chrome.Ensure(context.Background(), chrome.ChromeEnsureOptions{
		Path:         s.cfg.ChromePath,
		CacheDir:     s.cfg.ChromeCacheDir,
		AutoDownload: s.cfg.AutoDownloadChrome,
	})
	if err != nil {
		return err
	}
	s.cfg.ChromePath = chromePath

	if err := s.startChromeLocked(chromePath, headless); err != nil {
		// One retry after force-releasing a stuck profile.
		s.closeLocked()
		releaseProfile(s.cfg.ProfileDir)
		time.Sleep(800 * time.Millisecond)
		if err2 := s.startChromeLocked(chromePath, headless); err2 != nil {
			return err2
		}
	}
	return nil
}

func (s *Session) startChromeLocked(chromePath string, headless bool) error {
	opts := append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.UserDataDir(s.cfg.ProfileDir),
		chromedp.Flag("disable-blink-features", "AutomationControlled"),
		chromedp.Flag("no-first-run", true),
		chromedp.Flag("no-default-browser-check", true),
		chromedp.Flag("disable-infobars", true),
		chromedp.Flag("disable-gpu", true),
		chromedp.UserAgent(s.cfg.UserAgent),
		chromedp.WindowSize(desktopW, desktopH),
		chromedp.ExecPath(chromePath),
	)
	if headless {
		opts = append(opts, chromedp.Flag("headless", "new"))
	} else {
		opts = append(opts, chromedp.Flag("headless", false))
	}

	allocCtx, cancel := chromedp.NewExecAllocator(context.Background(), opts...)
	tabCtx, tabCancel := newQuietContext(allocCtx)
	s.allocCtx = allocCtx
	s.cancel = cancel
	s.tabCtx = tabCtx
	s.tabCancel = tabCancel
	s.visible = !headless

	if err := chromedp.Run(s.tabCtx,
		network.Enable(),
		chromedp.ActionFunc(func(ctx context.Context) error {
			_, err := page.AddScriptToEvaluateOnNewDocument(`
Object.defineProperty(navigator, 'webdriver', { get: () => undefined });
window.chrome = window.chrome || { runtime: {} };
`).Do(ctx)
			return err
		}),
	); err != nil {
		detail := err.Error()
		s.closeLocked()
		return fmt.Errorf("%w: chrome failed to start: %s (profile=%s)", goofish.ErrBrowser, detail, s.cfg.ProfileDir)
	}
	return nil
}

func (s *Session) reviveTabLocked(navigateURL string) error {
	if s.allocCtx == nil || s.allocCtx.Err() != nil {
		return fmt.Errorf("%w: chrome allocator gone", goofish.ErrBrowser)
	}
	if s.tabCancel != nil {
		s.tabCancel()
		s.tabCancel = nil
		s.tabCtx = nil
	}
	tabCtx, tabCancel := newQuietContext(s.allocCtx)
	s.tabCtx = tabCtx
	s.tabCancel = tabCancel
	actions := []chromedp.Action{
		network.Enable(),
		chromedp.ActionFunc(func(ctx context.Context) error {
			_, err := page.AddScriptToEvaluateOnNewDocument(`
Object.defineProperty(navigator, 'webdriver', { get: () => undefined });
window.chrome = window.chrome || { runtime: {} };
`).Do(ctx)
			return err
		}),
	}
	if navigateURL != "" {
		actions = append(actions,
			chromedp.Navigate(navigateURL),
			chromedp.WaitReady("body", chromedp.ByQuery),
			chromedp.Sleep(1500*time.Millisecond),
		)
	}
	if err := chromedp.Run(s.tabCtx, actions...); err != nil {
		s.tabCancel()
		s.tabCancel = nil
		s.tabCtx = nil
		return fmt.Errorf("%w: revive tab: %v", goofish.ErrBrowser, err)
	}
	return nil
}

func (s *Session) runTab(timeout time.Duration, actions ...chromedp.Action) error {
	if s.tabCtx == nil || s.tabCtx.Err() != nil {
		if err := s.reviveTabLocked(homeURL); err != nil {
			return err
		}
	}
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	ctx, cancel := context.WithTimeout(s.tabCtx, timeout)
	defer cancel()

	done := make(chan error, 1)
	go func() {
		done <- chromedp.Run(ctx, actions...)
	}()

	hard := time.NewTimer(timeout + 3*time.Second)
	defer hard.Stop()
	select {
	case err := <-done:
		if err != nil && (s.tabCtx == nil || s.tabCtx.Err() != nil || isDeadline(err)) {
			_ = s.reviveTabLocked("")
		}
		return err
	case <-hard.C:
		if s.tabCancel != nil {
			s.tabCancel()
			s.tabCancel = nil
			s.tabCtx = nil
		}
		return fmt.Errorf("%w: tab hard-timeout after %s", goofish.ErrTimeout, timeout)
	}
}

func isDeadline(err error) bool {
	return err != nil && (errors.Is(err, context.DeadlineExceeded) ||
		strings.Contains(err.Error(), "context deadline exceeded") ||
		strings.Contains(err.Error(), "context canceled"))
}

func (s *Session) readCookies(navigateHome bool) ([]*network.Cookie, error) {
	var actions []chromedp.Action
	if navigateHome {
		actions = append(actions,
			chromedp.Navigate(homeURL),
			chromedp.WaitReady("body", chromedp.ByQuery),
			chromedp.Sleep(1200*time.Millisecond),
		)
	}
	var cookies []*network.Cookie
	actions = append(actions, chromedp.ActionFunc(func(ctx context.Context) error {
		var err error
		// Prefer domain-scoped cookies so about:blank / early tabs still work.
		cookies, err = network.GetCookies().WithURLs([]string{
			"https://www.goofish.com/",
			"https://goofish.com/",
			"https://passport.goofish.com/",
		}).Do(ctx)
		if err != nil || len(cookies) == 0 {
			cookies, err = network.GetCookies().Do(ctx)
		}
		return err
	}))
	return cookies, s.runTab(30*time.Second, actions...)
}

// readCookiesForGoofish loads goofish cookies; navigates home only if scoped read is empty.
func (s *Session) readCookiesForGoofish() ([]*network.Cookie, error) {
	cookies, err := s.readCookies(false)
	if err != nil {
		return nil, err
	}
	if _, ok := parseAccountFromCookies(cookies); ok {
		return cookies, nil
	}
	return s.readCookies(true)
}

// newQuietContext drops chromedp's CDP unmarshal noise (cookiePart/partitionKey)
// when system Chrome is newer than pinned cdproto.
func newQuietContext(parent context.Context) (context.Context, context.CancelFunc) {
	noop := func(string, ...any) {}
	return chromedp.NewContext(parent,
		chromedp.WithLogf(noop),
		chromedp.WithDebugf(noop),
		chromedp.WithErrorf(noop),
	)
}

func normalizeEvaluateResult(result any) ([]byte, error) {
	var raw []byte
	switch v := result.(type) {
	case nil:
		return nil, fmt.Errorf("%w: nil evaluate response", goofish.ErrBrowser)
	case string:
		raw = []byte(v)
	case []byte:
		raw = v
	default:
		b, err := json.Marshal(v)
		if err != nil {
			return nil, fmt.Errorf("%w: marshal evaluate response: %v", goofish.ErrBrowser, err)
		}
		raw = b
	}
	raw = []byte(strings.TrimSpace(string(raw)))
	if len(raw) >= 2 && raw[0] == '"' {
		var s string
		if err := json.Unmarshal(raw, &s); err == nil {
			s = strings.TrimSpace(s)
			if strings.HasPrefix(s, "{") || strings.HasPrefix(s, "[") {
				return []byte(s), nil
			}
		}
	}
	return raw, nil
}
