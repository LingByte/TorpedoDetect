// Copyright (c) 2026 lingbyte. All rights reserved.

package goofish

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/LingByte/TorpedoDetect/pkg/common/logger"
	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
	"go.uber.org/zap"
)

const (
	homeURL   = "https://www.goofish.com/"
	desktopUA = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36"
	desktopW  = 1440
	desktopH  = 900
)

// SessionConfig configures the persistent browser profile used for Goofish.
type SessionConfig struct {
	ProfileDir     string
	Headless       bool
	CallInterval   time.Duration // search mtop gap
	DetailInterval time.Duration // detail enrich gap (longer)
	UserAgent      string
	ChromePath     string // optional absolute path; empty → detect / auto-download
	// AutoDownloadChrome downloads Chrome for Testing into ChromeCacheDir when missing.
	AutoDownloadChrome bool
	ChromeCacheDir     string // default data/browsers/chrome-for-testing
}

// Session owns a Chromium profile and serializes Goofish page operations.
type Session struct {
	cfg SessionConfig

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

	loginMu     sync.Mutex
	loginCancel context.CancelFunc
	loginErr    error
	loginActive bool
	qrImage     string // data:image/png;base64,... for web UI
	qrAt        time.Time
	passport    *passportQRSession

	// Fast path for Status(): avoid relaunching Chrome + navigating home every poll.
	cachedAccount  Account
	cachedLoggedIn bool
	cachedAt       time.Time

	// Optional hook when cooldown / verify state changes (session pool persists to DB).
	onStateChange func()
}

// NewSession prepares a Goofish browser session (lazy start).
func NewSession(cfg SessionConfig) (*Session, error) {
	if cfg.ProfileDir == "" {
		cfg.ProfileDir = "data/goofish-profile"
	}
	if cfg.CallInterval <= 0 {
		cfg.CallInterval = 800 * time.Millisecond
	}
	if cfg.DetailInterval <= 0 {
		cfg.DetailInterval = 2500 * time.Millisecond
	}
	if cfg.UserAgent == "" {
		cfg.UserAgent = desktopUA
	}
	if err := os.MkdirAll(cfg.ProfileDir, 0o700); err != nil {
		return nil, err
	}
	return &Session{cfg: cfg}, nil
}

// Close shuts down the browser and any login waiter.
func (s *Session) Close() error {
	s.stopLoginWaiter()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closeLocked()
	return nil
}

func (s *Session) stopLoginWaiter() {
	s.loginMu.Lock()
	defer s.loginMu.Unlock()
	if s.loginCancel != nil {
		s.loginCancel()
		s.loginCancel = nil
	}
	s.loginActive = false
	s.qrImage = ""
	s.qrAt = time.Time{}
	s.passport = nil
}

func (s *Session) closeLocked() {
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
	// Give Chrome time to release profile locks, then clear stale singletons.
	time.Sleep(400 * time.Millisecond)
	clearProfileLocks(s.cfg.ProfileDir)
}

func (s *Session) ensureBrowser(headless bool) error {
	wantVisible := !headless
	if s.tabCtx != nil && s.tabCtx.Err() == nil {
		if s.visible == wantVisible {
			return nil
		}
		s.closeLocked()
	} else if s.allocCtx != nil && s.allocCtx.Err() == nil && s.visible == wantVisible {
		// chromedp cancels the tab context on the first Run error; revive tab only.
		return s.reviveTabLocked("")
	} else if s.tabCtx != nil {
		s.closeLocked()
	}

	clearProfileLocks(s.cfg.ProfileDir)

	chromePath := s.cfg.ChromePath
	if chromePath == "" {
		p, err := EnsureChrome(context.Background(), ChromeEnsureOptions{
			CacheDir:     s.cfg.ChromeCacheDir,
			AutoDownload: s.cfg.AutoDownloadChrome,
		})
		if err != nil {
			return err
		}
		chromePath = p
		s.cfg.ChromePath = p
	}
	if !looksLikeBrowser(chromePath) {
		return fmt.Errorf("%w: chrome binary not usable: %s", ErrChromeRequired, chromePath)
	}

	opts := append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.UserDataDir(s.cfg.ProfileDir),
		chromedp.Flag("disable-blink-features", "AutomationControlled"),
		chromedp.Flag("no-first-run", true),
		chromedp.Flag("no-default-browser-check", true),
		chromedp.Flag("disable-infobars", true),
		chromedp.UserAgent(s.cfg.UserAgent),
		chromedp.WindowSize(desktopW, desktopH),
	)
	if headless {
		// New headless is quieter; never pop a visible Chrome window for login/scan.
		opts = append(opts, chromedp.Flag("headless", "new"))
	} else {
		opts = append(opts, chromedp.Flag("headless", false))
	}
	// Pin dedicated Chrome for Testing when resolved — avoids colliding with user Chrome.app.
	if chromePath != "" {
		opts = append(opts, chromedp.ExecPath(chromePath))
	}

	allocCtx, cancel := chromedp.NewExecAllocator(context.Background(), opts...)
	tabCtx, tabCancel := chromedp.NewContext(allocCtx)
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
		return fmt.Errorf("%w: chrome failed to start: %s (profile=%s). 若刚清过会话或反复点登录，请等 2 秒再试；或点「清除会话」后重试", ErrBrowser, detail, s.cfg.ProfileDir)
	}
	return nil
}

// reviveTabLocked creates a fresh tab on the existing Chrome allocator.
// chromedp cancels the tab context after any Run error; allocator can stay alive.
func (s *Session) reviveTabLocked(navigateURL string) error {
	if s.allocCtx == nil || s.allocCtx.Err() != nil {
		return fmt.Errorf("%w: chrome allocator gone", ErrBrowser)
	}
	if s.tabCancel != nil {
		s.tabCancel()
		s.tabCancel = nil
		s.tabCtx = nil
	}
	tabCtx, tabCancel := chromedp.NewContext(s.allocCtx)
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
		return fmt.Errorf("%w: revive tab: %v", ErrBrowser, err)
	}
	return nil
}

// runTab runs actions on the current tab with a timeout.
// On timeout/cancel we hard-kill the tab: chromedp sometimes ignores ctx when CDP is wedged.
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
			s.killTabLocked()
		}
		return err
	case <-hard.C:
		s.killTabLocked()
		return fmt.Errorf("%w: tab hard-timeout after %s", ErrBrowser, timeout)
	}
}

func (s *Session) killTabLocked() {
	if s.tabCancel != nil {
		s.tabCancel()
	}
	s.tabCancel = nil
	s.tabCtx = nil
}

func isDeadline(err error) bool {
	return err != nil && (errors.Is(err, context.DeadlineExceeded) ||
		strings.Contains(err.Error(), "context deadline exceeded") ||
		strings.Contains(err.Error(), "context canceled"))
}

// Status describes login / cooldown state.
type Status struct {
	LoggedIn      bool      `json:"loggedIn"`
	Account       Account   `json:"account"`
	ProfileDir    string    `json:"profileDir"`
	Headless      bool      `json:"headless"`
	CooldownUntil time.Time `json:"cooldownUntil,omitempty"`
	InCooldown    bool      `json:"inCooldown"`
	NeedVerify    bool      `json:"needVerify"`
	VerifyURL     string    `json:"verifyUrl,omitempty"`
	LoginURL      string    `json:"loginUrl,omitempty"`
	LoginPending  bool      `json:"loginPending"`
	LoginError    string    `json:"loginError,omitempty"`
	QRImage       string    `json:"qrImage,omitempty"` // data URL for in-page scan
}

// Status returns current session status by inspecting cookies.
func (s *Session) Status(ctx context.Context) (Status, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.baseStatus()

	s.loginMu.Lock()
	st.LoginPending = s.loginActive
	st.QRImage = s.qrImage
	if s.loginErr != nil {
		st.LoginError = s.loginErr.Error()
	}
	loginPending := s.loginActive
	s.loginMu.Unlock()

	// Passport QR pending: do not touch Chrome — just return QR + pending flag.
	if loginPending {
		return st, nil
	}
	if s.visible {
		if s.tabCtx == nil {
			return st, nil
		}
		cookies, err := s.readCookies(false)
		if err != nil {
			return st, nil
		}
		if acc, ok := parseAccountFromCookies(cookies); ok {
			st.LoggedIn = true
			st.Account = acc
			s.rememberAccount(acc)
		}
		return st, nil
	}

	// Cached account: page switches should not wait for Chrome warm-up.
	if s.cachedLoggedIn && time.Since(s.cachedAt) < 10*time.Minute {
		st.LoggedIn = true
		st.Account = s.cachedAccount
		return st, nil
	}

	// Browser already up: read cookies without re-navigating home.
	if s.tabCtx != nil {
		cookies, err := s.readCookies(false)
		if err == nil {
			if acc, ok := parseAccountFromCookies(cookies); ok {
				st.LoggedIn = true
				st.Account = acc
				s.rememberAccount(acc)
				return st, nil
			}
			s.clearAccountCache()
			return st, nil
		}
	}

	if err := s.ensureBrowser(true); err != nil {
		// Fall back to cache if Chrome is briefly locked.
		if s.cachedLoggedIn {
			st.LoggedIn = true
			st.Account = s.cachedAccount
			return st, nil
		}
		return st, err
	}
	cookies, err := s.readCookies(true)
	if err != nil {
		if s.cachedLoggedIn {
			st.LoggedIn = true
			st.Account = s.cachedAccount
			return st, nil
		}
		return st, err
	}
	if acc, ok := parseAccountFromCookies(cookies); ok {
		st.LoggedIn = true
		st.Account = acc
		s.rememberAccount(acc)
	} else {
		s.clearAccountCache()
	}
	return st, nil
}

func (s *Session) rememberAccount(acc Account) {
	s.cachedAccount = acc
	s.cachedLoggedIn = true
	s.cachedAt = time.Now()
}

func (s *Session) clearAccountCache() {
	s.cachedAccount = Account{}
	s.cachedLoggedIn = false
	s.cachedAt = time.Time{}
}

func (s *Session) baseStatus() Status {
	return Status{
		ProfileDir:    s.cfg.ProfileDir,
		Headless:      s.cfg.Headless,
		CooldownUntil: s.cooldownUntil,
		InCooldown:    time.Now().Before(s.cooldownUntil),
		NeedVerify:    s.needVerify,
		VerifyURL:     s.verifyURL,
		LoginURL:      homeURL,
	}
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
		cookies, err = network.GetCookies().Do(ctx)
		return err
	}))
	if err := chromedp.Run(s.tabCtx, actions...); err != nil {
		return nil, err
	}
	return cookies, nil
}

// StartLoginInteractive generates a passport QR (HTTP, no Chrome window) for
// the web UI, then polls until the user confirms on the Xianyu app.
func (s *Session) StartLoginInteractive(timeout time.Duration) (Status, error) {
	if timeout <= 0 {
		timeout = 3 * time.Minute
	}

	s.stopLoginWaiter()
	s.mu.Lock()
	s.clearAccountCache()
	s.closeLocked()
	s.mu.Unlock()

	ctx, cancelGen := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancelGen()
	qr, passport, err := passportStartQR(ctx)
	if err != nil {
		return Status{}, fmt.Errorf("获取闲鱼登录二维码失败: %w", err)
	}

	waitCtx, cancel := context.WithTimeout(context.Background(), timeout)
	s.loginMu.Lock()
	s.loginCancel = cancel
	s.loginActive = true
	s.loginErr = nil
	s.qrImage = qr
	s.qrAt = time.Now()
	s.passport = passport
	s.loginMu.Unlock()

	go s.waitPassportLogin(waitCtx)

	st := s.baseStatus()
	st.LoginPending = true
	st.LoginURL = loginPageURL
	st.QRImage = qr
	return st, nil
}

func (s *Session) waitPassportLogin(ctx context.Context) {
	defer func() {
		s.loginMu.Lock()
		s.loginActive = false
		s.loginCancel = nil
		s.passport = nil
		s.loginMu.Unlock()
	}()

	ticker := time.NewTicker(1500 * time.Millisecond)
	defer ticker.Stop()
	lastStatus := ""

	for {
		select {
		case <-ctx.Done():
			s.loginMu.Lock()
			if ctx.Err() == context.DeadlineExceeded {
				s.loginErr = fmt.Errorf("扫码超时：请在闲鱼 App 扫码并确认（可点刷新二维码重试）")
			} else {
				s.loginErr = ctx.Err()
			}
			s.qrImage = ""
			s.loginMu.Unlock()
			return
		case <-ticker.C:
		}

		s.loginMu.Lock()
		p := s.passport
		s.loginMu.Unlock()
		if p == nil {
			return
		}

		res, err := p.poll(ctx)
		if err != nil {
			logger.Lg.Debug("passport qr poll", zap.Error(err))
			continue
		}
		if res.Status != lastStatus && res.Status != "" {
			logger.Lg.Info("passport qr status", zap.String("status", res.Status))
			lastStatus = res.Status
		}
		switch res.Status {
		case "NEW", "SCANED", "SCANNED", "":
			continue
		case "EXPIRED":
			s.loginMu.Lock()
			s.loginErr = fmt.Errorf("二维码已过期，请点击「刷新二维码」")
			s.qrImage = ""
			s.loginMu.Unlock()
			return
		case "CONFIRMED":
			if res.Token != "" {
				if err := p.completeLogin(ctx, res.Token); err != nil {
					logger.Lg.Warn("passport login_token", zap.Error(err))
				}
			}
			if res.IframeRedirectURL != "" {
				_ = p.followRedirect(ctx, res.IframeRedirectURL)
			}
			cookies := p.allCookies()
			if len(cookies) == 0 {
				cookies = res.Cookies
			}
			hasUnb := false
			for _, c := range cookies {
				if c != nil && c.Name == "unb" && c.Value != "" {
					hasUnb = true
					break
				}
			}
			if !hasUnb && res.IframeRedirect {
				s.loginMu.Lock()
				s.loginErr = fmt.Errorf("账号需要手机验证，请改用官方网页登录完成验证后再试")
				s.qrImage = ""
				s.loginMu.Unlock()
				return
			}
			if err := s.applyHTTPCookies(cookies); err != nil {
				s.loginMu.Lock()
				s.loginErr = fmt.Errorf("写入登录 Cookie 失败: %v", err)
				s.qrImage = ""
				s.loginMu.Unlock()
				return
			}
			s.loginMu.Lock()
			s.loginErr = nil
			s.qrImage = ""
			s.loginMu.Unlock()
			return
		default:
			// ignore unknown
		}
	}
}

func (s *Session) applyHTTPCookies(cookies []*http.Cookie) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureBrowser(true); err != nil {
		return err
	}
	_ = chromedp.Run(s.tabCtx, network.ClearBrowserCookies())

	seen := map[string]struct{}{}
	for _, c := range cookies {
		if c == nil || c.Name == "" {
			continue
		}
		key := c.Domain + "|" + c.Name + "|" + c.Path
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		domain := c.Domain
		if domain == "" {
			domain = ".goofish.com"
		}
		path := c.Path
		if path == "" {
			path = "/"
		}
		expr := cdp.TimeSinceEpoch(c.Expires)
		_ = chromedp.Run(s.tabCtx, chromedp.ActionFunc(func(ctx context.Context) error {
			p := network.SetCookie(c.Name, c.Value).
				WithDomain(domain).
				WithPath(path).
				WithHTTPOnly(c.HttpOnly).
				WithSecure(c.Secure)
			if !c.Expires.IsZero() {
				p = p.WithExpires(&expr)
			}
			return p.Do(ctx)
		}))
	}

	// Warm homepage so mtop tokens settle in profile.
	_ = chromedp.Run(s.tabCtx,
		chromedp.Navigate(homeURL),
		chromedp.WaitReady("body", chromedp.ByQuery),
		chromedp.Sleep(1500*time.Millisecond),
	)
	cookies2, err := s.readCookies(false)
	if err != nil {
		return err
	}
	acc, ok := parseAccountFromCookies(cookies2)
	if !ok {
		// Still accept if unb was in HTTP jar even if chromedp sync lagged.
		for _, c := range cookies {
			if c != nil && c.Name == "unb" && c.Value != "" {
				acc = Account{UserID: c.Value}
				ok = true
				break
			}
		}
	}
	if !ok {
		return fmt.Errorf("扫码已确认，但未拿到账号 cookie unb")
	}
	s.rememberAccount(acc)
	logger.Lg.Info("goofish passport login applied",
		zap.String("userId", acc.UserID),
		zap.String("nick", acc.Nick),
	)
	return nil
}

// LoginInteractive is kept for compatibility; prefer StartLoginInteractive.
func (s *Session) LoginInteractive(ctx context.Context, timeout time.Duration) (Status, error) {
	st, err := s.StartLoginInteractive(timeout)
	if err != nil {
		return Status{}, err
	}
	deadline := time.Now().Add(timeout)
	if timeout <= 0 {
		deadline = time.Now().Add(3 * time.Minute)
	}
	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			s.stopLoginWaiter()
			return Status{}, ctx.Err()
		case <-time.After(time.Second):
		}
		cur, err := s.Status(ctx)
		if err != nil {
			continue
		}
		if cur.LoggedIn {
			return cur, nil
		}
		if !cur.LoginPending && cur.LoginError != "" {
			return cur, fmt.Errorf("%s", cur.LoginError)
		}
	}
	return st, fmt.Errorf("login timed out")
}

// ClearProfile deletes the browser profile directory.
func (s *Session) ClearProfile() error {
	s.stopLoginWaiter()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closeLocked()
	s.clearAccountCache()
	clearProfileLocks(s.cfg.ProfileDir)
	return os.RemoveAll(s.cfg.ProfileDir)
}

func (s *Session) markCooldown(d time.Duration) {
	s.cooldownUntil = time.Now().Add(d)
	if s.onStateChange != nil {
		s.onStateChange()
	}
}

// MarkRisk sets need-verify + cooldown and optional punish URL.
func (s *Session) MarkRisk(d time.Duration, verifyURL string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.markRiskLocked(d, verifyURL)
}

// markRiskLocked is for callers that already hold s.mu (e.g. Collector.Search).
func (s *Session) markRiskLocked(d time.Duration, verifyURL string) {
	s.needVerify = true
	if verifyURL != "" {
		s.verifyURL = verifyURL
	}
	if d > 0 {
		s.cooldownUntil = time.Now().Add(d)
	}
	if s.onStateChange != nil {
		s.onStateChange()
	}
}

// ClearVerify clears captcha gate after the user confirms they passed it.
func (s *Session) ClearVerify() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.needVerify = false
	s.verifyURL = ""
	s.cooldownUntil = time.Time{}
	if s.onStateChange != nil {
		s.onStateChange()
	}
}

// ApplyPersistedState restores cooldown / verify from DB on pool load.
func (s *Session) ApplyPersistedState(cooldownUntil time.Time, needVerify bool, verifyURL string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cooldownUntil = cooldownUntil
	s.needVerify = needVerify
	s.verifyURL = verifyURL
}

// SetStateChangeHook registers a callback after risk/cooldown mutations.
func (s *Session) SetStateChangeHook(fn func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onStateChange = fn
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

func (s *Session) throttle() {
	s.throttleFor(s.cfg.CallInterval, 0)
}

// throttleDetail waits longer with jitter before idle.pc.detail calls.
func (s *Session) throttleDetail() {
	base := s.cfg.DetailInterval
	if base <= 0 {
		base = 2500 * time.Millisecond
	}
	jitter := time.Duration(0)
	if base > time.Second {
		jitter = time.Duration(rand.Int63n(int64(base / 2)))
	}
	s.throttleFor(base+jitter, 0)
}

func (s *Session) throttleFor(minGap, _ time.Duration) {
	wait := minGap - time.Since(s.lastCall)
	if wait > 0 {
		time.Sleep(wait)
	}
	s.lastCall = time.Now()
}

// ProfilePath returns absolute profile directory.
func (s *Session) ProfilePath() string {
	p, err := filepath.Abs(s.cfg.ProfileDir)
	if err != nil {
		return s.cfg.ProfileDir
	}
	return p
}

func clearProfileLocks(dir string) {
	for _, name := range []string{"SingletonLock", "SingletonSocket", "SingletonCookie"} {
		_ = os.Remove(filepath.Join(dir, name))
	}
	// Chromium sometimes leaves DevToolsActivePort pointing at a dead process.
	_ = os.Remove(filepath.Join(dir, "DevToolsActivePort"))
}
