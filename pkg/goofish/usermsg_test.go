package goofish

import (
	"errors"
	"strings"
	"testing"
)

func TestUserMessageRiskWithURL(t *testing.T) {
	err := WrapRisk(ErrNeedCaptcha, "https://example.com/punish")
	msg := UserMessage(err)
	if !strings.Contains(msg, "人工验证") || !strings.Contains(msg, "https://example.com/punish") {
		t.Fatalf("msg=%q", msg)
	}
}

func TestWrapRiskIdempotent(t *testing.T) {
	err := WrapRisk(ErrRiskControl, "u1")
	err2 := WrapRisk(err, "u2")
	if RiskVerifyURL(err2) != "u1" {
		t.Fatalf("keep first url, got %q", RiskVerifyURL(err2))
	}
	if !errors.Is(err2, ErrRiskControl) {
		t.Fatal("unwrap")
	}
}

func TestIsRiskErrWrapped(t *testing.T) {
	err := WrapRisk(ErrRateLimited, "")
	if !IsRiskErr(err) {
		t.Fatal("expected risk")
	}
}
