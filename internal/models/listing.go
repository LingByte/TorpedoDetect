// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package models

import (
	"strings"
	"time"

	"github.com/LingByte/TorpedoDetect/internal/constants"
	"github.com/LingByte/TorpedoDetect/pkg/common"
	"gorm.io/gorm"
)

const (
	ListingStatusActive   = "active"
	ListingStatusDelisted = "delisted"
)

// Listing 在售商品快照，以平台 item_id 唯一。
type Listing struct {
	common.BaseModel
	ItemID          string     `json:"itemId" gorm:"size:64;uniqueIndex;not null;comment:平台商品ID"`
	Title           string     `json:"title" gorm:"size:500;not null;comment:标题原文"`
	Description     string     `json:"description" gorm:"type:text;comment:详情正文"`
	Price           float64    `json:"price" gorm:"not null;index;comment:现价"`
	OriginalPrice   float64    `json:"originalPrice" gorm:"default:0;comment:原价"`
	WantCount       int        `json:"wantCount" gorm:"default:0;not null;index;comment:想要数"`
	BrowseCount     int        `json:"browseCount" gorm:"default:0;not null;comment:浏览量"`
	CollectCount    int        `json:"collectCount" gorm:"default:0;not null;comment:收藏数"`
	Heat            float64    `json:"heat" gorm:"default:0;not null;index;comment:热度"`
	Location        string     `json:"location" gorm:"size:100;comment:地区"`
	SellerNick      string     `json:"sellerNick" gorm:"size:100;comment:卖家昵称"`
	SellerID        string     `json:"sellerId" gorm:"size:64;index;comment:卖家平台ID"`
	ImageURL        string     `json:"imageUrl" gorm:"size:1000;comment:主图URL"`
	ImageURLs       string     `json:"imageUrls" gorm:"type:text;comment:图片URL列表JSON"`
	ItemURL         string     `json:"itemUrl" gorm:"size:500;comment:商品页URL"`
	Category        string     `json:"category" gorm:"size:100;comment:类目"`
	ConditionLabel  string     `json:"conditionLabel" gorm:"size:100;column:condition_label;comment:成色"`
	Keyword         string     `json:"keyword" gorm:"size:200;index;comment:最近命中的搜索/盯盘词"`
	TrackID         *uint      `json:"trackId,omitempty" gorm:"index;comment:所属赛道"`
	Status          string     `json:"status" gorm:"size:16;index;default:active;not null;comment:状态active/delisted"`
	MissStreak      int        `json:"missStreak" gorm:"default:0;not null;comment:连续未扫到次数"`
	PublishedAt     *time.Time `json:"publishedAt,omitempty" gorm:"comment:平台发布时间"`
	LastSeenAt      time.Time  `json:"lastSeenAt" gorm:"index;comment:最近见到时间"`
	FirstSeenAt     time.Time  `json:"firstSeenAt" gorm:"comment:首次入库时间"`
	DetailFetchedAt *time.Time `json:"detailFetchedAt,omitempty" gorm:"comment:详情拉取时间"`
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

// ComputeHeat synthesizes Heat from engagement counters.
func ComputeHeat(want, browse, collect int) float64 {
	return float64(want)*3 + float64(browse)*0.1 + float64(collect)
}

// UpsertByItemID inserts or updates a listing by platform item id.
// Soft-deleted rows are restored (Unscoped lookup) so unique(item_id) never false-creates.
func (Listing) UpsertByItemID(db *gorm.DB, in *Listing) (ListingUpsertResult, error) {
	var out ListingUpsertResult
	var existing Listing
	// uniqueIndex 含软删行；必须 Unscoped 才能命中并恢复，否则 Create 会 UNIQUE 撞车。
	tx := db.Unscoped().Where("item_id = ?", in.ItemID).Limit(1).Find(&existing)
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
	wasSoftDeleted := existing.DeletedAt.Valid
	if wasSoftDeleted {
		existing.DeletedAt = gorm.DeletedAt{}
		out.Reactivated = true
		if existing.FirstSeenAt.IsZero() {
			existing.FirstSeenAt = now
		}
	}

	existing.Title = in.Title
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
	// 已转存对象存储的封面不要被闲鱼原链覆盖
	if in.ImageURL != "" && !strings.HasPrefix(existing.ImageURL, "td/") {
		existing.ImageURL = in.ImageURL
	} else if in.ImageURL != "" && strings.HasPrefix(in.ImageURL, "td/") {
		existing.ImageURL = in.ImageURL
	}
	existing.ItemURL = in.ItemURL
	if in.Category != "" {
		existing.Category = in.Category
	}
	if in.Keyword != "" {
		existing.Keyword = in.Keyword
	}
	if in.TrackID != nil && *in.TrackID > 0 {
		existing.TrackID = in.TrackID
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
	// Unscoped Save 才能清掉 deleted_at
	if err := db.Unscoped().Save(&existing).Error; err != nil {
		return out, err
	}
	out.Listing = &existing
	return out, nil
}

// ListingListFilter filters the listing catalog.
type ListingListFilter struct {
	Keyword  string
	SellerID string
	Status   string
	TrackID  *uint
	MinHeat  *float64
	MinPrice *float64
	MaxPrice *float64
	Sort     string // heat | price | want | newest
}

// List returns paginated listings.
func (Listing) List(db *gorm.DB, page, size int, f ListingListFilter) ([]Listing, int64, error) {
	if page <= 0 {
		page = 1
	}
	if size <= 0 {
		size = 20
	}
	q := db.Model(&Listing{})
	if f.Keyword != "" {
		like := "%" + f.Keyword + "%"
		q = q.Where("keyword LIKE ? OR title LIKE ?", like, like)
	}
	if f.SellerID != "" {
		q = q.Where("seller_id = ?", f.SellerID)
	}
	if f.TrackID != nil && *f.TrackID > 0 {
		q = q.Where("track_id = ?", *f.TrackID)
	}
	if f.Status != "" {
		q = q.Where("status = ?", f.Status)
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
	err := q.Order(order).Offset((page-1)*size).Limit(size).Find(&rows).Error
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

// UpdateFields patches mutable listing fields.
func (Listing) UpdateFields(db *gorm.DB, id uint, patch map[string]any) (*Listing, error) {
	row, err := (Listing{}).FindByID(db, id)
	if err != nil {
		return nil, err
	}
	if err := db.Model(row).Updates(patch).Error; err != nil {
		return nil, err
	}
	return (Listing{}).FindByID(db, id)
}

// Delete soft-deletes a listing.
func (Listing) Delete(db *gorm.DB, id uint) error {
	return db.Delete(&Listing{}, id).Error
}

// DeleteByIDs soft-deletes many listings.
func (Listing) DeleteByIDs(db *gorm.DB, ids []uint) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	res := db.Delete(&Listing{}, ids)
	return res.RowsAffected, res.Error
}

// ListingSnapshot 价格/热度观测点。
type ListingSnapshot struct {
	common.BaseModel
	ListingID uint    `json:"listingId" gorm:"index;not null;comment:商品主键"`
	ItemID    string  `json:"itemId" gorm:"size:64;index;not null;comment:平台商品ID"`
	Price     float64 `json:"price" gorm:"not null;comment:观测价格"`
	WantCount int     `json:"wantCount" gorm:"not null;comment:观测想要数"`
	Heat      float64 `json:"heat" gorm:"not null;comment:观测热度"`
	ScanRunID uint    `json:"scanRunId" gorm:"index;comment:关联扫描轮次"`
}

func (ListingSnapshot) TableName() string { return constants.TableSnapshots }
