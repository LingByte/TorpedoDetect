// Copyright (c) 2026 lingbyte. All rights reserved.

package models

import (
	"time"

	"github.com/LingByte/TorpedoDetect/internal/constants"
	"github.com/LingByte/TorpedoDetect/pkg/common"
	"gorm.io/gorm"
)

const (
	ListingStatusActive   = "active"
	ListingStatusDelisted = "delisted"
)

// Listing is a Xianyu on-sale item keyed by platform item_id.
type Listing struct {
	common.BaseModel
	ItemID          string     `json:"itemId" gorm:"size:64;uniqueIndex;not null"`
	Title           string     `json:"title" gorm:"size:500;not null"`
	Description     string     `json:"description" gorm:"type:text"`
	Price           float64    `json:"price" gorm:"not null;index"`
	OriginalPrice   float64    `json:"originalPrice" gorm:"default:0"`
	WantCount       int        `json:"wantCount" gorm:"default:0;not null;index"`
	BrowseCount     int        `json:"browseCount" gorm:"default:0;not null"`
	CollectCount    int        `json:"collectCount" gorm:"default:0;not null"`
	Heat            float64    `json:"heat" gorm:"default:0;not null;index"`
	Location        string     `json:"location" gorm:"size:100"`
	SellerNick      string     `json:"sellerNick" gorm:"size:100"`
	SellerID        string     `json:"sellerId" gorm:"size:64;index"`
	ImageURL        string     `json:"imageUrl" gorm:"size:1000"`
	ImageURLs       string     `json:"imageUrls" gorm:"type:text"` // JSON array of gallery URLs
	ItemURL         string     `json:"itemUrl" gorm:"size:500"`
	Category        string     `json:"category" gorm:"size:100"`
	ConditionLabel  string     `json:"conditionLabel" gorm:"size:100;column:condition_label"`
	Keyword         string     `json:"keyword" gorm:"size:200;index"` // last matched watch keyword
	Status          string     `json:"status" gorm:"size:16;index;default:active;not null"`
	MissStreak      int        `json:"missStreak" gorm:"default:0;not null"` // consecutive keyword scans without sighting
	PublishedAt     *time.Time `json:"publishedAt,omitempty"`
	LastSeenAt      time.Time  `json:"lastSeenAt" gorm:"index"`
	FirstSeenAt     time.Time  `json:"firstSeenAt"`
	DetailFetchedAt *time.Time `json:"detailFetchedAt,omitempty"`
}

func (Listing) TableName() string { return constants.TableListings }

// ListingUpsertResult describes what changed during UpsertByItemID.
type ListingUpsertResult struct {
	Listing     *Listing
	Created     bool
	Reactivated bool
	PrevPrice   float64
	HadPrev     bool
}

// ComputeHeat synthesizes a heat score from engagement counters.
// Weight: want×3 + browse×0.1 + collect×1.
func ComputeHeat(want, browse, collect int) float64 {
	return float64(want)*3 + float64(browse)*0.1 + float64(collect)
}

// UpsertByItemID inserts or updates a listing by platform item id.
func (Listing) UpsertByItemID(db *gorm.DB, in *Listing) (ListingUpsertResult, error) {
	var out ListingUpsertResult
	var existing Listing
	// Find (not First) avoids GORM logging "record not found" on every new item.
	tx := db.Where("item_id = ?", in.ItemID).Limit(1).Find(&existing)
	if tx.Error != nil {
		return out, tx.Error
	}
	now := time.Now()
	in.Heat = ComputeHeat(in.WantCount, in.BrowseCount, in.CollectCount)
	in.LastSeenAt = now
	if in.Status == "" {
		in.Status = ListingStatusActive
	}

	if tx.RowsAffected == 0 {
		in.FirstSeenAt = now
		in.MissStreak = 0
		in.Status = ListingStatusActive
		if err := db.Create(in).Error; err != nil {
			return out, err
		}
		out.Listing = in
		out.Created = true
		return out, nil
	}

	out.HadPrev = true
	out.PrevPrice = existing.Price
	wasDelisted := existing.Status == ListingStatusDelisted

	existing.Title = in.Title
	// Keep last known engagement when this scan's detail enrich missed (want stays 0).
	if in.WantCount > 0 || in.BrowseCount > 0 || in.CollectCount > 0 {
		existing.WantCount = in.WantCount
		existing.BrowseCount = in.BrowseCount
		existing.CollectCount = in.CollectCount
		existing.Heat = in.Heat
	} else if existing.WantCount == 0 && existing.BrowseCount == 0 && existing.CollectCount == 0 {
		existing.Heat = in.Heat
	}
	if in.Price > 0 {
		existing.Price = in.Price
	}
	if in.OriginalPrice > 0 {
		existing.OriginalPrice = in.OriginalPrice
	}
	if in.Description != "" {
		existing.Description = in.Description
	}
	if in.ConditionLabel != "" {
		existing.ConditionLabel = in.ConditionLabel
	}
	if in.ImageURLs != "" {
		existing.ImageURLs = in.ImageURLs
	}
	if in.DetailFetchedAt != nil {
		existing.DetailFetchedAt = in.DetailFetchedAt
	}
	if in.Location != "" {
		existing.Location = in.Location
	}
	if in.SellerNick != "" {
		existing.SellerNick = in.SellerNick
	}
	if in.SellerID != "" {
		existing.SellerID = in.SellerID
	}
	if in.ImageURL != "" {
		existing.ImageURL = in.ImageURL
	}
	existing.ItemURL = in.ItemURL
	if in.Category != "" {
		existing.Category = in.Category
	}
	if in.Keyword != "" {
		existing.Keyword = in.Keyword
	}
	if in.PublishedAt != nil {
		existing.PublishedAt = in.PublishedAt
	}
	existing.LastSeenAt = now
	existing.MissStreak = 0
	existing.Status = ListingStatusActive
	if wasDelisted {
		out.Reactivated = true
	}
	if err := db.Save(&existing).Error; err != nil {
		return out, err
	}
	out.Listing = &existing
	return out, nil
}

// PreviousWatchItemIDs returns item ids from the last finished scan of a watch.
// excludeRunID skips the in-progress run (so we don't treat current sightings as "previous").
func PreviousWatchItemIDs(db *gorm.DB, watchID, excludeRunID uint) ([]string, error) {
	if db == nil || watchID == 0 {
		return nil, nil
	}
	q := db.Where("watch_id = ? AND status IN ?", watchID, []string{
		ScanStatusSuccess, ScanStatusPartial,
	})
	if excludeRunID > 0 {
		q = q.Where("id <> ?", excludeRunID)
	}
	var run ScanRun
	tx := q.Order("id DESC").Limit(1).Find(&run)
	if tx.Error != nil {
		return nil, tx.Error
	}
	if tx.RowsAffected == 0 {
		return nil, nil
	}
	var ids []string
	err := db.Model(&ListingSnapshot{}).Where("scan_run_id = ?", run.ID).
		Distinct("item_id").Pluck("item_id", &ids).Error
	return ids, err
}

// MarkMissingByPreviousSight bumps miss streak for items seen in a prior scan of this watch
// but not in the current result set, and not refreshed by another watch since scanStarted.
func (Listing) MarkMissingByPreviousSight(db *gorm.DB, previousIDs, seenIDs []string, scanStarted time.Time, threshold int) ([]Listing, error) {
	if db == nil || len(previousIDs) == 0 {
		return nil, nil
	}
	if threshold < 1 {
		threshold = 2
	}
	seen := map[string]struct{}{}
	for _, id := range seenIDs {
		seen[id] = struct{}{}
	}
	missing := make([]string, 0, len(previousIDs))
	for _, id := range previousIDs {
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		missing = append(missing, id)
	}
	if len(missing) == 0 {
		return nil, nil
	}
	q := db.Model(&Listing{}).Where("item_id IN ? AND status = ?", missing, ListingStatusActive)
	if !scanStarted.IsZero() {
		q = q.Where("last_seen_at < ?", scanStarted)
	}
	var candidates []Listing
	if err := q.Find(&candidates).Error; err != nil {
		return nil, err
	}
	var delisted []Listing
	for i := range candidates {
		row := &candidates[i]
		row.MissStreak++
		if row.MissStreak >= threshold {
			row.Status = ListingStatusDelisted
			if err := db.Save(row).Error; err != nil {
				continue
			}
			delisted = append(delisted, *row)
			continue
		}
		_ = db.Model(row).Update("miss_streak", row.MissStreak).Error
	}
	return delisted, nil
}

// MarkMissingFromScan bumps miss streak for active listings of keyword not in seenIDs.
// Deprecated path kept for tests; prefer MarkMissingByPreviousSight.
func (Listing) MarkMissingFromScan(db *gorm.DB, keyword string, seenIDs []string, threshold int) ([]Listing, error) {
	if db == nil || keyword == "" {
		return nil, nil
	}
	if threshold < 1 {
		threshold = 2
	}
	q := db.Model(&Listing{}).Where("keyword = ? AND status = ?", keyword, ListingStatusActive)
	if len(seenIDs) > 0 {
		q = q.Where("item_id NOT IN ?", seenIDs)
	}
	var candidates []Listing
	if err := q.Find(&candidates).Error; err != nil {
		return nil, err
	}
	var delisted []Listing
	for i := range candidates {
		row := &candidates[i]
		row.MissStreak++
		if row.MissStreak >= threshold {
			row.Status = ListingStatusDelisted
			if err := db.Save(row).Error; err != nil {
				continue
			}
			delisted = append(delisted, *row)
			continue
		}
		_ = db.Model(row).Update("miss_streak", row.MissStreak).Error
	}
	return delisted, nil
}

// ListingListFilter filters the listing catalog.
type ListingListFilter struct {
	Keyword string
	MinHeat *float64
	MinPrice *float64
	MaxPrice *float64
	Sort     string // heat | price | want | newest
}

// List returns paginated listings.
func (Listing) List(db *gorm.DB, page, size int, f ListingListFilter) ([]Listing, int64, error) {
	q := db.Model(&Listing{})
	if f.Keyword != "" {
		like := "%" + f.Keyword + "%"
		q = q.Where("keyword LIKE ? OR title LIKE ?", like, like)
	}
	if f.MinHeat != nil {
		q = q.Where("heat >= ?", *f.MinHeat)
	}
	if f.MinPrice != nil {
		q = q.Where("price >= ?", *f.MinPrice)
	}
	if f.MaxPrice != nil {
		q = q.Where("price <= ?", *f.MaxPrice)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	order := "heat DESC"
	switch f.Sort {
	case "price":
		order = "price ASC"
	case "want":
		order = "want_count DESC"
	case "newest":
		order = "last_seen_at DESC"
	}
	var rows []Listing
	err := q.Order(order).Offset((page - 1) * size).Limit(size).Find(&rows).Error
	return rows, total, err
}

// FindByID loads a listing.
func (Listing) FindByID(db *gorm.DB, id uint) (*Listing, error) {
	var row Listing
	if err := db.First(&row, id).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

// ListingSnapshot stores a point-in-time price/heat observation.
type ListingSnapshot struct {
	common.BaseModel
	ListingID uint    `json:"listingId" gorm:"index;not null"`
	ItemID    string  `json:"itemId" gorm:"size:64;index;not null"`
	Price     float64 `json:"price" gorm:"not null"`
	WantCount int     `json:"wantCount" gorm:"not null"`
	Heat      float64 `json:"heat" gorm:"not null"`
	ScanRunID uint    `json:"scanRunId" gorm:"index"`
}

func (ListingSnapshot) TableName() string { return constants.TableSnapshots }
