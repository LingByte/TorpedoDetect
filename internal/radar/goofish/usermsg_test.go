// Copyright (c) 2026 lingbyte. All rights reserved.

package goofish

import (
	"fmt"
	"strings"
	"testing"
)

func TestUserMessageNotLoggedIn(t *testing.T) {
	msg := UserMessage(ErrNotLoggedIn)
	if !strings.Contains(msg, "会话") || !strings.Contains(msg, "登录") {
		t.Fatalf("unexpected msg: %q", msg)
	}
	wrapped := fmt.Errorf("search: %w", ErrNotLoggedIn)
	if UserMessage(wrapped) != msg {
		t.Fatalf("wrapped mismatch: %q vs %q", UserMessage(wrapped), msg)
	}
}

func TestFriendlyScanMessageLegacy(t *testing.T) {
	got := FriendlyScanMessage("goofish session missing; open login window first")
	if !strings.Contains(got, "会话") || !strings.Contains(got, "登录") {
		t.Fatalf("unexpected: %q", got)
	}
	got = FriendlyScanMessage("goofish api timeout: TIMEOUT::接口超时")
	if !strings.Contains(got, "超时") {
		t.Fatalf("unexpected: %q", got)
	}
}
