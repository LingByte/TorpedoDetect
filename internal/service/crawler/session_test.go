// Copyright (c) 2026 lingbyte. All rights reserved.

package crawler

import (
	"testing"
	"time"
)

func TestMemorySessionPoolAcquireReleaseCool(t *testing.T) {
	p := NewMemorySessionPool(
		Session{ID: "s1", Enabled: true},
		Session{ID: "", Enabled: true}, // skipped
		Session{ID: "s2", Enabled: false},
	)
	if p.CountEnabled() != 1 {
		t.Fatalf("enabled=%d", p.CountEnabled())
	}
	s, err := p.Acquire()
	if err != nil || s.ID != "s1" {
		t.Fatalf("%v %v", s, err)
	}
	if p.CountAvailable() != 0 {
		t.Fatal("busy")
	}
	if _, err := p.Acquire(); err != ErrNoSession {
		t.Fatalf("%v", err)
	}
	p.Release(s)
	p.Release(nil)
	if p.CountAvailable() != 1 {
		t.Fatal("released")
	}
	p.Cool("s1", time.Now().Add(time.Hour))
	if p.CountAvailable() != 0 {
		t.Fatal("cooled")
	}
	snap := p.Snapshot()
	if len(snap) != 2 {
		t.Fatalf("%d", len(snap))
	}
	p.Upsert(Session{ID: "s3", Enabled: true})
	p.Upsert(Session{ID: "s1", Enabled: true}) // replace, clear cool? keeps busy false
	s2, err := p.Acquire()
	if err != nil {
		// s1 still cooled
		s2, err = p.Acquire()
	}
	_ = s2
}
