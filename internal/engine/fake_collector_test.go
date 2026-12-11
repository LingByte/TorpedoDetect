// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package engine

import (
	"context"
	"sync"
	"time"

	"github.com/LingByte/TorpedoDetect/pkg/goofish"
)

// fakeCollector is a goofish.Collector seam for pool integration tests.
type fakeCollector struct {
	mu sync.Mutex

	SearchItems map[string][]goofish.Item
	SellerItems map[string][]goofish.Item
	Sellers     map[string]goofish.Seller
	Details     map[string]goofish.Item // itemID → enriched fields

	SearchCalls  int
	SellerCalls  int
	EnrichCalls  int
	FetchCalls   int
}

func (f *fakeCollector) Name() string { return "fake" }

func (f *fakeCollector) Search(ctx context.Context, q goofish.Query) ([]goofish.Item, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.SearchCalls++
	out := append([]goofish.Item(nil), f.SearchItems[q.Keyword]...)
	return out, nil
}

func (f *fakeCollector) ListSellerItems(ctx context.Context, q goofish.SellerItemsQuery) ([]goofish.Item, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.SellerCalls++
	return append([]goofish.Item(nil), f.SellerItems[q.SellerID]...), nil
}

func (f *fakeCollector) EnrichDetails(ctx context.Context, items []goofish.Item, onProgress goofish.EnrichProgress) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.EnrichCalls++
	now := time.Now()
	for i := range items {
		if d, ok := f.Details[items[i].ItemID]; ok {
			items[i].WantCount = d.WantCount
			items[i].BrowseCount = d.BrowseCount
			items[i].Description = d.Description
			items[i].DetailFetchedAt = &now
		} else {
			items[i].WantCount = 3
			items[i].BrowseCount = 12
			items[i].DetailFetchedAt = &now
		}
		if onProgress != nil {
			onProgress(items[i], i, len(items), true)
		}
	}
	return nil
}

func (f *fakeCollector) FetchSeller(ctx context.Context, sellerID string) (goofish.Seller, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.FetchCalls++
	if s, ok := f.Sellers[sellerID]; ok {
		return s, nil
	}
	return goofish.Seller{SellerID: sellerID, Nick: "n-" + sellerID, ItemCount: 1}, nil
}
