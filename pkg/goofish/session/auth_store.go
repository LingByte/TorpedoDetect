package session

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
)

const authCookiesFile = "goofish-auth-cookies.json"

type storedCookie struct {
	Name     string  `json:"name"`
	Value    string  `json:"value"`
	Domain   string  `json:"domain"`
	Path     string  `json:"path"`
	Expires  float64 `json:"expires,omitempty"` // unix seconds; 0 = stretch on restore
	HTTPOnly bool    `json:"httpOnly"`
	Secure   bool    `json:"secure"`
}

func (s *Session) authCookiesPath() string {
	return filepath.Join(s.cfg.ProfileDir, authCookiesFile)
}

func (s *Session) saveNetworkAuthCookies(cookies []*network.Cookie) error {
	out := make([]storedCookie, 0, len(cookies))
	for _, c := range cookies {
		if c == nil || c.Name == "" || c.Value == "" {
			continue
		}
		domain := c.Domain
		if domain == "" {
			domain = ".goofish.com"
		}
		path := c.Path
		if path == "" {
			path = "/"
		}
		out = append(out, storedCookie{
			Name:     c.Name,
			Value:    c.Value,
			Domain:   domain,
			Path:     path,
			Expires:  c.Expires,
			HTTPOnly: c.HTTPOnly,
			Secure:   c.Secure,
		})
	}
	return s.writeAuthCookies(out)
}

func (s *Session) saveHTTPAuthCookies(cookies []*http.Cookie) error {
	out := make([]storedCookie, 0, len(cookies))
	for _, c := range cookies {
		if c == nil || c.Name == "" || c.Value == "" {
			continue
		}
		domain := c.Domain
		if domain == "" {
			domain = ".goofish.com"
		}
		path := c.Path
		if path == "" {
			path = "/"
		}
		exp := 0.0
		if !c.Expires.IsZero() {
			exp = float64(c.Expires.Unix())
		}
		out = append(out, storedCookie{
			Name:     c.Name,
			Value:    c.Value,
			Domain:   domain,
			Path:     path,
			Expires:  exp,
			HTTPOnly: c.HttpOnly,
			Secure:   c.Secure,
		})
	}
	return s.writeAuthCookies(out)
}

func (s *Session) writeAuthCookies(out []storedCookie) error {
	if len(out) == 0 {
		return nil
	}
	// Dedup by domain|name|path, keep last.
	seen := map[string]storedCookie{}
	order := make([]string, 0, len(out))
	for _, c := range out {
		key := c.Domain + "|" + c.Name + "|" + c.Path
		if _, ok := seen[key]; !ok {
			order = append(order, key)
		}
		seen[key] = c
	}
	final := make([]storedCookie, 0, len(order))
	for _, key := range order {
		final = append(final, seen[key])
	}
	raw, err := json.MarshalIndent(final, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.authCookiesPath(), raw, 0o600)
}

func (s *Session) loadStoredAuthCookies() ([]storedCookie, error) {
	raw, err := os.ReadFile(s.authCookiesPath())
	if err != nil {
		return nil, err
	}
	var out []storedCookie
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// restoreAuthCookiesLocked injects sidecar cookies when Chrome jar has no unb.
// Call under WithLock after ensureBrowser.
func (s *Session) restoreAuthCookiesLocked() error {
	stored, err := s.loadStoredAuthCookies()
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if len(stored) == 0 {
		return nil
	}
	hasUnb := false
	for _, c := range stored {
		if c.Name == "unb" && strings.TrimSpace(c.Value) != "" {
			hasUnb = true
			break
		}
	}
	if !hasUnb {
		return nil
	}

	falloff := time.Now().Add(180 * 24 * time.Hour).Unix()
	for _, c := range stored {
		domain := c.Domain
		if domain == "" {
			domain = ".goofish.com"
		}
		path := c.Path
		if path == "" {
			path = "/"
		}
		expUnix := int64(c.Expires)
		if expUnix <= 0 {
			expUnix = falloff
		}
		expr := cdp.TimeSinceEpoch(time.Unix(expUnix, 0))
		_ = chromedp.Run(s.tabCtx, chromedp.ActionFunc(func(ctx context.Context) error {
			return network.SetCookie(c.Name, c.Value).
				WithDomain(domain).
				WithPath(path).
				WithHTTPOnly(c.HTTPOnly).
				WithSecure(c.Secure).
				WithExpires(&expr).
				Do(ctx)
		}))
	}
	return nil
}
