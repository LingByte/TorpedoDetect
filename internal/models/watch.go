// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package models

import (
	"errors"
	"time"

	"github.com/LingByte/TorpedoDetect/internal/constants"
	"github.com/LingByte/TorpedoDetect/pkg/common"
	"gorm.io/gorm"
)

const (
	WatchStatusActive   = 1
	WatchStatusPaused   = 0
	WatchStatusDisabled = -1
)

// Watch 关键词盯盘订阅。
type Watch struct {
	common.BaseModel
	Name          string     `json:"name" gorm:"size:100;not null;comment:显示名"`
	Keyword       string     `json:"keyword" gorm:"size:200;not null;index;comment:盯盘关键词"`
	Pages         int        `json:"pages" gorm:"default:2;not null;comment:每次翻页数"`
	MinPrice      *float64   `json:"minPrice,omitempty" gorm:"comment:最低价"`
	MaxPrice      *float64   `json:"maxPrice,omitempty" gorm:"comment:最高价"`
	IntervalSec   int        `json:"intervalSec" gorm:"default:1800;not null;comment:扫描间隔秒(默认30分钟,防风控)"`
	Status        int        `json:"status" gorm:"default:1;not null;index;comment:状态1启用0暂停-1禁用"`
	LastScannedAt *time.Time `json:"lastScannedAt,omitempty" gorm:"comment:最近扫描时间"`
	NextScanAt    *time.Time `json:"nextScanAt,omitempty;index;comment:下次扫描时间"`
	TrackID       *uint      `json:"trackId,omitempty" gorm:"index;comment:所属赛道"`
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

// WatchListFilter for watches.
type WatchListFilter struct {
	Keyword string
	Status  *int
	TrackID *uint
}

// List returns paginated watches.
func (Watch) List(db *gorm.DB, page, size int, f WatchListFilter) ([]Watch, int64, error) {
	if page <= 0 {
		page = 1
	}
	if size <= 0 {
		size = 20
	}
	q := db.Model(&Watch{})
	if f.Keyword != "" {
		like := "%" + f.Keyword + "%"
		q = q.Where("keyword LIKE ? OR name LIKE ?", like, like)
	}
	if f.Status != nil {
		q = q.Where("status = ?", *f.Status)
	}
	if f.TrackID != nil && *f.TrackID > 0 {
		q = q.Where("track_id = ?", *f.TrackID)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []Watch
	err := q.Order("id DESC").Offset((page-1)*size).Limit(size).Find(&rows).Error
	return rows, total, err
}

// UpdateFields patches a watch.
func (Watch) UpdateFields(db *gorm.DB, id uint, patch map[string]any) (*Watch, error) {
	if _, err := (Watch{}).FindByID(db, id); err != nil {
		return nil, err
	}
	if err := db.Model(&Watch{}).Where("id = ?", id).Updates(patch).Error; err != nil {
		return nil, err
	}
	return (Watch{}).FindByID(db, id)
}

// Delete soft-deletes a watch.
func (Watch) Delete(db *gorm.DB, id uint) error {
	return db.Delete(&Watch{}, id).Error
}

// DeleteByIDs soft-deletes many watches.
func (Watch) DeleteByIDs(db *gorm.DB, ids []uint) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	res := db.Delete(&Watch{}, ids)
	return res.RowsAffected, res.Error
}

// DueWatches returns active watches whose next_scan_at is due.
func (Watch) DueWatches(db *gorm.DB, now time.Time, limit int) ([]Watch, error) {
	var rows []Watch
	err := db.Where("status = ? AND (next_scan_at IS NULL OR next_scan_at <= ?)", WatchStatusActive, now).
		Order("next_scan_at ASC").Limit(limit).Find(&rows).Error
	return rows, err
}
