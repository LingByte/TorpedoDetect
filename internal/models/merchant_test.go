// Copyright (c) 2026 lingbyte. All rights reserved.

package models

import "testing"

func TestMerchantKey(t *testing.T) {
	if got := MerchantKey("123", "n"); got != "123" {
		t.Fatalf("prefer seller id, got %q", got)
	}
	if got := MerchantKey("", "tbNick"); got != "nick:tbNick" {
		t.Fatalf("nick fallback, got %q", got)
	}
	if got := MerchantKey("nick:tbNick", "tbNick"); got != "nick:tbNick" {
		t.Fatalf("keep nick key, got %q", got)
	}
	if got := MerchantKey("0", "x"); got != "nick:x" {
		t.Fatalf("reject zero id, got %q", got)
	}
}

func TestIsNickKey(t *testing.T) {
	if !IsNickKey("nick:a") {
		t.Fatal("expected nick key")
	}
	if IsNickKey("123") {
		t.Fatal("real id is not nick key")
	}
}
