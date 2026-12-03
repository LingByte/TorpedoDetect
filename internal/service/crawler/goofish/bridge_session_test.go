// Copyright (c) 2026 lingbyte. All rights reserved.

package goofish

import (
	"context"
	"errors"
	"testing"

	"github.com/LingByte/TorpedoDetect/internal/radar/collect"
	"github.com/LingByte/TorpedoDetect/internal/service/crawler/crawl"
)

func TestBridgeOpen(t *testing.T) {
	b := Bridge{}
	if _, _, err := b.open(context.Background(), nil); !errors.Is(err, ErrNoCollector) {
		t.Fatal(err)
	}
	called := false
	b.Factory = func(_ context.Context, sess *crawl.Session) (collect.Collector, func(), error) {
		called = true
		if sess.ID != "s" {
			t.Fatal(sess)
		}
		return fakeCollector{}, func() {}, nil
	}
	col, rel, err := b.open(context.Background(), &crawl.Session{ID: "s"})
	if err != nil || col == nil || !called {
		t.Fatal(err, col, called)
	}
	rel()
}
