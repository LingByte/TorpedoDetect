// Copyright (c) 2026 lingbyte. All rights reserved.

package models

import (
	"encoding/json"
	"time"

	"github.com/LingByte/TorpedoDetect/pkg/common"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// JobLog is one execution log line for a crawler job.
type JobLog struct {
	common.BaseModel
	LogID    string    `json:"logId" gorm:"column:log_id;size:64;uniqueIndex;not null"`
	JobID    string    `json:"jobId" gorm:"column:job_id;size:64;index;not null"`
	Level    string    `json:"level" gorm:"size:16;index"`
	Message  string    `json:"message" gorm:"size:2000"`
	FieldsJSON string  `json:"-" gorm:"column:fields_json;type:text"`
	At       time.Time `json:"at" gorm:"index"`
}

func (JobLog) TableName() string { return TableJobLogs }

// Fields returns parsed fields map.
func (l *JobLog) Fields() map[string]string {
	if l == nil || l.FieldsJSON == "" {
		return map[string]string{}
	}
	out := map[string]string{}
	_ = json.Unmarshal([]byte(l.FieldsJSON), &out)
	return out
}

// SetFields encodes fields into FieldsJSON.
func (l *JobLog) SetFields(m map[string]string) {
	if l == nil {
		return
	}
	if len(m) == 0 {
		l.FieldsJSON = ""
		return
	}
	b, err := json.Marshal(m)
	if err != nil {
		return
	}
	l.FieldsJSON = string(b)
}

// Append inserts one log line.
func (JobLog) Append(db *gorm.DB, in *JobLog) error {
	if db == nil || in == nil || in.JobID == "" {
		return ErrJobNotFound
	}
	if in.LogID == "" {
		in.LogID = uuid.NewString()
	}
	if in.At.IsZero() {
		in.At = time.Now()
	}
	return db.Create(in).Error
}

// ListByJobID returns logs oldest→newest. limit<=0 means all.
func (JobLog) ListByJobID(db *gorm.DB, jobID string, limit int) ([]JobLog, error) {
	if db == nil || jobID == "" {
		return nil, nil
	}
	q := db.Where("job_id = ?", jobID).Order("at ASC, id ASC")
	if limit > 0 {
		// take latest N then re-order — simple path: order desc limit then reverse
		var rows []JobLog
		if err := db.Where("job_id = ?", jobID).Order("at DESC, id DESC").Limit(limit).Find(&rows).Error; err != nil {
			return nil, err
		}
		for i, j := 0, len(rows)-1; i < j; i, j = i+1, j-1 {
			rows[i], rows[j] = rows[j], rows[i]
		}
		return rows, nil
	}
	var rows []JobLog
	if err := q.Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}
