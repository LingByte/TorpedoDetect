// Copyright (c) 2026 lingbyte. All rights reserved.

package crawl

import (
	"context"
	"errors"
	"testing"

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
	_ = (NoopStore{}).SaveItems(ctx, nil, nil)
	_ = (NoopStore{}).SaveJob(ctx, nil)
	_ = (NoopNotifier{}).Notify(ctx, nil, nil)
	out, err := (NoopDeduper{}).FilterNew(ctx, []Item{{ID: "a"}})
	if err != nil || len(out) != 1 {
		t.Fatal(out, err)
	}
}
