// Copyright (c) 2026 lingbyte. All rights reserved.

package models

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/LingByte/TorpedoDetect/pkg/common"
	"gorm.io/gorm"
)

var ErrScheduleNotFound = errors.New("crawler/models: schedule not found")

// Schedule is a persisted timed-trigger definition for the crawler service.
type Schedule struct {
	common.BaseModel
	ScheduleID string `json:"scheduleId" gorm:"column:schedule_id;size:64;uniqueIndex;not null"`
	Name       string `json:"name" gorm:"size:200"`
	Kind       string `json:"kind" gorm:"size:32;index;not null"` // cron|interval|at|once
	Expr       string `json:"expr,omitempty" gorm:"size:128"`    // cron expression
	EveryMS    int64  `json:"everyMs,omitempty" gorm:"column:every_ms"`
	At         *time.Time `json:"at,omitempty"`
	Target     string `json:"target" gorm:"size:2000"`
	Priority   int    `json:"priority" gorm:"default:0"`
	MetaJSON   string `json:"-" gorm:"column:meta_json;type:text"`
	Enabled    bool   `json:"enabled" gorm:"default:true;index;not null"`
	MissPolicy string `json:"missPolicy" gorm:"size:32;default:skip"` // skip|catch_up
	MaxRuns    int    `json:"maxRuns" gorm:"default:0"`               // 0=unlimited
	RunCount   int    `json:"runCount" gorm:"default:0;not null"`
	LastRunAt  *time.Time `json:"lastRunAt,omitempty"`
	NextRunAt  *time.Time `json:"nextRunAt,omitempty;index"`
	LastError  string     `json:"lastError,omitempty" gorm:"size:2000"`
}

func (Schedule) TableName() string { return TableSchedules }

func (s *Schedule) Meta() map[string]string {
	if s == nil || s.MetaJSON == "" {
		return map[string]string{}
	}
	out := map[string]string{}
	_ = json.Unmarshal([]byte(s.MetaJSON), &out)
	return out
}

func (s *Schedule) SetMeta(m map[string]string) {
	if s == nil {
		return
	}
	if len(m) == 0 {
		s.MetaJSON = ""
		return
	}
	b, err := json.Marshal(m)
	if err != nil {
		return
	}
	s.MetaJSON = string(b)
}

// Save upserts by ScheduleID.
func (Schedule) Save(db *gorm.DB, in *Schedule) error {
	if db == nil || in == nil || in.ScheduleID == "" {
		return ErrScheduleNotFound
	}
	var existing Schedule
	tx := db.Where("schedule_id = ?", in.ScheduleID).Limit(1).Find(&existing)
	if tx.Error != nil {
		return tx.Error
	}
	if tx.RowsAffected == 0 {
		return db.Create(in).Error
	}
	in.ID = existing.ID
	in.CreatedAt = existing.CreatedAt
	// Map updates so zero times clear columns to NULL (struct Updates skip zeros).
	return db.Model(&existing).Updates(map[string]any{
		"name":        in.Name,
		"kind":        in.Kind,
		"expr":        in.Expr,
		"every_ms":    in.EveryMS,
		"at":          in.At,
		"target":      in.Target,
		"priority":    in.Priority,
		"meta_json":   in.MetaJSON,
		"enabled":     in.Enabled,
		"miss_policy": in.MissPolicy,
		"max_runs":    in.MaxRuns,
		"run_count":   in.RunCount,
		"last_run_at": in.LastRunAt,
		"next_run_at": in.NextRunAt,
		"last_error":  in.LastError,
	}).Error
}

// GetByScheduleID loads one schedule.
func (Schedule) GetByScheduleID(db *gorm.DB, id string) (*Schedule, error) {
	if db == nil || id == "" {
		return nil, ErrScheduleNotFound
	}
	var row Schedule
	tx := db.Where("schedule_id = ?", id).Limit(1).Find(&row)
	if tx.Error != nil {
		return nil, tx.Error
	}
	if tx.RowsAffected == 0 {
		return nil, ErrScheduleNotFound
	}
	return &row, nil
}

// ListEnabled returns enabled schedules.
func (Schedule) ListEnabled(db *gorm.DB) ([]Schedule, error) {
	if db == nil {
		return nil, nil
	}
	var rows []Schedule
	err := db.Where("enabled = ?", true).Order("next_run_at ASC, id ASC").Find(&rows).Error
	return rows, err
}

// ListAll returns all schedules.
func (Schedule) ListAll(db *gorm.DB) ([]Schedule, error) {
	if db == nil {
		return nil, nil
	}
	var rows []Schedule
	err := db.Order("id ASC").Find(&rows).Error
	return rows, err
}

// DeleteByScheduleID hard-deletes so schedule_id unique index can be reused.
func (Schedule) DeleteByScheduleID(db *gorm.DB, id string) error {
	if db == nil || id == "" {
		return ErrScheduleNotFound
	}
	res := db.Unscoped().Where("schedule_id = ?", id).Delete(&Schedule{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrScheduleNotFound
	}
	return nil
}
