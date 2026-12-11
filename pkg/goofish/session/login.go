package session

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"github.com/LingByte/TorpedoDetect/pkg/goofish"
	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
)

// QRLogin is an in-flight passport QR login (PNG ready, waiting for App confirm).
type QRLogin struct {
	PNG  []byte
	Path string

	session  *Session
	passport *passportQRSession
}

// StartQRLogin generates a passport QR PNG and returns a waiter for App confirm.
// qrPNGPath empty → <ProfileDir>/login-qr.png
func (s *Session) StartQRLogin(ctx context.Context, qrPNGPath string) (*QRLogin, error) {
	if qrPNGPath == "" {
		qrPNGPath = filepath.Join(s.cfg.ProfileDir, "login-qr.png")
	}
	if err := os.MkdirAll(filepath.Dir(qrPNGPath), 0o755); err != nil {
		return nil, err
	}

	genCtx, cancelGen := context.WithTimeout(ctx, 25*time.Second)
	png, _, passport, err := passportStartQR(genCtx)
	cancelGen()
	if err != nil {
		return nil, fmt.Errorf("获取登录二维码失败: %w", err)
	}
	if err := os.WriteFile(qrPNGPath, png, 0o644); err != nil {
		return nil, fmt.Errorf("写入二维码文件: %w", err)
	}

	return &QRLogin{
		PNG:      png,
		Path:     qrPNGPath,
		session:  s,
		passport: passport,
	}, nil
}

// CleanupPNG removes the local QR image (safe to call more than once).
func (q *QRLogin) CleanupPNG() {
	if q == nil || q.Path == "" {
		return
	}
	_ = os.Remove(q.Path)
}

// Wait blocks until the 闲鱼 App confirms the QR (or timeout / expiry).
// The local QR PNG is deleted when Wait returns (success, expiry, cancel, or error).
func (q *QRLogin) Wait(ctx context.Context, timeout time.Duration) (goofish.Account, error) {
	return q.WaitNotify(ctx, timeout, nil)
}

// WaitNotify is Wait with an optional status callback (passport: NEW/SCANNED/CONFIRMED/EXPIRED…).
func (q *QRLogin) WaitNotify(ctx context.Context, timeout time.Duration, onStatus func(status string)) (goofish.Account, error) {
	if q == nil || q.passport == nil || q.session == nil {
		return goofish.Account{}, fmt.Errorf("二维码登录未初始化")
	}
	defer q.CleanupPNG()

	if timeout <= 0 {
		timeout = 3 * time.Minute
	}

	waitCtx, cancelWait := context.WithTimeout(ctx, timeout)
	defer cancelWait()

	ticker := time.NewTicker(1500 * time.Millisecond)
	defer ticker.Stop()
	lastStatus := ""
	notify := func(status string) {
		if status == "" || status == lastStatus {
			return
		}
		lastStatus = status
		fmt.Fprintf(os.Stderr, "二维码状态: %s\n", status)
		if onStatus != nil {
			onStatus(status)
		}
	}
	notify("NEW")

	for {
		select {
		case <-waitCtx.Done():
			if waitCtx.Err() == context.DeadlineExceeded {
				return goofish.Account{}, fmt.Errorf("扫码超时：请重试并在闲鱼 App 确认登录")
			}
			return goofish.Account{}, waitCtx.Err()
		case <-ticker.C:
		}

		res, err := q.passport.poll(waitCtx)
		if err != nil {
			continue
		}
		if res.Status != "" {
			notify(res.Status)
		}
		switch res.Status {
		case "NEW", "SCANED", "SCANNED", "":
			continue
		case "EXPIRED":
			return goofish.Account{}, fmt.Errorf("二维码已过期，请重新扫码")
		case "CONFIRMED":
			notify("CONFIRMED")
			if res.Token != "" {
				_ = q.passport.completeLogin(waitCtx, res.Token)
			}
			if res.IframeRedirectURL != "" {
				_ = q.passport.followRedirect(waitCtx, res.IframeRedirectURL)
			}
			cookies := q.passport.allCookies()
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
				return goofish.Account{}, fmt.Errorf("账号需要手机验证，请用网页完成验证后再试")
			}
			notify("APPLYING")
			acc, err := q.session.applyHTTPCookies(cookies)
			if err != nil {
				return goofish.Account{}, err
			}
			fmt.Fprintf(os.Stderr, "登录成功 userId=%s nick=%s\n", acc.UserID, acc.Nick)
			return acc, nil
		}
	}
}

// LoginWithQR writes a passport QR PNG, waits for 闲鱼 App scan/confirm,
// then injects cookies into the Chrome profile so Search can run.
//
// qrPNGPath empty → <ProfileDir>/login-qr.png
func (s *Session) LoginWithQR(ctx context.Context, qrPNGPath string, timeout time.Duration) (goofish.Account, error) {
	qr, err := s.StartQRLogin(ctx, qrPNGPath)
	if err != nil {
		return goofish.Account{}, err
	}
	abs, _ := filepath.Abs(qr.Path)
	fmt.Fprintf(os.Stderr, "请用闲鱼 App 扫码登录:\n  %s\n", abs)
	_ = openPath(abs)
	return qr.Wait(ctx, timeout)
}

func (s *Session) applyHTTPCookies(cookies []*http.Cookie) (goofish.Account, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.ensureBrowser(true); err != nil {
		return goofish.Account{}, err
	}
	_ = chromedp.Run(s.tabCtx, network.ClearBrowserCookies())

	// Session cookies (Expires zero) vanish when Chrome exits; stretch them.
	falloff := time.Now().Add(180 * 24 * time.Hour)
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
		exp := c.Expires
		if exp.IsZero() {
			exp = falloff
		}
		expr := cdp.TimeSinceEpoch(exp)
		_ = chromedp.Run(s.tabCtx, chromedp.ActionFunc(func(ctx context.Context) error {
			return network.SetCookie(c.Name, c.Value).
				WithDomain(domain).
				WithPath(path).
				WithHTTPOnly(c.HttpOnly).
				WithSecure(c.Secure).
				WithExpires(&expr).
				Do(ctx)
		}))
	}

	// Sidecar file survives force-killed Chrome / incomplete profile flush.
	_ = s.saveHTTPAuthCookies(cookies)

	_ = chromedp.Run(s.tabCtx,
		chromedp.Navigate(homeURL),
		chromedp.WaitReady("body", chromedp.ByQuery),
		chromedp.Sleep(1500*time.Millisecond),
	)
	cookies2, err := s.readCookies(false)
	if err != nil {
		return goofish.Account{}, err
	}
	acc, ok := parseAccountFromCookies(cookies2)
	if !ok {
		for _, c := range cookies {
			if c != nil && c.Name == "unb" && c.Value != "" {
				acc = goofish.Account{UserID: c.Value}
				ok = true
				break
			}
		}
	}
	if !ok {
		return goofish.Account{}, fmt.Errorf("扫码已确认，但未拿到账号 cookie unb")
	}
	_ = s.saveNetworkAuthCookies(cookies2)
	return acc, nil
}

func openPath(path string) error {
	switch runtime.GOOS {
	case "windows":
		return exec.Command("cmd", "/c", "start", "", path).Start()
	case "darwin":
		return exec.Command("open", path).Start()
	default:
		return exec.Command("xdg-open", path).Start()
	}
}
