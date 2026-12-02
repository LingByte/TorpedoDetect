// Copyright (c) 2026 lingbyte. All rights reserved.

package collect

import (
	"context"
	"time"
)

// Item is a normalized listing from an upstream collector.
type Item struct {
	ItemID          string
	Title           string
	Price           float64
	OriginalPrice   float64
	WantCount       int
	BrowseCount     int
	CollectCount    int
	Location        string
	SellerNick      string
	SellerID        string
	ImageURL        string
	ImageURLs       []string // extra gallery from detail
	ItemURL         string
	Category        string
	Condition       string
	Description     string
	DetailFetchedAt *time.Time
	PublishedAt     *time.Time
}

// Query describes a watch-driven search.
type Query struct {
	Keyword  string
	Pages    int
	MinPrice *float64
	MaxPrice *float64
}

// EnrichProgress is called after each detail attempt (success or skip).
// item is the (possibly updated) listing; ok is true when detail mtop succeeded.
type EnrichProgress func(item Item, index, total int, ok bool)

// Collector fetches public on-sale listings for a keyword.
type Collector interface {
	// Search returns list cards only (no detail mtop).
	Search(ctx context.Context, q Query) ([]Item, error)
	// EnrichDetails fills want/browse/description/images via detail API (slow, separate from Search).
	// onProgress may be nil; when set it is invoked after each item so callers can persist early.
	EnrichDetails(ctx context.Context, items []Item, onProgress EnrichProgress) error
	Name() string
}
