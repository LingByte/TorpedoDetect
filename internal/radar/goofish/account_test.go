package goofish

import (
	"testing"

	"github.com/chromedp/cdproto/network"
)

func TestParseAccountRejectsGuestToken(t *testing.T) {
	cookies := []*network.Cookie{
		{Name: "_m_h5_tk", Value: "abc_123"},
		{Name: "_m_h5_tk_enc", Value: "xyz"},
	}
	if _, ok := parseAccountFromCookies(cookies); ok {
		t.Fatal("guest token must not count as logged in")
	}
}

func TestParseAccountRequiresUnb(t *testing.T) {
	cookies := []*network.Cookie{
		{Name: "unb", Value: "2208123456789"},
		{Name: "tracknick", Value: "%E5%BC%A0%E4%B8%89"},
		{Name: "_m_h5_tk", Value: "abc"},
	}
	acc, ok := parseAccountFromCookies(cookies)
	if !ok {
		t.Fatal("expected logged in")
	}
	if acc.UserID != "2208123456789" {
		t.Fatalf("userId=%s", acc.UserID)
	}
	if acc.Nick != "张三" {
		t.Fatalf("nick=%q", acc.Nick)
	}
}
