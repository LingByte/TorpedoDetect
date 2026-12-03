// Copyright (c) 2026 lingbyte. All rights reserved.

package crawler

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/LingByte/TorpedoDetect/internal/service/crawler/crawl"
	"github.com/LingByte/TorpedoDetect/internal/service/crawler/risk"
	"github.com/LingByte/TorpedoDetect/internal/service/crawler/workpool"
)

func TestNoopAdapters(t *testing.T) {
	ctx := context.Background()
	if _, err := (NoopFetcher{}).Fetch(ctx, FetchRequest{}); !errors.Is(err, ErrNotImplemented) {
		t.Fatal(err)
	}
	items, err := (NoopParser{}).Parse(ctx, &workpool.Job{}, nil)
	if err != nil || items != nil {
		t.Fatal(err, items)
	}
	_ = (NoopStore{}).SaveItems(ctx, &workpool.Job{}, nil)
	_ = (NoopStore{}).SaveJob(ctx, &workpool.Job{})
	_ = (NoopNotifier{}).Notify(ctx, &workpool.Job{}, nil)
	out, err := (NoopDeduper{}).FilterNew(ctx, []Item{{ID: "1"}})
	if err != nil || len(out) != 1 {
		t.Fatal(err, out)
	}
}

func TestNewDefaultRisk(t *testing.T) {
	p := NewMemorySessionPool(Session{ID: "s1", Enabled: true})
	store := &risk.MemoryStore{}
	h := crawl.NewDefaultRiskWithStore(p, store)
	if bridge, ok := h.(crawl.RiskBridge); ok {
		bridge.Inner.Now = func() time.Time { return time.Now() }
		h = bridge
	}
	_ = h.Handle(context.Background(), FetchRequest{}, nil, nil)
	sess, _ := p.Acquire()
	_ = h.Handle(context.Background(), FetchRequest{Session: sess, Job: &workpool.Job{ID: "j"}},
		&FetchResult{RiskHint: risk.HintRisk}, nil)
	p.Release(sess)
	if p.CountAvailable() != 0 {
		t.Fatal("should be cooling")
	}
	if len(store.Events) != 1 || store.Events[0].JobID != "j" {
		t.Fatalf("%+v", store.Events)
	}
}
