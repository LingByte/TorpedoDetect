// Copyright (c) 2026 lingbyte. All rights reserved.

package models

import (
	"encoding/json"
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

// MerchantEvent records seller activity.
type MerchantEvent struct {
	common.BaseModel
	SellerID   string    `json:"sellerId" gorm:"size:128;index;not null"`
	ItemID     string    `json:"itemId" gorm:"size:64;index;not null"`
	Event      string    `json:"event" gorm:"size:32;not null;index"`
	Payload    string    `json:"payload,omitempty" gorm:"type:text"` // JSON extras (priceFrom/priceTo/title)
	OccurredAt time.Time `json:"occurredAt" gorm:"index;not null"`
}

func (MerchantEvent) TableName() string { return constants.TableMerchantEvents }

const (
	MerchantEventNewListing = "new_listing"
	MerchantEventPriceDrop  = "price_drop"
	MerchantEventDelisted   = "delisted"
)

const nickKeyPrefix = "nick:"

// MerchantKey picks a stable merchant identity: prefer platform seller id, else nick.
func MerchantKey(sellerID, nick string) string {
	if s := strings.TrimSpace(sellerID); s != "" && s != "<nil>" && s != "0" && !strings.HasPrefix(s, nickKeyPrefix) {
		return s
	}
	// Allow already-prefixed keys through when sellerID was a nick key.
	if s := strings.TrimSpace(sellerID); strings.HasPrefix(s, nickKeyPrefix) && len(s) > len(nickKeyPrefix) {
		return s
	}
	if n := strings.TrimSpace(nick); n != "" {
		return nickKeyPrefix + n
	}
	return ""
}

// NickKey returns the alias key for a seller nick.
func NickKey(nick string) string {
	n := strings.TrimSpace(nick)
	if n == "" {
		return ""
	}
	return nickKeyPrefix + n
}

// IsNickKey reports whether id is a nick-fallback identity.
func IsNickKey(id string) bool {
	return strings.HasPrefix(strings.TrimSpace(id), nickKeyPrefix)
}

// MergeNickAlias folds a nick:-prefixed merchant into the real seller id when both exist.
// Also rewrites listing.seller_id that still point at the nick key.
func MergeNickAlias(db *gorm.DB, realSellerID, nick string) error {
	if db == nil {
		return nil
	}
	realSellerID = strings.TrimSpace(realSellerID)
	nick = strings.TrimSpace(nick)
	if realSellerID == "" || nick == "" || IsNickKey(realSellerID) {
		return nil
	}
	alias := NickKey(nick)

	return db.Transaction(func(tx *gorm.DB) error {
		var aliasRow Merchant
		atx := tx.Where("seller_id = ?", alias).Limit(1).Find(&aliasRow)
		if atx.Error != nil {
			return atx.Error
		}
		var realRow Merchant
		rtx := tx.Where("seller_id = ?", realSellerID).Limit(1).Find(&realRow)
		if rtx.Error != nil {
			return rtx.Error
		}

		switch {
		case atx.RowsAffected == 0 && rtx.RowsAffected == 0:
			// nothing to merge
		case atx.RowsAffected > 0 && rtx.RowsAffected == 0:
			aliasRow.SellerID = realSellerID
			if aliasRow.Nick == "" {
				aliasRow.Nick = nick
			}
			if err := tx.Save(&aliasRow).Error; err != nil {
				return err
			}
			if err := tx.Model(&MerchantEvent{}).Where("seller_id = ?", alias).
				Update("seller_id", realSellerID).Error; err != nil {
				return err
			}
		case atx.RowsAffected > 0 && rtx.RowsAffected > 0:
			if aliasRow.ID == realRow.ID {
				break
			}
			realRow.ListingCount += aliasRow.ListingCount
			if aliasRow.FirstSeenAt.Before(realRow.FirstSeenAt) {
				realRow.FirstSeenAt = aliasRow.FirstSeenAt
			}
			if aliasRow.LastSeenAt.After(realRow.LastSeenAt) {
				realRow.LastSeenAt = aliasRow.LastSeenAt
			}
			if realRow.Nick == "" {
				realRow.Nick = nick
			}
			if realRow.Location == "" && aliasRow.Location != "" {
				realRow.Location = aliasRow.Location
			}
			if aliasRow.LastNewItemAt != nil &&
				(realRow.LastNewItemAt == nil || aliasRow.LastNewItemAt.After(*realRow.LastNewItemAt)) {
				realRow.LastNewItemAt = aliasRow.LastNewItemAt
				realRow.LastNewItemID = aliasRow.LastNewItemID
			}
			if err := tx.Save(&realRow).Error; err != nil {
				return err
			}
			if err := tx.Model(&MerchantEvent{}).Where("seller_id = ?", alias).
				Update("seller_id", realSellerID).Error; err != nil {
				return err
			}
			if err := tx.Delete(&aliasRow).Error; err != nil {
				return err
			}
		default:
			if rtx.RowsAffected > 0 && realRow.Nick == "" {
				realRow.Nick = nick
				_ = tx.Save(&realRow).Error
			}
		}

		_ = tx.Model(&Listing{}).
			Where("seller_nick = ? AND (seller_id = ? OR seller_id = '' OR seller_id IS NULL)", nick, alias).
			Update("seller_id", realSellerID).Error
		return nil
	})
}

// ReconcileNickMerchants merges any nick: rows whose nick already has a real seller_id on listings.
func ReconcileNickMerchants(db *gorm.DB) (int, error) {
	if db == nil {
		return 0, nil
	}
	var aliases []Merchant
	if err := db.Where("seller_id LIKE ?", nickKeyPrefix+"%").Find(&aliases).Error; err != nil {
		return 0, err
	}
	n := 0
	for i := range aliases {
		nick := aliases[i].Nick
		if nick == "" && strings.HasPrefix(aliases[i].SellerID, nickKeyPrefix) {
			nick = strings.TrimPrefix(aliases[i].SellerID, nickKeyPrefix)
		}
		if nick == "" {
			continue
		}
		var listing Listing
		tx := db.Where("seller_nick = ? AND seller_id <> '' AND seller_id NOT LIKE ? AND seller_id <> '0'",
			nick, nickKeyPrefix+"%").Limit(1).Find(&listing)
		if tx.Error != nil || tx.RowsAffected == 0 {
			continue
		}
		if err := MergeNickAlias(db, listing.SellerID, nick); err != nil {
			continue
		}
		n++
	}
	return n, nil
}

// RecordEvent inserts a merchant activity row.
func RecordEvent(db *gorm.DB, sellerID, itemID, event string, payload map[string]any) (*MerchantEvent, error) {
	if db == nil || sellerID == "" || event == "" {
		return nil, nil
	}
	ev := &MerchantEvent{
		SellerID:   sellerID,
		ItemID:     itemID,
		Event:      event,
		OccurredAt: time.Now(),
	}
	if len(payload) > 0 {
		if b, err := json.Marshal(payload); err == nil {
			ev.Payload = string(b)
		}
	}
	if err := db.Create(ev).Error; err != nil {
		return nil, err
	}
	return ev, nil
}

// UpsertOnListingSight updates merchant stats; when isNewListing, records上新.
// Returns the created new_listing event (if any).
func (Merchant) UpsertOnListingSight(db *gorm.DB, sellerID, nick, location, itemID string, isNewListing bool) (*MerchantEvent, error) {
	if db == nil {
		return nil, nil
	}
	rawSeller := strings.TrimSpace(sellerID)
	if !IsNickKey(rawSeller) && rawSeller != "" && rawSeller != "0" && rawSeller != "<nil>" && nick != "" {
		_ = MergeNickAlias(db, rawSeller, nick)
	}
	sellerID = MerchantKey(sellerID, nick)
	if sellerID == "" {
		return nil, nil
	}
	now := time.Now()
	var row Merchant
	tx := db.Where("seller_id = ?", sellerID).Limit(1).Find(&row)
	if tx.Error != nil {
		return nil, tx.Error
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
			return nil, err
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
			return nil, err
		}
	}
	if isNewListing && itemID != "" {
		return RecordEvent(db, sellerID, itemID, MerchantEventNewListing, nil)
	}
	return nil, nil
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

// FindBySellerID loads a merchant by seller id or nick alias.
func (Merchant) FindBySellerID(db *gorm.DB, sellerID string) (*Merchant, error) {
	var row Merchant
	if err := db.Where("seller_id = ?", sellerID).First(&row).Error; err == nil {
		return &row, nil
	}
	if !IsNickKey(sellerID) {
		if err := db.Where("seller_id = ?", NickKey(sellerID)).First(&row).Error; err == nil {
			return &row, nil
		}
		if err := db.Where("nick = ?", sellerID).First(&row).Error; err == nil {
			return &row, nil
		}
	}
	return nil, gorm.ErrRecordNotFound
}

// RecentEvents returns recent events for a seller (includes historical nick: alias id).
func (MerchantEvent) RecentForSeller(db *gorm.DB, sellerID string, limit int) ([]MerchantEvent, error) {
	if limit <= 0 {
		limit = 20
	}
	ids := []string{sellerID}
	if m, err := (Merchant{}).FindBySellerID(db, sellerID); err == nil && m != nil {
		ids = []string{m.SellerID}
		if m.Nick != "" {
			ids = append(ids, NickKey(m.Nick))
		}
	}
	var rows []MerchantEvent
	err := db.Where("seller_id IN ?", ids).Order("occurred_at DESC").Limit(limit).Find(&rows).Error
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
		if _, err := (Merchant{}).UpsertOnListingSight(db, rows[i].SellerID, rows[i].SellerNick, rows[i].Location, rows[i].ItemID, false); err != nil {
			continue
		}
		n++
	}
	if _, err := ReconcileNickMerchants(db); err != nil {
		return n, err
	}
	return n, nil
}
