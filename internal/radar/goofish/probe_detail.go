// Copyright (c) 2026 lingbyte. All rights reserved.

package goofish

import (
	"context"
	"time"

	"github.com/LingByte/TorpedoDetect/internal/radar/collect"
)

// ProbeDetailResult is a debug dump of one detail call.
type ProbeDetailResult struct {
	ItemID      string `json:"itemId"`
	OK          bool   `json:"ok"`
	Error       string `json:"error,omitempty"`
	Title       string `json:"title,omitempty"`
	Description string `json:"description,omitempty"`
	WantCount   int    `json:"wantCount"`
	BrowseCount int    `json:"browseCount"`
	ImageCount  int    `json:"imageCount"`
	TookMS      int64  `json:"tookMs"`
}

// ProbeDetail runs one detail enrich against itemID using the live session (for debugging).
func (c *Collector) ProbeDetail(ctx context.Context, itemID string) ProbeDetailResult {
	start := time.Now()
	out := ProbeDetailResult{ItemID: itemID}
	if c == nil || c.session == nil {
		out.Error = ErrBrowser.Error()
		return out
	}
	c.session.mu.Lock()
	defer c.session.mu.Unlock()
	if err := c.session.ensureBrowser(c.session.cfg.Headless); err != nil {
		out.Error = err.Error()
		out.TookMS = time.Since(start).Milliseconds()
		return out
	}
	d, err := c.fetchItemDetailWithRetry(itemID, 1)
	out.TookMS = time.Since(start).Milliseconds()
	if err != nil {
		out.Error = err.Error()
		return out
	}
	it := collect.Item{ItemID: itemID}
	applyItemDetail(&it, d)
	out.OK = it.DetailFetchedAt != nil || it.Description != "" || it.WantCount > 0 || it.Title != ""
	out.Title = it.Title
	out.Description = it.Description
	if len([]rune(out.Description)) > 200 {
		out.Description = string([]rune(out.Description)[:200]) + "…"
	}
	out.WantCount = it.WantCount
	out.BrowseCount = it.BrowseCount
	out.ImageCount = len(it.ImageURLs)
	return out
}
