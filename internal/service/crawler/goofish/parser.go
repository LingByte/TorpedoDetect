// Copyright (c) 2026 lingbyte. All rights reserved.

package goofish

import (
	"context"
	"encoding/json"
	"time"

	"github.com/LingByte/TorpedoDetect/internal/radar/collect"
	"github.com/LingByte/TorpedoDetect/internal/service/crawler/crawl"
	"github.com/LingByte/TorpedoDetect/internal/service/crawler/workpool"
)

// Parser maps collect.Item JSON bodies into crawl.Item.
type Parser struct{}

// Parse unmarshals FetchResult.Body as []collect.Item.
func (Parser) Parse(_ context.Context, _ *workpool.Job, raw *crawl.FetchResult) ([]crawl.Item, error) {
	if raw == nil || len(raw.Body) == 0 {
		return nil, nil
	}
	var src []collect.Item
	if err := json.Unmarshal(raw.Body, &src); err != nil {
		return nil, err
	}
	out := make([]crawl.Item, 0, len(src))
	now := time.Now()
	for _, it := range src {
		out = append(out, MapItem(it, now))
	}
	return out, nil
}

// MapItem converts one collect.Item to crawl.Item.
func MapItem(it collect.Item, fetchedAt time.Time) crawl.Item {
	payload := map[string]any{
		"price":         it.Price,
		"originalPrice": it.OriginalPrice,
		"wantCount":     it.WantCount,
		"browseCount":   it.BrowseCount,
		"collectCount":  it.CollectCount,
		"location":      it.Location,
		"sellerNick":    it.SellerNick,
		"sellerId":      it.SellerID,
		"imageUrl":      it.ImageURL,
		"imageUrls":     it.ImageURLs,
		"category":      it.Category,
		"condition":     it.Condition,
		"description":   it.Description,
	}
	return crawl.Item{
		ID:        it.ItemID,
		URL:       it.ItemURL,
		Title:     it.Title,
		Payload:   payload,
		FetchedAt: fetchedAt,
	}
}
