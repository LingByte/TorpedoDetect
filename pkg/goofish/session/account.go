package session

import (
	"net/url"
	"strings"

	"github.com/chromedp/cdproto/network"
	"github.com/LingByte/TorpedoDetect/pkg/goofish"
)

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

func parseAccountFromCookies(cookies []*network.Cookie) (goofish.Account, bool) {
	m := cookieMap(cookies)
	userID := strings.TrimSpace(m["unb"])
	if userID == "" {
		return goofish.Account{}, false
	}
	nick := firstNonEmpty(
		decodeCookieValue(m["tracknick"]),
		decodeCookieValue(m["lgc"]),
		decodeCookieValue(m["dnk"]),
		decodeCookieValue(m["sn"]),
	)
	return goofish.Account{UserID: userID, Nick: nick}, true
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
