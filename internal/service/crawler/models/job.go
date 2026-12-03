// Copyright (c) 2026 lingbyte. All rights reserved.

package models

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/LingByte/TorpedoDetect/pkg/common"
	"gorm.io/gorm"
)

var (
	// ErrJobNotFound is returned when a job_id does not exist.
	ErrJobNotFound = errors.New("crawler/models: job not found")
)

// Job is the persisted crawl/work unit for the crawler service.
type Job struct {
	common.BaseModel
	JobID     string     `json:"jobId" gorm:"column:job_id;size:64;uniqueIndex;not null"`
	Target    string     `json:"target" gorm:"size:2000"`
	Priority  int        `json:"priority" gorm:"default:0;index"`
	Status    string     `json:"status" gorm:"size:32;index;not null"`
	Attempts  int        `json:"attempts" gorm:"default:0;not null"`
	MaxTries  int        `json:"maxTries" gorm:"default:0;not null"`
	MetaJSON  string     `json:"-" gorm:"column:meta_json;type:text"`
	Err       string     `json:"err,omitempty" gorm:"size:2000"`
	StartedAt *time.Time `json:"startedAt,omitempty"`
	Finished  *time.Time `json:"finished,omitempty"`
}

func (Job) TableName() string { return TableJobs }

// Meta returns parsed meta map.
func (j *Job) Meta() map[string]string {
	if j == nil || j.MetaJSON == "" {
		return map[string]string{}
	}
	out := map[string]string{}
	_ = json.Unmarshal([]byte(j.MetaJSON), &out)
	return out
}

// SetMeta encodes meta into MetaJSON.
func (j *Job) SetMeta(m map[string]string) {
	if j == nil {
		return
	}
	if len(m) == 0 {
		j.MetaJSON = ""
		return
	}
	b, err := json.Marshal(m)
	if err != nil {
		return
	}
	j.MetaJSON = string(b)
}

// Save upserts by JobID.
func (Job) Save(db *gorm.DB, in *Job) error {
	if db == nil || in == nil || in.JobID == "" {
		return ErrJobNotFound
	}
	var existing Job
	tx := db.Where("job_id = ?", in.JobID).Limit(1).Find(&existing)
	if tx.Error != nil {
		return tx.Error
	}
	if tx.RowsAffected == 0 {
		return db.Create(in).Error
	}
	in.ID = existing.ID
	in.CreatedAt = existing.CreatedAt
	// Map updates so nil times clear columns (struct Updates skip zeros).
	return db.Model(&existing).Updates(map[string]any{
		"target":     in.Target,
		"priority":   in.Priority,
		"status":     in.Status,
		"attempts":   in.Attempts,
		"max_tries":  in.MaxTries,
		"meta_json":  in.MetaJSON,
		"err":        in.Err,
		"started_at": in.StartedAt,
		"finished":   in.Finished,
	}).Error
}

// GetByJobID loads one job by business id.
func (Job) GetByJobID(db *gorm.DB, jobID string) (*Job, error) {
	if db == nil || jobID == "" {
		return nil, ErrJobNotFound
	}
	var row Job
	tx := db.Where("job_id = ?", jobID).Limit(1).Find(&row)
	if tx.Error != nil {
		return nil, tx.Error
	}
	if tx.RowsAffected == 0 {
		return nil, ErrJobNotFound
	}
	return &row, nil
}

// ListByStatus returns jobs filtered by status (empty = all).
func (Job) ListByStatus(db *gorm.DB, statuses ...string) ([]Job, error) {
	if db == nil {
		return nil, nil
	}
	q := db.Model(&Job{})
	if len(statuses) > 0 {
		q = q.Where("status IN ?", statuses)
	}
	var rows []Job
	if err := q.Order("priority DESC, id ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}
