// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package engine

import (
	"testing"
	"time"

	"github.com/LingByte/TorpedoDetect/internal/configs"
	"github.com/LingByte/TorpedoDetect/internal/models"
)

func TestDecideAutoFollow_thresholds(t *testing.T) {
	cfg := &configs.Config{Radar: configs.RadarConfig{
		AutoFollowMinItems: 5,
		AutoFollowMinSold:  2,
	}}

	cases := []struct {
		name   string
		m      *models.Merchant
		recent bool
		want   bool
		reason string
	}{
		{
			name:   "nil merchant",
			m:      nil,
			want:   false,
			reason: "empty merchant",
		},
		{
			name:   "too few items",
			m:      &models.Merchant{SellerID: "s1", ItemCount: 3, SoldCount: 10},
			recent: true,
			want:   false,
			reason: "在售数不足",
		},
		{
			name:   "too few sold",
			m:      &models.Merchant{SellerID: "s1", ItemCount: 10, SoldCount: 0},
			recent: true,
			want:   false,
			reason: "已售数不足",
		},
		{
			name: "stale without recent listings",
			m: func() *models.Merchant {
				old := time.Now().Add(-60 * 24 * time.Hour)
				return &models.Merchant{SellerID: "s1", ItemCount: 10, SoldCount: 5, LastSyncAt: &old}
			}(),
			recent: false,
			want:   false,
			reason: "长期未活跃",
		},
		{
			name:   "meets thresholds with recent activity",
			m:      &models.Merchant{SellerID: "s1", ItemCount: 8, SoldCount: 3},
			recent: true,
			want:   true,
			reason: "在售/已售达标，纳入订阅",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := DecideAutoFollow(cfg, tc.m, tc.recent)
			if d.Follow != tc.want {
				t.Fatalf("Follow=%v want %v (%s)", d.Follow, tc.want, d.Reason)
			}
			if d.Reason != tc.reason {
				t.Fatalf("Reason=%q want %q", d.Reason, tc.reason)
			}
		})
	}
}

func TestDecideAutoFollow_defaultsWhenConfigNil(t *testing.T) {
	d := DecideAutoFollow(nil, &models.Merchant{SellerID: "x", ItemCount: 5, SoldCount: 0}, true)
	if !d.Follow {
		t.Fatalf("expected follow with defaults, got %s", d.Reason)
	}
}
