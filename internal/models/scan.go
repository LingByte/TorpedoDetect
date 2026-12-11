// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package models

import (
	"time"

	"github.com/LingByte/TorpedoDetect/internal/constants"
	"github.com/LingByte/TorpedoDetect/pkg/common"
	"gorm.io/gorm"
)

const (
	ScanStatusPending   = "pending"
	ScanStatusRunning   = "running"
	ScanStatusEnriching = "enriching"
	ScanStatusSuccess   = "success"
	ScanStatusPartial   = "partial"
	ScanStatusFailed    = "failed"
)

const (
	ScanKindMerchant  = "merchant"  // Scout：跟商
	ScanKindRival     = "rival"     // Rival：横向黑话探针
	ScanKindWatch     = "watch"     // Watcher：盯盘
	ScanKindDiscovery = "discovery" // 冷启动/宽种子
)

// ScanRun 一次采集执行记录。
type ScanRun struct {
	common.BaseModel
	Kind         string     `json:"kind" gorm:"size:16;not null;index;default:merchant;comment:类型merchant/rival/watch/discovery"`
	WatchID      uint       `json:"watchId" gorm:"index;default:0;comment:关联Watch"`
	FollowID     uint       `json:"followId" gorm:"index;default:0;comment:关联MerchantFollow"`
	SellerID     string     `json:"sellerId" gorm:"size:64;index;comment:卖家ID"`
	Keyword      string     `json:"keyword" gorm:"size:200;not null;default:'';comment:关键词或卖家标识"`
	Status       string     `json:"status" gorm:"size:20;not null;index;comment:状态"`
	Fetched      int        `json:"fetched" gorm:"default:0;not null;comment:抓取条数"`
	CreatedCount int        `json:"createdCount" gorm:"default:0;not null;comment:新增条数"`
	UpdatedCount int        `json:"updatedCount" gorm:"default:0;not null;comment:更新条数"`
	ErrorMessage string     `json:"errorMessage,omitempty" gorm:"size:1000;comment:错误信息"`
	StartedAt    *time.Time `json:"startedAt,omitempty" gorm:"comment:开始时间"`
	FinishedAt   *time.Time `json:"finishedAt,omitempty" gorm:"comment:结束时间"`
}

func (ScanRun) TableName() string { return constants.TableScanRuns }

// FindByID loads a scan run.
func (ScanRun) FindByID(db *gorm.DB, id uint) (*ScanRun, error) {
	var row ScanRun
	if err := db.First(&row, id).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

// List returns recent scan runs.
func (ScanRun) List(db *gorm.DB, page, size int, watchID *uint, kind string) ([]ScanRun, int64, error) {
	if page <= 0 {
		page = 1
	}
	if size <= 0 {
		size = 30
	}
	q := db.Model(&ScanRun{})
	if watchID != nil {
		q = q.Where("watch_id = ?", *watchID)
	}
	if kind != "" {
		q = q.Where("kind = ?", kind)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []ScanRun
	err := q.Order("id DESC").Offset((page-1)*size).Limit(size).Find(&rows).Error
	return rows, total, err
}

// Delete soft-deletes a scan run.
func (ScanRun) Delete(db *gorm.DB, id uint) error {
	return db.Delete(&ScanRun{}, id).Error
}
