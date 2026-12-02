// Copyright (c) 2026 lingbyte. All rights reserved.

package models

import (
	"errors"
	"time"

	"github.com/LingByte/TorpedoDetect/internal/constants"
	"github.com/LingByte/TorpedoDetect/pkg/common"
	"gorm.io/gorm"
)

// Watch status.
const (
	WatchStatusActive   = 1
	WatchStatusPaused   = 0
	WatchStatusDisabled = -1
)

// Watch is a keyword monitoring subscription.
type Watch struct {
	common.BaseModel
	Name          string     `json:"name" gorm:"size:100;not null"`
	Keyword       string     `json:"keyword" gorm:"size:200;not null;index"`
	Pages         int        `json:"pages" gorm:"default:2;not null"`
	MinPrice      *float64   `json:"minPrice,omitempty"`
	MaxPrice      *float64   `json:"maxPrice,omitempty"`
	IntervalSec   int        `json:"intervalSec" gorm:"default:300;not null"`
	Status        int        `json:"status" gorm:"default:1;not null;index"`
	LastScannedAt *time.Time `json:"lastScannedAt,omitempty"`
	NextScanAt    *time.Time `json:"nextScanAt,omitempty;index"`
	OwnerID       uint       `json:"ownerId" gorm:"index"`
}

func (Watch) TableName() string { return constants.TableWatches }

// FindByID loads a watch by primary key.
func (Watch) FindByID(db *gorm.DB, id uint) (*Watch, error) {
	var w Watch
	if err := db.First(&w, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, gorm.ErrRecordNotFound
		}
		return nil, err
	}
	return &w, nil
}

// ListFilter for watches.
type WatchListFilter struct {
	Keyword string
	Status  *int
	OwnerID *uint
}

// List returns paginated watches.
func (Watch) List(db *gorm.DB, page, size int, f WatchListFilter) ([]Watch, int64, error) {
	q := db.Model(&Watch{})
	if f.Keyword != "" {
		like := "%" + f.Keyword + "%"
		q = q.Where("keyword LIKE ? OR name LIKE ?", like, like)
	}
	if f.Status != nil {
		q = q.Where("status = ?", *f.Status)
	}
	if f.OwnerID != nil {
		q = q.Where("owner_id = ?", *f.OwnerID)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []Watch
	err := q.Order("id DESC").Offset((page - 1) * size).Limit(size).Find(&rows).Error
	return rows, total, err
}

// DueWatches returns active watches whose next_scan_at is due.
func (Watch) DueWatches(db *gorm.DB, now time.Time, limit int) ([]Watch, error) {
	var rows []Watch
	err := db.Where("status = ? AND (next_scan_at IS NULL OR next_scan_at <= ?)", WatchStatusActive, now).
		Order("next_scan_at ASC").Limit(limit).Find(&rows).Error
	return rows, err
}
