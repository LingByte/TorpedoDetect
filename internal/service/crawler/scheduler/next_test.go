// Copyright (c) 2026 lingbyte. All rights reserved.

package scheduler

import (
	"errors"
	"testing"
	"time"
)

func TestNormalizeSpec(t *testing.T) {
	if err := normalizeSpec(nil); !errors.Is(err, ErrInvalidSpec) {
		t.Fatal(err)
	}
	if err := normalizeSpec(&Spec{Kind: KindCron}); err == nil {
		t.Fatal("cron expr")
	}
	if err := normalizeSpec(&Spec{Kind: KindInterval, Every: 0}); err == nil {
		t.Fatal("every")
	}
	if err := normalizeSpec(&Spec{Kind: KindAt}); err == nil {
		t.Fatal("at")
	}
	if err := normalizeSpec(&Spec{Kind: "nope"}); err == nil {
		t.Fatal("kind")
	}
	s := Spec{Kind: KindOnce}
	if err := normalizeSpec(&s); err != nil || s.MaxRuns != 1 || s.Miss != MissSkip {
		t.Fatalf("%+v %v", s, err)
	}
	s = Spec{Kind: KindCron, Expr: "*/5 * * * *"}
	if err := normalizeSpec(&s); err != nil {
		t.Fatal(err)
	}
}

func TestNextAfter(t *testing.T) {
	now := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	n, err := nextAfter(Spec{Kind: KindInterval, Every: time.Minute}, now)
	if err != nil || !n.Equal(now.Add(time.Minute)) {
		t.Fatal(n, err)
	}
	at := now.Add(time.Hour)
	n, err = nextAfter(Spec{Kind: KindAt, At: at}, now)
	if err != nil || !n.Equal(at) {
		t.Fatal(n, err)
	}
	n, err = nextAfter(Spec{Kind: KindAt, At: now.Add(-time.Second)}, now)
	if err != nil || !n.IsZero() {
		t.Fatal(n, err)
	}
	n, err = nextAfter(Spec{Kind: KindOnce}, now)
	if err != nil || !n.Equal(now) {
		t.Fatal(n, err)
	}
	n, err = nextAfter(Spec{Kind: KindCron, Expr: "@hourly"}, now)
	if err != nil || n.Before(now) || n.IsZero() {
		t.Fatal(n, err)
	}
}

func TestExhausted(t *testing.T) {
	if exhausted(&Entry{Spec: Spec{MaxRuns: 0}, RunCount: 99}) {
		t.Fatal("unlimited")
	}
	if !exhausted(&Entry{Spec: Spec{MaxRuns: 2}, RunCount: 2}) {
		t.Fatal("exhausted")
	}
}
