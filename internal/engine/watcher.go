// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package engine

import (
	"context"
	"fmt"
	"time"

	"github.com/LingByte/TorpedoDetect/internal/models"
	"gorm.io/gorm"
)

// EnqueueWatchScan submits listing.search for one Watch (non-blocking).
func (ap *AgentPools) EnqueueWatchScan(ctx context.Context, watch models.Watch) (string, error) {
	if watch.Keyword == "" {
		return "", fmt.Errorf("keyword required")
	}
	pages := watch.Pages
	if pages <= 0 {
		pages = 2
	}
	var trackID uint
	if watch.TrackID != nil {
		trackID = *watch.TrackID
	}
	return ap.SubmitListingSearch(ctx, ListingSearchPayload{
		Keyword:   watch.Keyword,
		Pages:     pages,
		WatchID:   watch.ID,
		TrackID:   trackID,
		KindHint:  models.ScanKindWatch,
		MinPrice:  watch.MinPrice,
		MaxPrice:  watch.MaxPrice,
		AutoChain: true,
	})
}

// EnqueueDueWatches claims due watches and submits listing.search. Returns job count.
func (ap *AgentPools) EnqueueDueWatches(ctx context.Context, limit int) (int, error) {
	if limit <= 0 {
		limit = 2
	}
	rows, err := (models.Watch{}).DueWatches(ap.db, time.Now(), limit)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, w := range rows {
		interval := w.IntervalSec
		if interval <= 0 {
			interval = 1800 // 默认 30 分钟，避免关键词搜索过密触发风控
		}
		next := time.Now().Add(time.Duration(interval) * time.Second)
		_ = ap.db.Model(&models.Watch{}).Where("id = ?", w.ID).Updates(map[string]any{
			"next_scan_at": next,
		}).Error
		if _, err := ap.EnqueueWatchScan(ctx, w); err != nil {
			continue
		}
		n++
	}
	return n, nil
}

// PromoteWatch creates an enabled Watch from a keyword (operator-confirmed).
// Call signature: keyword first, optional display name second.
func PromoteWatch(db *gorm.DB, keyword, name string) (*models.Watch, error) {
	return PromoteWatchTrack(db, keyword, name, 0)
}

// PromoteWatchTrack creates a Watch optionally scoped to a track.
func PromoteWatchTrack(db *gorm.DB, keyword, name string, trackID uint) (*models.Watch, error) {
	if keyword == "" {
		return nil, fmt.Errorf("keyword required")
	}
	if name == "" {
		name = keyword
	}
	w := &models.Watch{
		Name:        name,
		Keyword:     keyword,
		Pages:       2,
		IntervalSec: 1800, // 30 分钟
		Status:      1,
		TrackID:     trackIDPtr(trackID),
	}
	if err := db.Create(w).Error; err != nil {
		return nil, err
	}
	return w, nil
}
