// Copyright (c) 2026 lingbyte. All rights reserved.

package models

import (
	"errors"
	"time"

	"github.com/LingByte/TorpedoDetect/internal/constants"
	"github.com/LingByte/TorpedoDetect/pkg/common"
	"gorm.io/gorm"
)

// Listing is a Xianyu on-sale item keyed by platform item_id.
type Listing struct {
	common.BaseModel
	ItemID       string     `json:"itemId" gorm:"size:64;uniqueIndex;not null"`
	Title        string     `json:"title" gorm:"size:500;not null"`
	Price        float64    `json:"price" gorm:"not null;index"`
	WantCount    int        `json:"wantCount" gorm:"default:0;not null;index"`
	BrowseCount  int        `json:"browseCount" gorm:"default:0;not null"`
	CollectCount int        `json:"collectCount" gorm:"default:0;not null"`
	Heat         float64    `json:"heat" gorm:"default:0;not null;index"`
	Location     string     `json:"location" gorm:"size:100"`
	SellerNick   string     `json:"sellerNick" gorm:"size:100"`
	SellerID     string     `json:"sellerId" gorm:"size:64;index"`
	ImageURL     string     `json:"imageUrl" gorm:"size:1000"`
	ItemURL      string     `json:"itemUrl" gorm:"size:500"`
	Category     string     `json:"category" gorm:"size:100"`
	Keyword      string     `json:"keyword" gorm:"size:200;index"` // last matched watch keyword
	PublishedAt  *time.Time `json:"publishedAt,omitempty"`
	LastSeenAt   time.Time  `json:"lastSeenAt" gorm:"index"`
	FirstSeenAt  time.Time  `json:"firstSeenAt"`
}

func (Listing) TableName() string { return constants.TableListings }

// ComputeHeat synthesizes a heat score from engagement counters.
// Weight: want×3 + browse×0.1 + collect×1.
func ComputeHeat(want, browse, collect int) float64 {
	return float64(want)*3 + float64(browse)*0.1 + float64(collect)
}

// UpsertByItemID inserts or updates a listing by platform item id.
func (Listing) UpsertByItemID(db *gorm.DB, in *Listing) (*Listing, bool, error) {
	var existing Listing
	err := db.Where("item_id = ?", in.ItemID).First(&existing).Error
	now := time.Now()
	in.Heat = ComputeHeat(in.WantCount, in.BrowseCount, in.CollectCount)
	in.LastSeenAt = now

	if errors.Is(err, gorm.ErrRecordNotFound) {
		in.FirstSeenAt = now
		if err := db.Create(in).Error; err != nil {
			return nil, false, err
		}
		return in, true, nil
	}
	if err != nil {
		return nil, false, err
	}

	existing.Title = in.Title
	existing.Price = in.Price
	existing.WantCount = in.WantCount
	existing.BrowseCount = in.BrowseCount
	existing.CollectCount = in.CollectCount
	existing.Heat = in.Heat
	existing.Location = in.Location
	existing.SellerNick = in.SellerNick
	existing.SellerID = in.SellerID
	existing.ImageURL = in.ImageURL
	existing.ItemURL = in.ItemURL
	existing.Category = in.Category
	if in.Keyword != "" {
		existing.Keyword = in.Keyword
	}
	if in.PublishedAt != nil {
		existing.PublishedAt = in.PublishedAt
	}
	existing.LastSeenAt = now
	if err := db.Save(&existing).Error; err != nil {
		return nil, false, err
	}
	return &existing, false, nil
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
