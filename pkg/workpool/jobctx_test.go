// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package workpool

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"
)

func TestJobContextLoggingAndResult(t *testing.T) {
	store := NewMemoryStore()
	pool, err := New(Config{
		Name:    "jc",
		Workers: 1,
		Store:   store,
		Handlers: map[string]Handler{
			"noop": func(ctx JobContext) error { return nil },
		},
		ResumeOnStart: boolPtr(false),
	})
	if err != nil {
		t.Fatal(err)
	}
	jc := &jobContext{
		Context: context.Background(),
		pool:    pool,
		job:     Job{ID: "j1", Kind: "noop", Attempts: 2, Pool: "jc"},
	}
	if jc.Attempt() != 2 {
		t.Fatal(jc.Attempt())
	}
	jc.Infof("info %d", 1)
	jc.Warnf("warn")
	jc.Errorf("err")
	jc.Log("debug", "dbg", F("n", 7))
	if err := jc.SetResult(map[string]int{"v": 3}); err != nil {
		t.Fatal(err)
	}
	var m map[string]int
	if err := json.Unmarshal(jc.result, &m); err != nil || m["v"] != 3 {
		t.Fatal(m, err)
	}
	_ = jc.SetResult(json.RawMessage(`{"x":1}`))
	_ = jc.SetResult([]byte(`{"y":2}`))
	_ = jc.SetResult(nil)

	logs, err := store.ListLogs(context.Background(), "j1", 0)
	if err != nil || len(logs) < 4 {
		t.Fatalf("logs=%d err=%v", len(logs), err)
	}
}

func TestWaitUntil(t *testing.T) {
	ctx := context.Background()
	clock := time.Now
	if err := waitUntil(ctx, clock, time.Now().Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
	cctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := waitUntil(cctx, clock, time.Now().Add(time.Hour)); !errors.Is(err, context.Canceled) {
		t.Fatalf("err=%v", err)
	}
}

func boolPtr(v bool) *bool { return &v }
