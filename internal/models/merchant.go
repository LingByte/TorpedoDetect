// Copyright (c) 2026 lingbyte. All rights reserved.

package models

import (
	"strings"
	"time"

	"github.com/LingByte/TorpedoDetect/internal/constants"
	"github.com/LingByte/TorpedoDetect/pkg/common"
	"gorm.io/gorm"
)

// Merchant tracks a Goofish seller seen via listings.
type Merchant struct {
	common.BaseModel
	SellerID      string     `json:"sellerId" gorm:"size:128;uniqueIndex;not null"`
	Nick          string     `json:"nick" gorm:"size:100;index"`
	Location      string     `json:"location" gorm:"size:100"`
	ListingCount  int        `json:"listingCount" gorm:"default:0;not null"`
	FirstSeenAt   time.Time  `json:"firstSeenAt"`
	LastSeenAt    time.Time  `json:"lastSeenAt" gorm:"index"`
	LastNewItemAt *time.Time `json:"lastNewItemAt,omitempty" gorm:"index"`
	LastNewItemID string     `json:"lastNewItemId,omitempty" gorm:"size:64"`
}

func (Merchant) TableName() string { return constants.TableMerchants }

// MerchantEvent records seller activity (e.g. new listing).
type MerchantEvent struct {
	common.BaseModel
	SellerID  string    `json:"sellerId" gorm:"size:64;index;not null"`
	ItemID    string    `json:"itemId" gorm:"size:64;index;not null"`
	Event     string    `json:"event" gorm:"size:32;not null;index"` // new_listing
	OccurredAt time.Time `json:"occurredAt" gorm:"index;not null"`
}

func (MerchantEvent) TableName() string { return constants.TableMerchantEvents }

const MerchantEventNewListing = "new_listing"

// MerchantKey picks a stable merchant identity: prefer platform seller id, else nick.
func MerchantKey(sellerID, nick string) string {
	if s := strings.TrimSpace(sellerID); s != "" && s != "<nil>" && s != "0" {
		return s
	}
	if n := strings.TrimSpace(nick); n != "" {
		return "nick:" + n
	}
	return ""
}

// UpsertOnListingSight updates merchant stats; when isNewListing, records上新.
func (Merchant) UpsertOnListingSight(db *gorm.DB, sellerID, nick, location, itemID string, isNewListing bool) error {
	sellerID = MerchantKey(sellerID, nick)
	if db == nil || sellerID == "" {
		return nil
	}
	now := time.Now()
	var row Merchant
	tx := db.Where("seller_id = ?", sellerID).Limit(1).Find(&row)
	if tx.Error != nil {
		return tx.Error
	}
	if tx.RowsAffected == 0 {
		row = Merchant{
			SellerID:     sellerID,
			Nick:         nick,
			Location:     location,
			ListingCount: 1,
			FirstSeenAt:  now,
			LastSeenAt:   now,
		}
		if isNewListing {
			row.LastNewItemAt = &now
			row.LastNewItemID = itemID
		}
		if err := db.Create(&row).Error; err != nil {
			return err
		}
	} else {
		row.LastSeenAt = now
		if nick != "" {
			row.Nick = nick
		}
		if location != "" {
			row.Location = location
		}
		if isNewListing {
			row.ListingCount++
			row.LastNewItemAt = &now
			row.LastNewItemID = itemID
		}
		if err := db.Save(&row).Error; err != nil {
			return err
		}
	}
	if isNewListing && itemID != "" {
		ev := &MerchantEvent{
			SellerID:   sellerID,
			ItemID:     itemID,
			Event:      MerchantEventNewListing,
			OccurredAt: now,
		}
		_ = db.Create(ev).Error
	}
	return nil
}

// List returns merchants ordered by recent activity.
func (Merchant) List(db *gorm.DB, page, size int, keyword string) ([]Merchant, int64, error) {
	q := db.Model(&Merchant{})
	if keyword != "" {
		like := "%" + keyword + "%"
		q = q.Where("nick LIKE ? OR seller_id LIKE ?", like, like)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []Merchant
	err := q.Order("last_seen_at DESC").Offset((page - 1) * size).Limit(size).Find(&rows).Error
	return rows, total, err
}

// FindBySellerID loads a merchant.
func (Merchant) FindBySellerID(db *gorm.DB, sellerID string) (*Merchant, error) {
	var row Merchant
	if err := db.Where("seller_id = ?", sellerID).First(&row).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

// RecentEvents returns recent events for a seller.
func (MerchantEvent) RecentForSeller(db *gorm.DB, sellerID string, limit int) ([]MerchantEvent, error) {
	if limit <= 0 {
		limit = 20
	}
	var rows []MerchantEvent
	err := db.Where("seller_id = ?", sellerID).Order("occurred_at DESC").Limit(limit).Find(&rows).Error
	return rows, err
}

// BackfillMerchantsFromListings builds merchant rows from existing listings (nick/id).
// isNewListing=false so we don't spam new_listing events for historical data.
func BackfillMerchantsFromListings(db *gorm.DB) (int, error) {
	if db == nil {
		return 0, nil
	}
	var rows []Listing
	if err := db.Where("(seller_id <> '' AND seller_id IS NOT NULL) OR (seller_nick <> '' AND seller_nick IS NOT NULL)").
		Find(&rows).Error; err != nil {
		return 0, err
	}
	n := 0
	for i := range rows {
		key := MerchantKey(rows[i].SellerID, rows[i].SellerNick)
		if key == "" {
			continue
		}
		if err := (Merchant{}).UpsertOnListingSight(db, key, rows[i].SellerNick, rows[i].Location, rows[i].ItemID, false); err != nil {
			continue
		}
		n++
	}
	return n, nil
}
