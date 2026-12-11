// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package engine

import (
	"time"

	"github.com/LingByte/TorpedoDetect/internal/configs"
	"github.com/LingByte/TorpedoDetect/internal/models"
)

// FollowDecision explains auto-subscribe outcome.
type FollowDecision struct {
	Follow bool   `json:"follow"`
	Reason string `json:"reason"`
}

// DecideAutoFollow scores a merchant for cold-start auto subscription.
// Uses item count, sold count, and recent listing activity when available.
func DecideAutoFollow(cfg *configs.Config, m *models.Merchant, recentActive bool) FollowDecision {
	minItems := 5
	minSold := 0
	if cfg != nil {
		if cfg.Radar.AutoFollowMinItems > 0 {
			minItems = cfg.Radar.AutoFollowMinItems
		}
		if cfg.Radar.AutoFollowMinSold > 0 {
			minSold = cfg.Radar.AutoFollowMinSold
		}
	}
	if m == nil || m.SellerID == "" {
		return FollowDecision{Follow: false, Reason: "empty merchant"}
	}
	if m.ItemCount < minItems {
		return FollowDecision{Follow: false, Reason: "在售数不足"}
	}
	if m.SoldCount < minSold {
		return FollowDecision{Follow: false, Reason: "已售数不足"}
	}
	// Prefer merchants that look active: either recent listing sighting or synced now.
	if !recentActive && m.LastSyncAt != nil && time.Since(*m.LastSyncAt) > 30*24*time.Hour {
		return FollowDecision{Follow: false, Reason: "长期未活跃"}
	}
	return FollowDecision{Follow: true, Reason: "在售/已售达标，纳入订阅"}
}
