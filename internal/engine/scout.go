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

// EnqueueScoutFollow submits listing.seller for one MerchantFollow (non-blocking).
func (ap *AgentPools) EnqueueScoutFollow(ctx context.Context, follow models.MerchantFollow) (string, error) {
	if follow.SellerID == "" {
		return "", fmt.Errorf("sellerId required")
	}
	var trackID uint
	if follow.TrackID != nil {
		trackID = *follow.TrackID
	}
	return ap.SubmitListingSeller(ctx, ListingSellerPayload{
		FollowID:  follow.ID,
		SellerID:  follow.SellerID,
		TrackID:   trackID,
		Pages:     2,
		AutoChain: true,
	})
}

// EnqueueDueScouts claims due MerchantFollows and submits listing.seller. Returns job count.
func (ap *AgentPools) EnqueueDueScouts(ctx context.Context, limit int) (int, error) {
	if limit <= 0 {
		limit = 5
	}
	rows, err := (models.MerchantFollow{}).DueFollows(ap.db, time.Now(), limit)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, f := range rows {
		interval := f.IntervalSec
		if interval <= 0 {
			interval = 3600
		}
		// 先占位下次时间，避免调度器重复入队
		next := time.Now().Add(time.Duration(interval) * time.Second)
		_ = ap.db.Model(&models.MerchantFollow{}).Where("id = ?", f.ID).Updates(map[string]any{
			"last_scan_at": time.Now(),
			"next_scan_at": next,
		}).Error
		if _, err := ap.EnqueueScoutFollow(ctx, f); err != nil {
			continue
		}
		n++
	}
	return n, nil
}

// EnsureFollow creates or returns a follow for sellerID.
// pending=true → Expand 待确认；pending=false → 冷启动阈值达标后直接订阅。
func EnsureFollow(db *gorm.DB, sellerID, note string, pending bool) (*models.MerchantFollow, error) {
	return EnsureFollowTrack(db, sellerID, note, pending, 0)
}

// EnsureFollowTrack same as EnsureFollow with optional track scope.
func EnsureFollowTrack(db *gorm.DB, sellerID, note string, pending bool, trackID uint) (*models.MerchantFollow, error) {
	if sellerID == "" {
		return nil, fmt.Errorf("sellerId required")
	}
	var existing models.MerchantFollow
	tx := db.Where("seller_id = ?", sellerID).Limit(1).Find(&existing)
	if tx.Error != nil {
		return nil, tx.Error
	}
	if tx.RowsAffected > 0 {
		if pending && existing.Pending {
			return &existing, nil
		}
		if !pending && existing.Pending {
			existing.Pending = false
			existing.Enabled = true
			_ = db.Save(&existing).Error
		}
		if trackID > 0 && (existing.TrackID == nil || *existing.TrackID == 0) {
			tid := trackID
			_ = db.Model(&existing).Update("track_id", tid).Error
			existing.TrackID = &tid
		}
		return &existing, nil
	}
	m := &models.Merchant{SellerID: sellerID}
	m, err := (models.Merchant{}).UpsertBySellerID(db, m)
	if err != nil {
		return nil, err
	}
	f := &models.MerchantFollow{
		MerchantID:  m.ID,
		SellerID:    sellerID,
		IntervalSec: 3600,
		Note:        note,
		TrackID:     trackIDPtr(trackID),
	}
	if err := db.Create(f).Error; err != nil {
		return nil, err
	}
	// GORM Create 会跳过 bool 零值并套 default:true，创建后再强制写 enabled/pending。
	if err := db.Model(f).Updates(map[string]any{
		"enabled": !pending,
		"pending": pending,
	}).Error; err != nil {
		return nil, err
	}
	f.Enabled = !pending
	f.Pending = pending
	return f, nil
}
