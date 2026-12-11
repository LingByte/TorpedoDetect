package session

import (
	"context"
	"time"

	"github.com/LingByte/TorpedoDetect/pkg/goofish"
)

// Health is a snapshot of login / risk / browser readiness.
type Health struct {
	LoggedIn      bool
	Account       goofish.Account
	ProfileDir    string
	NeedVerify    bool
	VerifyURL     string
	InCooldown    bool
	CooldownUntil time.Time
	BrowserOK     bool
	Error         string `json:",omitempty"`
}

// CheckHealth starts (or reuses) the browser, reads cookies, and reports login/risk.
func (s *Session) CheckHealth(ctx context.Context) (Health, error) {
	h := Health{
		ProfileDir: s.ProfilePath(),
	}
	err := s.WithLock(func() error {
		h.NeedVerify = s.needVerify
		h.VerifyURL = s.verifyURL
		h.CooldownUntil = s.cooldownUntil
		h.InCooldown = time.Now().Before(s.cooldownUntil)

		if err := s.ensureBrowser(s.cfg.Headless); err != nil {
			h.BrowserOK = false
			h.Error = err.Error()
			return err
		}
		h.BrowserOK = true

		cookies, err := s.readCookiesForGoofish()
		if err != nil {
			h.Error = err.Error()
			return err
		}
		if acc, ok := parseAccountFromCookies(cookies); ok {
			h.LoggedIn = true
			h.Account = acc
			return nil
		}
		if rerr := s.restoreAuthCookiesLocked(); rerr == nil {
			cookies, err = s.readCookiesForGoofish()
			if err != nil {
				h.Error = err.Error()
				return err
			}
			if acc, ok := parseAccountFromCookies(cookies); ok {
				h.LoggedIn = true
				h.Account = acc
			}
		}
		return nil
	})
	select {
	case <-ctx.Done():
		if err == nil {
			err = ctx.Err()
		}
	default:
	}
	return h, err
}
