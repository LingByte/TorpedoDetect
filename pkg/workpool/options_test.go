// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package workpool

import (
	"testing"
	"time"
)

func TestConfigDefaults(t *testing.T) {
	c := (Config{}).withDefaults()
	if c.Name != "default" || c.Workers != 4 || c.QueueSize != 256 {
		t.Fatalf("%+v", c)
	}
	if c.Overflow != OverflowReject {
		t.Fatalf("overflow=%s", c.Overflow)
	}
	if c.DefaultMaxAttempts != 3 || c.Store == nil || c.Logger == nil {
		t.Fatal("defaults incomplete")
	}
	if c.PersistLogs == nil || !*c.PersistLogs {
		t.Fatal("PersistLogs")
	}
	if c.ResumeOnStart == nil || !*c.ResumeOnStart {
		t.Fatal("ResumeOnStart")
	}
}

func TestBackoff(t *testing.T) {
	c := Config{RetryBase: time.Second, RetryMax: 8 * time.Second}.withDefaults()
	if c.backoff(1) != time.Second {
		t.Fatal(c.backoff(1))
	}
	if c.backoff(2) != 2*time.Second {
		t.Fatal(c.backoff(2))
	}
	if c.backoff(4) != 8*time.Second {
		t.Fatal(c.backoff(4))
	}
	if c.backoff(10) != 8*time.Second {
		t.Fatal(c.backoff(10))
	}
}
