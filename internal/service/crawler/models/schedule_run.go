// Copyright (c) 2026 lingbyte. All rights reserved.

package models

import (
	"errors"
	"time"

	"github.com/LingByte/TorpedoDetect/pkg/common"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

var ErrScheduleRunNotFound = errors.New("crawler/models: schedule run not found")

// ScheduleRun is one trigger attempt for a schedule (XXL-JOB-like fire log).
// It links schedule_id → crawl job_id when dispatch succeeds or even when
// Submit rejects (job row may still exist as rejected).
type ScheduleRun struct {
	common.BaseModel
	RunID      string     `json:"runId" gorm:"column:run_id;size:64;uniqueIndex;not null"`
	ScheduleID string     `json:"scheduleId" gorm:"column:schedule_id;size:64;index;not null"`
	JobID      string     `json:"jobId,omitempty" gorm:"column:job_id;size:64;index"`
	Trigger    string     `json:"trigger" gorm:"size:16;index"` // schedule|manual
	Status     string     `json:"status" gorm:"size:32;index;not null"` // ok|dispatch_failed
	Error      string     `json:"error,omitempty" gorm:"size:2000"`
	TriggeredAt time.Time `json:"triggeredAt" gorm:"index;not null"`
}

func (ScheduleRun) TableName() string { return TableScheduleRuns }

// Append inserts one schedule fire record.
func (ScheduleRun) Append(db *gorm.DB, in *ScheduleRun) error {
	if db == nil || in == nil || in.ScheduleID == "" {
		return ErrScheduleRunNotFound
	}
	if in.RunID == "" {
		in.RunID = uuid.NewString()
	}
	if in.TriggeredAt.IsZero() {
		in.TriggeredAt = time.Now()
	}
	if in.Status == "" {
		in.Status = "ok"
	}
	return db.Create(in).Error
}

// ListByScheduleID returns newest-first runs. limit<=0 means all (capped soft at 1000).
func (ScheduleRun) ListByScheduleID(db *gorm.DB, scheduleID string, limit int) ([]ScheduleRun, error) {
	if db == nil || scheduleID == "" {
		return nil, nil
	}
	if limit <= 0 {
		limit = 1000
	}
	var rows []ScheduleRun
	err := db.Where("schedule_id = ?", scheduleID).
		Order("triggered_at DESC, id DESC").
		Limit(limit).
		Find(&rows).Error
	return rows, err
}
