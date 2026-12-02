// Copyright (c) 2026 lingbyte. All rights reserved.

package goofish

import (
	"net/url"
	"strings"

	"github.com/chromedp/cdproto/network"
)

// Account is the signed-in Goofish/Xianyu identity extracted from cookies.
type Account struct {
	UserID string `json:"userId,omitempty"`
	Nick   string `json:"nick,omitempty"`
}

// cookieMap indexes cookies by name (last write wins).
func cookieMap(cookies []*network.Cookie) map[string]string {
	out := make(map[string]string, len(cookies))
	for _, c := range cookies {
		if c == nil || c.Name == "" {
			continue
		}
		out[c.Name] = c.Value
	}
	return out
}

// parseAccountFromCookies extracts a real user identity.
// Guest sessions often have _m_h5_tk for mtop signing — that alone is NOT login.
// A valid login needs user id cookie `unb` (and ideally `_m_h5_tk`).
func parseAccountFromCookies(cookies []*network.Cookie) (Account, bool) {
	m := cookieMap(cookies)
	userID := strings.TrimSpace(m["unb"])
	if userID == "" {
		return Account{}, false
	}
	// Prefer sessions that also have mtop token; still accept unb-only as logged-in.
	nick := firstNonEmpty(
		decodeCookieValue(m["tracknick"]),
		decodeCookieValue(m["lgc"]),
		decodeCookieValue(m["dnk"]),
		decodeCookieValue(m["sn"]),
	)
	return Account{UserID: userID, Nick: nick}, true
}

func decodeCookieValue(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return ""
	}
	if dec, err := url.QueryUnescape(v); err == nil {
		return strings.TrimSpace(dec)
	}
	return v
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
