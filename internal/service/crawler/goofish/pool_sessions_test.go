// Copyright (c) 2026 lingbyte. All rights reserved.

package goofish

import (
	"context"
	"testing"
	"time"

	radarGoofish "github.com/LingByte/TorpedoDetect/internal/radar/goofish"
	"github.com/LingByte/TorpedoDetect/internal/service/crawler/crawl"
)

func TestPoolSessionsAcquireReleaseCool(t *testing.T) {
	radar := newStubRadarPool()
	p := NewPoolSessions(radar)

	sess, err := p.Acquire()
	if err != nil || sess.ID != "1" {
		t.Fatal(err, sess)
	}
	if radar.leases != 1 || p.CountEnabled() != 2 || p.CountAvailable() != 1 {
		t.Fatalf("leases=%d en=%d av=%d", radar.leases, p.CountEnabled(), p.CountAvailable())
	}
	if len(p.Snapshot()) != 1 {
		t.Fatal(p.Snapshot())
	}

	col, release, err := p.Factory()(context.Background(), sess)
	if err != nil || col == nil {
		t.Fatal(err)
	}
	release()
	if radar.leases != 1 {
		t.Fatal("factory must not acquire again")
	}

	p.Cool(sess.ID, time.Now().Add(time.Hour))
	radar.mu.Lock()
	_, ok := radar.risk[1]
	radar.mu.Unlock()
	if !ok {
		t.Fatal("MarkSlotRisk")
	}

	p.Release(sess)
	if radar.leases != 0 {
		t.Fatal(radar.leases)
	}
	p.Release(nil)
	p.Cool("bad", time.Now())
}

func TestPoolSessionsNilAndMissingLease(t *testing.T) {
	p := NewPoolSessions(nil)
	if _, err := p.Acquire(); err != ErrNoCollector {
		t.Fatal(err)
	}
	p2 := NewPoolSessions(newStubRadarPool())
	_, _, err := p2.Factory()(context.Background(), &crawl.Session{ID: "99"})
	if err == nil {
		t.Fatal("want missing lease")
	}
	_ = radarGoofish.ErrNotLoggedIn
}
