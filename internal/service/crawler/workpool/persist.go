// Copyright (c) 2026 lingbyte. All rights reserved.

package workpool

import (
	"time"

	crawmodels "github.com/LingByte/TorpedoDetect/internal/service/crawler/models"
	"gorm.io/gorm"
)

func jobToModel(j *Job) *crawmodels.Job {
	if j == nil {
		return nil
	}
	row := &crawmodels.Job{
		JobID:    j.ID,
		Target:   j.Target,
		Priority: j.Priority,
		Status:   string(j.Status),
		Attempts: j.Attempts,
		MaxTries: j.MaxTries,
		Err:      j.Err,
	}
	row.SetMeta(j.Meta)
	if !j.StartedAt.IsZero() {
		t := j.StartedAt
		row.StartedAt = &t
	}
	if !j.Finished.IsZero() {
		t := j.Finished
		row.Finished = &t
	}
	return row
}

func modelToJob(row *crawmodels.Job) *Job {
	if row == nil {
		return nil
	}
	j := &Job{
		ID:       row.JobID,
		Target:   row.Target,
		Priority: row.Priority,
		Status:   JobStatus(row.Status),
		Attempts: row.Attempts,
		MaxTries: row.MaxTries,
		Meta:     row.Meta(),
		Err:      row.Err,
	}
	if row.StartedAt != nil {
		j.StartedAt = *row.StartedAt
	}
	if row.Finished != nil {
		j.Finished = *row.Finished
	}
	j.CreatedAt = row.CreatedAt
	j.UpdatedAt = row.UpdatedAt
	return j
}

func saveJobDB(db *gorm.DB, j *Job) error {
	if db == nil || j == nil {
		return nil
	}
	return (crawmodels.Job{}).Save(db, jobToModel(j))
}

func getJobDB(db *gorm.DB, id string) (*Job, error) {
	if db == nil {
		return nil, ErrTaskNotFound
	}
	row, err := (crawmodels.Job{}).GetByJobID(db, id)
	if err != nil {
		if err == crawmodels.ErrJobNotFound {
			return nil, ErrTaskNotFound
		}
		return nil, err
	}
	return modelToJob(row), nil
}

func listJobsDB(db *gorm.DB, states ...JobStatus) ([]Job, error) {
	if db == nil {
		return nil, nil
	}
	ss := make([]string, 0, len(states))
	for _, st := range states {
		ss = append(ss, string(st))
	}
	rows, err := (crawmodels.Job{}).ListByStatus(db, ss...)
	if err != nil {
		return nil, err
	}
	out := make([]Job, 0, len(rows))
	for i := range rows {
		out = append(out, *modelToJob(&rows[i]))
	}
	return out, nil
}

func appendLogDB(db *gorm.DB, log TaskLog) error {
	if db == nil || log.JobID == "" {
		return nil
	}
	row := &crawmodels.JobLog{
		LogID:   log.ID,
		JobID:   log.JobID,
		Level:   string(log.Level),
		Message: log.Message,
		At:      log.At,
	}
	if row.At.IsZero() {
		row.At = time.Now()
	}
	row.SetFields(log.Fields)
	return (crawmodels.JobLog{}).Append(db, row)
}

func listLogsDB(db *gorm.DB, jobID string, limit int) ([]TaskLog, error) {
	if db == nil {
		return nil, nil
	}
	rows, err := (crawmodels.JobLog{}).ListByJobID(db, jobID, limit)
	if err != nil {
		return nil, err
	}
	out := make([]TaskLog, 0, len(rows))
	for _, r := range rows {
		out = append(out, TaskLog{
			ID:      r.LogID,
			JobID:   r.JobID,
			Level:   LogLevel(r.Level),
			Message: r.Message,
			Fields:  r.Fields(),
			At:      r.At,
		})
	}
	return out, nil
}
