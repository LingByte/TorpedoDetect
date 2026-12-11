// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package engine

import (
	"fmt"

	"github.com/LingByte/TorpedoDetect/internal/models"
	"gorm.io/gorm"
)

// ExpandCandidate is a merchant suggested for follow (pending confirm).
type ExpandCandidate struct {
	SellerID     string  `json:"sellerId"`
	Nick         string  `json:"nick"`
	ListingCount int     `json:"listingCount"`
	HeatSum      float64 `json:"heatSum"`
	AlreadyFollowed bool `json:"alreadyFollowed"`
	Pending      bool    `json:"pending"`
}

// ProposeExpandMerchants ranks sellers from high-heat listings not yet followed.
func ProposeExpandMerchants(db *gorm.DB, limit int) ([]ExpandCandidate, error) {
	if limit <= 0 {
		limit = 20
	}
	var listings []models.Listing
	if err := db.Where("status = ? AND seller_id <> ''", models.ListingStatusActive).
		Order("heat DESC").Limit(500).Find(&listings).Error; err != nil {
		return nil, err
	}

	type agg struct {
		nick  string
		n     int
		heat  float64
	}
	m := map[string]*agg{}
	for _, l := range listings {
		a := m[l.SellerID]
		if a == nil {
			a = &agg{nick: l.SellerNick}
			m[l.SellerID] = a
		}
		a.n++
		a.heat += l.Heat
		if a.nick == "" {
			a.nick = l.SellerNick
		}
	}

	followed := map[string]models.MerchantFollow{}
	var follows []models.MerchantFollow
	_ = db.Find(&follows).Error
	for _, f := range follows {
		followed[f.SellerID] = f
	}

	out := make([]ExpandCandidate, 0, len(m))
	for id, a := range m {
		f, ok := followed[id]
		c := ExpandCandidate{
			SellerID:        id,
			Nick:            a.nick,
			ListingCount:    a.n,
			HeatSum:         a.heat,
			AlreadyFollowed: ok && !f.Pending,
			Pending:         ok && f.Pending,
		}
		if c.AlreadyFollowed {
			continue
		}
		out = append(out, c)
	}
	// sort by heat sum desc
	for i := 0; i < len(out); i++ {
		for j := i + 1; j < len(out); j++ {
			if out[j].HeatSum > out[i].HeatSum {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// QueueExpandCandidate marks seller as pending MerchantFollow.
func QueueExpandCandidate(db *gorm.DB, sellerID, note string) (*models.MerchantFollow, error) {
	if note == "" {
		note = "expand candidate"
	}
	return EnsureFollow(db, sellerID, note, true)
}

// ConfirmExpand enables a pending follow.
func ConfirmExpand(db *gorm.DB, sellerID string) (*models.MerchantFollow, error) {
	var f models.MerchantFollow
	if err := db.Where("seller_id = ?", sellerID).First(&f).Error; err != nil {
		return nil, err
	}
	if !f.Pending {
		return &f, nil
	}
	f.Pending = false
	f.Enabled = true
	if err := db.Save(&f).Error; err != nil {
		return nil, err
	}
	return &f, nil
}

// RejectExpand deletes a pending follow.
func RejectExpand(db *gorm.DB, sellerID string) error {
	res := db.Where("seller_id = ? AND pending = ?", sellerID, true).Delete(&models.MerchantFollow{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return fmt.Errorf("pending follow not found")
	}
	return nil
}
