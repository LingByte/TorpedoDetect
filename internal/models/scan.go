// Copyright (c) 2026 lingbyte. All rights reserved.

package models

import (
	"time"

	"github.com/LingByte/TorpedoDetect/internal/constants"
	"github.com/LingByte/TorpedoDetect/pkg/common"
	"gorm.io/gorm"
)

// ScanRun status.
const (
	ScanStatusPending   = "pending"
	ScanStatusRunning   = "running"   // fetching search list
	ScanStatusEnriching = "enriching" // async detail fill
	ScanStatusSuccess   = "success"
	ScanStatusPartial   = "partial" // list ok but detail enrich incomplete / blocked
	ScanStatusFailed    = "failed"
)

// ScanRun records one Watch scan execution.
type ScanRun struct {
	common.BaseModel
	WatchID      uint       `json:"watchId" gorm:"index;not null"`
	Keyword      string     `json:"keyword" gorm:"size:200;not null"`
	Status       string     `json:"status" gorm:"size:20;not null;index"`
	Fetched      int        `json:"fetched" gorm:"default:0;not null"`
	CreatedCount int        `json:"createdCount" gorm:"default:0;not null"`
	UpdatedCount int        `json:"updatedCount" gorm:"default:0;not null"`
	ErrorMessage string     `json:"errorMessage,omitempty" gorm:"size:1000"`
	StartedAt    *time.Time `json:"startedAt,omitempty"`
	FinishedAt   *time.Time `json:"finishedAt,omitempty"`
}

func (ScanRun) TableName() string { return constants.TableScanRuns }

// List returns recent scan runs.
func (ScanRun) List(db *gorm.DB, page, size int, watchID *uint) ([]ScanRun, int64, error) {
	q := db.Model(&ScanRun{})
	if watchID != nil {
		q = q.Where("watch_id = ?", *watchID)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []ScanRun
	err := q.Order("id DESC").Offset((page - 1) * size).Limit(size).Find(&rows).Error
	return rows, total, err
}
