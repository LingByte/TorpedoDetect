// Copyright (c) 2026 lingbyte. All rights reserved.

package crawl

import (
	"context"
	"errors"

	"github.com/LingByte/TorpedoDetect/internal/service/crawler/workpool"
)

// ErrNotImplemented marks stubs that still need a site adapter.
var ErrNotImplemented = errors.New("crawler: not implemented")

// NoopFetcher rejects every fetch until a real adapter is plugged in.
type NoopFetcher struct{}

func (NoopFetcher) Fetch(context.Context, FetchRequest) (*FetchResult, error) {
	return nil, ErrNotImplemented
}

// NoopParser returns no items.
type NoopParser struct{}

func (NoopParser) Parse(context.Context, *workpool.Job, *FetchResult) ([]Item, error) {
	return nil, nil
}

// NoopStore discards persistence.
type NoopStore struct{}

func (NoopStore) SaveItems(context.Context, *workpool.Job, []Item) error { return nil }
func (NoopStore) SaveJob(context.Context, *workpool.Job) error           { return nil }

// NoopNotifier discards notifications.
type NoopNotifier struct{}

func (NoopNotifier) Notify(context.Context, *workpool.Job, []Item) error { return nil }

// NoopDeduper passes all items through.
type NoopDeduper struct{}

func (NoopDeduper) FilterNew(_ context.Context, items []Item) ([]Item, error) {
	return items, nil
}
