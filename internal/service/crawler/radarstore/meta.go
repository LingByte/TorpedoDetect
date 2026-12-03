// Copyright (c) 2026 lingbyte. All rights reserved.

package radarstore

import (
	"strconv"

	"github.com/LingByte/TorpedoDetect/internal/radar/collect"
	"github.com/LingByte/TorpedoDetect/internal/service/crawler/crawl"
	"github.com/LingByte/TorpedoDetect/internal/service/crawler/workpool"
)

const (
	MetaKeyWatchID       = "watch_id"
	MetaKeyRunID         = "run_id"
	MetaKeyScanRunID     = "scan_run_id"
	MetaKeyEmitPriceDrop = "emit_price_drop"
	MetaKeyMinPrice      = "min_price"
	MetaKeyMaxPrice      = "max_price"
)

// MetaRunID reads scan run id from job meta.
func MetaRunID(job *workpool.Job) uint {
	if job == nil || job.Meta == nil {
		return 0
	}
	for _, k := range []string{MetaKeyRunID, MetaKeyScanRunID} {
		if v := job.Meta[k]; v != "" {
			n, err := strconv.ParseUint(v, 10, 64)
			if err == nil {
				return uint(n)
			}
		}
	}
	return 0
}

// MetaWatchIDUint reads watch id from job meta.
func MetaWatchIDUint(job *workpool.Job) uint {
	if job == nil || job.Meta == nil {
		return 0
	}
	n, err := strconv.ParseUint(job.Meta[MetaKeyWatchID], 10, 64)
	if err != nil {
		return 0
	}
	return uint(n)
}

// MetaEmitPriceDrop is true when meta asks for price_drop events.
func MetaEmitPriceDrop(job *workpool.Job) bool {
	if job == nil || job.Meta == nil {
		return false
	}
	v := job.Meta[MetaKeyEmitPriceDrop]
	return v == "1" || v == "true" || v == "yes"
}

// FromCrawlItems maps crawl.Item payloads back to collect.Item.
func FromCrawlItems(items []crawl.Item) []collect.Item {
	out := make([]collect.Item, 0, len(items))
	for _, it := range items {
		out = append(out, FromCrawlItem(it))
	}
	return out
}

// FromCrawlItem maps one crawl.Item to collect.Item.
func FromCrawlItem(it crawl.Item) collect.Item {
	c := collect.Item{
		ItemID:  it.ID,
		Title:   it.Title,
		ItemURL: it.URL,
	}
	if it.Payload == nil {
		return c
	}
	c.Price = floatOf(it.Payload["price"])
	c.OriginalPrice = floatOf(it.Payload["originalPrice"])
	c.WantCount = intOf(it.Payload["wantCount"])
	c.BrowseCount = intOf(it.Payload["browseCount"])
	c.CollectCount = intOf(it.Payload["collectCount"])
	c.Location = strOf(it.Payload["location"])
	c.SellerNick = strOf(it.Payload["sellerNick"])
	c.SellerID = strOf(it.Payload["sellerId"])
	c.ImageURL = strOf(it.Payload["imageUrl"])
	c.Category = strOf(it.Payload["category"])
	c.Condition = strOf(it.Payload["condition"])
	c.Description = strOf(it.Payload["description"])
	if urls, ok := it.Payload["imageUrls"].([]string); ok {
		c.ImageURLs = urls
	} else if raw, ok := it.Payload["imageUrls"].([]any); ok {
		for _, v := range raw {
			if s, ok := v.(string); ok && s != "" {
				c.ImageURLs = append(c.ImageURLs, s)
			}
		}
	}
	return c
}

func floatOf(v any) float64 {
	switch t := v.(type) {
	case float64:
		return t
	case float32:
		return float64(t)
	case int:
		return float64(t)
	case int64:
		return float64(t)
	default:
		return 0
	}
}

func intOf(v any) int {
	switch t := v.(type) {
	case int:
		return t
	case int64:
		return int(t)
	case float64:
		return int(t)
	default:
		return 0
	}
}

func strOf(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}
