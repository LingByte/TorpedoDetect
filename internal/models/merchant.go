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

// Merchant 闲鱼卖家主体，以 seller_id 唯一。
type Merchant struct {
	common.BaseModel
	SellerID   string     `json:"sellerId" gorm:"size:64;uniqueIndex;not null;comment:平台卖家ID"`
	Nick       string     `json:"nick" gorm:"size:128;comment:昵称"`
	Avatar     string     `json:"avatar" gorm:"size:1000;comment:头像URL"`
	Location   string     `json:"location" gorm:"size:100;comment:地区"`
	Intro      string     `json:"intro" gorm:"type:text;comment:简介"`
	ItemCount  int        `json:"itemCount" gorm:"default:0;comment:在售数量"`
	SoldCount  int        `json:"soldCount" gorm:"default:0;comment:已售数量"`
	Fans       int        `json:"fans" gorm:"default:0;comment:粉丝数"`
	Following  int        `json:"following" gorm:"default:0;comment:关注数"`
	CreditText string     `json:"creditText" gorm:"size:200;comment:信用文案"`
	HasShop    bool       `json:"hasShop" gorm:"default:false;comment:是否有店铺"`
	ProfileURL string     `json:"profileUrl" gorm:"size:500;comment:主页URL"`
	LastSyncAt *time.Time `json:"lastSyncAt,omitempty" gorm:"comment:最近同步时间"`
}

func (Merchant) TableName() string { return constants.TableMerchants }

// UpsertBySellerID inserts or refreshes merchant profile.
func (Merchant) UpsertBySellerID(db *gorm.DB, in *Merchant) (*Merchant, error) {
	var existing Merchant
	tx := db.Where("seller_id = ?", in.SellerID).Limit(1).Find(&existing)
	if tx.Error != nil {
		return nil, tx.Error
	}
	now := time.Now()
	in.LastSyncAt = &now
	if tx.RowsAffected == 0 {
		if err := db.Create(in).Error; err != nil {
			return nil, err
		}
		return in, nil
	}
	existing.Nick = firstNonEmpty(in.Nick, existing.Nick)
	if strings.HasPrefix(existing.Avatar, "td/") && !strings.HasPrefix(in.Avatar, "td/") {
		// keep mirrored avatar
	} else {
		existing.Avatar = firstNonEmpty(in.Avatar, existing.Avatar)
	}
	existing.Location = firstNonEmpty(in.Location, existing.Location)
	if in.Intro != "" {
		existing.Intro = in.Intro
	}
	existing.ItemCount = in.ItemCount
	existing.SoldCount = in.SoldCount
	existing.Fans = in.Fans
	existing.Following = in.Following
	existing.CreditText = firstNonEmpty(in.CreditText, existing.CreditText)
	existing.HasShop = in.HasShop
	existing.ProfileURL = firstNonEmpty(in.ProfileURL, existing.ProfileURL)
	existing.LastSyncAt = &now
	if err := db.Save(&existing).Error; err != nil {
		return nil, err
	}
	return &existing, nil
}

// FindBySellerID loads a merchant.
func (Merchant) FindBySellerID(db *gorm.DB, sellerID string) (*Merchant, error) {
	var row Merchant
	if err := db.Where("seller_id = ?", sellerID).First(&row).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

// FindByID loads by primary key.
func (Merchant) FindByID(db *gorm.DB, id uint) (*Merchant, error) {
	var row Merchant
	if err := db.First(&row, id).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

// MerchantListFilter filters merchants.
type MerchantListFilter struct {
	Q string
}

// List returns paginated merchants.
func (Merchant) List(db *gorm.DB, page, size int, f MerchantListFilter) ([]Merchant, int64, error) {
	if page <= 0 {
		page = 1
	}
	if size <= 0 {
		size = 20
	}
	q := db.Model(&Merchant{})
	if f.Q != "" {
		like := "%" + f.Q + "%"
		q = q.Where("seller_id LIKE ? OR nick LIKE ?", like, like)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []Merchant
	err := q.Order("id DESC").Offset((page-1)*size).Limit(size).Find(&rows).Error
	return rows, total, err
}

// UpdateFields patches merchant.
func (Merchant) UpdateFields(db *gorm.DB, id uint, patch map[string]any) (*Merchant, error) {
	if _, err := (Merchant{}).FindByID(db, id); err != nil {
		return nil, err
	}
	if err := db.Model(&Merchant{}).Where("id = ?", id).Updates(patch).Error; err != nil {
		return nil, err
	}
	return (Merchant{}).FindByID(db, id)
}

// Delete soft-deletes a merchant.
func (Merchant) Delete(db *gorm.DB, id uint) error {
	return db.Delete(&Merchant{}, id).Error
}

// DeleteByIDs soft-deletes many merchants.
func (Merchant) DeleteByIDs(db *gorm.DB, ids []uint) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	res := db.Delete(&Merchant{}, ids)
	return res.RowsAffected, res.Error
}

// DeleteFollowsByIDs soft-deletes many merchant follows.
func (MerchantFollow) DeleteByIDs(db *gorm.DB, ids []uint) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	res := db.Delete(&MerchantFollow{}, ids)
	return res.RowsAffected, res.Error
}

// MerchantFollow 本机对商家的持续订阅。
type MerchantFollow struct {
	common.BaseModel
	MerchantID  uint       `json:"merchantId" gorm:"index;not null;comment:商家主键"`
	SellerID    string     `json:"sellerId" gorm:"size:64;uniqueIndex;not null;comment:平台卖家ID"`
	Enabled     bool       `json:"enabled" gorm:"not null;default:true;index;comment:是否启用"`
	IntervalSec int        `json:"intervalSec" gorm:"not null;default:3600;comment:扫描间隔秒"`
	Note        string     `json:"note" gorm:"size:200;comment:备注"`
	LastScanAt  *time.Time `json:"lastScanAt,omitempty" gorm:"comment:最近扫描时间"`
	NextScanAt  *time.Time `json:"nextScanAt,omitempty;index;comment:下次扫描时间"`
	Pending     bool       `json:"pending" gorm:"not null;default:false;index;comment:是否待确认扩订"`
	TrackID     *uint      `json:"trackId,omitempty" gorm:"index;comment:所属赛道"`
}

func (MerchantFollow) TableName() string { return constants.TableMerchantFollows }

// FindByID loads a follow.
func (MerchantFollow) FindByID(db *gorm.DB, id uint) (*MerchantFollow, error) {
	var row MerchantFollow
	if err := db.First(&row, id).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

// ListFollows returns follows (optionally only enabled / pending).
func (MerchantFollow) ListFollows(db *gorm.DB, enabledOnly, pendingOnly bool) ([]MerchantFollow, error) {
	rows, _, err := (MerchantFollow{}).List(db, 1, 0, enabledOnly, pendingOnly)
	return rows, err
}

// List returns a page of follows with total count. size<=0 means all rows.
func (MerchantFollow) List(db *gorm.DB, page, size int, enabledOnly, pendingOnly bool) ([]MerchantFollow, int64, error) {
	return (MerchantFollow{}).ListTrack(db, page, size, enabledOnly, pendingOnly, nil)
}

// ListTrack optionally filters by track.
func (MerchantFollow) ListTrack(db *gorm.DB, page, size int, enabledOnly, pendingOnly bool, trackID *uint) ([]MerchantFollow, int64, error) {
	if page < 1 {
		page = 1
	}
	q := db.Model(&MerchantFollow{})
	if enabledOnly {
		q = q.Where("enabled = ?", true)
	}
	if pendingOnly {
		q = q.Where("pending = ?", true)
	}
	if trackID != nil && *trackID > 0 {
		q = q.Where("track_id = ?", *trackID)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []MerchantFollow
	qq := q.Order("id DESC")
	if size > 0 {
		qq = qq.Offset((page - 1) * size).Limit(size)
	}
	err := qq.Find(&rows).Error
	return rows, total, err
}

// UpdateFields patches a follow.
func (MerchantFollow) UpdateFields(db *gorm.DB, id uint, patch map[string]any) (*MerchantFollow, error) {
	if _, err := (MerchantFollow{}).FindByID(db, id); err != nil {
		return nil, err
	}
	if err := db.Model(&MerchantFollow{}).Where("id = ?", id).Updates(patch).Error; err != nil {
		return nil, err
	}
	return (MerchantFollow{}).FindByID(db, id)
}

// DueFollows returns enabled non-pending follows due for scout.
func (MerchantFollow) DueFollows(db *gorm.DB, now time.Time, limit int) ([]MerchantFollow, error) {
	var rows []MerchantFollow
	err := db.Where("enabled = ? AND pending = ? AND (next_scan_at IS NULL OR next_scan_at <= ?)", true, false, now).
		Order("next_scan_at ASC").Limit(limit).Find(&rows).Error
	return rows, err
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
