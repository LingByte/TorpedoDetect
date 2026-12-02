// Copyright (c) 2026 lingbyte. All rights reserved.

package goofish

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/LingByte/TorpedoDetect/pkg/common/logger"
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
	ProfileDir   string
	Headless     bool
	CallInterval time.Duration
	UserAgent    string
	ChromePath   string // optional absolute path; empty = chromedp bundled Chrome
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
	visible       bool

	loginMu     sync.Mutex
	loginCancel context.CancelFunc
	loginErr    error
	loginActive bool

	// Fast path for Status(): avoid relaunching Chrome + navigating home every poll.
	cachedAccount   Account
	cachedLoggedIn  bool
	cachedAt        time.Time
}

// NewSession prepares a Goofish browser session (lazy start).
func NewSession(cfg SessionConfig) (*Session, error) {
	if cfg.ProfileDir == "" {
		cfg.ProfileDir = "data/goofish-profile"
	}
	if cfg.CallInterval <= 0 {
		cfg.CallInterval = 400 * time.Millisecond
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
	if s.tabCtx != nil {
		wantVisible := !headless
		if s.visible == wantVisible {
			return nil
		}
		s.closeLocked()
	}

	clearProfileLocks(s.cfg.ProfileDir)

	opts := append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.UserDataDir(s.cfg.ProfileDir),
		chromedp.Flag("headless", headless),
		chromedp.Flag("disable-blink-features", "AutomationControlled"),
		chromedp.Flag("no-first-run", true),
		chromedp.Flag("no-default-browser-check", true),
		chromedp.Flag("disable-infobars", true),
		chromedp.UserAgent(s.cfg.UserAgent),
		chromedp.WindowSize(desktopW, desktopH),
	)
	// Only pin a system browser when explicitly configured.
	// Auto-using Chrome.app often collides with the user's normal Chrome / SingletonLock.
	if s.cfg.ChromePath != "" {
		opts = append(opts, chromedp.ExecPath(s.cfg.ChromePath))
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

// Status describes login / cooldown state.
type Status struct {
	LoggedIn      bool      `json:"loggedIn"`
	Account       Account   `json:"account"`
	ProfileDir    string    `json:"profileDir"`
	Headless      bool      `json:"headless"`
	CooldownUntil time.Time `json:"cooldownUntil,omitempty"`
	InCooldown    bool      `json:"inCooldown"`
	LoginURL      string    `json:"loginUrl,omitempty"`
	LoginPending  bool      `json:"loginPending"`
	LoginError    string    `json:"loginError,omitempty"`
}

// Status returns current session status by inspecting cookies.
func (s *Session) Status(ctx context.Context) (Status, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.baseStatus()

	s.loginMu.Lock()
	st.LoginPending = s.loginActive
	if s.loginErr != nil {
		st.LoginError = s.loginErr.Error()
	}
	loginPending := s.loginActive
	s.loginMu.Unlock()

	// During interactive login keep the visible window; do NOT flip to headless.
	if loginPending || s.visible {
		if s.tabCtx == nil {
			return st, nil
		}
		cookies, err := s.readCookies(false)
		if err != nil {
			return st, nil // transient; keep pending UI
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

// StartLoginInteractive opens a visible desktop browser asynchronously and
// waits for cookie `unb` in the background. Returns immediately so HTTP
// middleware timeouts do not kill the QR flow.
func (s *Session) StartLoginInteractive(timeout time.Duration) (Status, error) {
	if timeout <= 0 {
		timeout = 3 * time.Minute
	}

	s.stopLoginWaiter()

	s.mu.Lock()
	s.closeLocked()
	if err := s.ensureBrowser(false); err != nil {
		s.mu.Unlock()
		return Status{}, err
	}
	logger.Lg.Info("goofish desktop login window opened",
		zap.String("url", homeURL),
		zap.String("hint", "scan QR / password login in the opened window"),
	)
	if err := chromedp.Run(s.tabCtx,
		chromedp.Navigate(homeURL),
		chromedp.WaitReady("body", chromedp.ByQuery),
	); err != nil {
		s.closeLocked()
		s.mu.Unlock()
		return Status{}, fmt.Errorf("%w: navigate home: %v", ErrBrowser, err)
	}
	s.mu.Unlock()

	waitCtx, cancel := context.WithTimeout(context.Background(), timeout)
	s.loginMu.Lock()
	s.loginCancel = cancel
	s.loginActive = true
	s.loginErr = nil
	s.loginMu.Unlock()

	go s.waitLogin(waitCtx, timeout)

	st := s.baseStatus()
	st.LoginPending = true
	st.LoginURL = homeURL
	return st, nil
}

func (s *Session) waitLogin(ctx context.Context, _ time.Duration) {
	defer func() {
		s.loginMu.Lock()
		s.loginActive = false
		s.loginCancel = nil
		s.loginMu.Unlock()
	}()

	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			s.loginMu.Lock()
			if ctx.Err() == context.DeadlineExceeded {
				s.loginErr = fmt.Errorf("login timed out: finish QR/password on %s (need cookie unb)", homeURL)
			} else {
				s.loginErr = ctx.Err()
			}
			s.loginMu.Unlock()
			return
		case <-ticker.C:
		}

		s.mu.Lock()
		if s.tabCtx == nil {
			s.mu.Unlock()
			s.loginMu.Lock()
			s.loginErr = fmt.Errorf("login browser closed unexpectedly")
			s.loginMu.Unlock()
			return
		}
		cookies, err := s.readCookies(false)
		s.mu.Unlock()
		if err != nil {
			continue
		}
		acc, ok := parseAccountFromCookies(cookies)
		if !ok {
			continue
		}
		logger.Lg.Info("goofish login detected",
			zap.String("userId", acc.UserID),
			zap.String("nick", acc.Nick),
		)
		// Switch to configured scan mode with same profile.
		s.mu.Lock()
		s.rememberAccount(acc)
		s.closeLocked()
		_ = s.ensureBrowser(s.cfg.Headless)
		s.mu.Unlock()

		s.loginMu.Lock()
		s.loginErr = nil
		s.loginMu.Unlock()
		return
	}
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
}

func (s *Session) throttle() {
	wait := s.cfg.CallInterval - time.Since(s.lastCall)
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
