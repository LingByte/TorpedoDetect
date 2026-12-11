// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package workpool

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"gorm.io/gorm"
)

// JobModel GORM 作业表。
type JobModel struct {
	ID          string     `gorm:"column:id;primaryKey;size:64"`
	Pool        string     `gorm:"column:pool;size:64;index:idx_wp_pool_status,priority:1;not null"`
	Kind        string     `gorm:"column:kind;size:128;not null"`
	Payload     []byte     `gorm:"column:payload;type:text"`
	Status      string     `gorm:"column:status;size:32;index:idx_wp_pool_status,priority:2;not null"`
	Attempts    int        `gorm:"column:attempts;not null;default:0"`
	MaxAttempts int        `gorm:"column:max_attempts;not null;default:3"`
	Priority    int        `gorm:"column:priority;not null;default:0"`
	LastError   string     `gorm:"column:last_error;type:text"`
	Result      []byte     `gorm:"column:result;type:text"`
	ScheduledAt time.Time  `gorm:"column:scheduled_at;index"`
	StartedAt   *time.Time `gorm:"column:started_at"`
	FinishedAt  *time.Time `gorm:"column:finished_at"`
	MetaJSON    string     `gorm:"column:meta;type:text"`
	CreatedAt   time.Time  `gorm:"column:created_at;autoCreateTime"`
	UpdatedAt   time.Time  `gorm:"column:updated_at;autoUpdateTime"`
}

func (JobModel) TableName() string { return "workpool_jobs" }

// JobLogModel GORM 作业日志表。
type JobLogModel struct {
	ID        uint64    `gorm:"column:id;primaryKey;autoIncrement"`
	JobID     string    `gorm:"column:job_id;size:64;index;not null"`
	Pool      string    `gorm:"column:pool;size:64;index;not null"`
	Level     string    `gorm:"column:level;size:16;not null"`
	Message   string    `gorm:"column:message;type:text;not null"`
	Fields    string    `gorm:"column:fields;type:text"`
	CreatedAt time.Time `gorm:"column:created_at;autoCreateTime;index"`
}

func (JobLogModel) TableName() string { return "workpool_job_logs" }

// GormStore 基于 GORM 的持久化适配器。
type GormStore struct {
	db *gorm.DB
}

// NewGormStore 创建 Store；会 AutoMigrate 作业与日志表。
func NewGormStore(db *gorm.DB) (*GormStore, error) {
	if db == nil {
		return nil, errors.New("workpool: nil gorm db")
	}
	if err := db.AutoMigrate(&JobModel{}, &JobLogModel{}); err != nil {
		return nil, err
	}
	return &GormStore{db: db}, nil
}

func (s *GormStore) Save(ctx context.Context, job *Job) error {
	m := jobToModel(job)
	err := s.db.WithContext(ctx).Create(m).Error
	if err != nil {
		if isDuplicate(err) {
			return ErrDuplicate
		}
		return err
	}
	return nil
}

func (s *GormStore) Update(ctx context.Context, job *Job) error {
	m := jobToModel(job)
	res := s.db.WithContext(ctx).Model(&JobModel{}).Where("id = ?", job.ID).Updates(jobUpdateMap(m))
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *GormStore) CompareAndUpdate(ctx context.Context, job *Job, expect Status) (bool, error) {
	m := jobToModel(job)
	res := s.db.WithContext(ctx).Model(&JobModel{}).
		Where("id = ? AND status = ?", job.ID, string(expect)).
		Updates(jobUpdateMap(m))
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected > 0, nil
}

func jobUpdateMap(m *JobModel) map[string]any {
	return map[string]any{
		"pool":         m.Pool,
		"kind":         m.Kind,
		"payload":      m.Payload,
		"status":       m.Status,
		"attempts":     m.Attempts,
		"max_attempts": m.MaxAttempts,
		"priority":     m.Priority,
		"last_error":   m.LastError,
		"result":       m.Result,
		"scheduled_at": m.ScheduledAt,
		"started_at":   m.StartedAt,
		"finished_at":  m.FinishedAt,
		"meta":         m.MetaJSON,
		"updated_at":   time.Now(),
	}
}

func (s *GormStore) Get(ctx context.Context, id string) (*Job, error) {
	var m JobModel
	err := s.db.WithContext(ctx).Where("id = ?", id).First(&m).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return modelToJob(&m), nil
}

func (s *GormStore) List(ctx context.Context, q ListQuery) ([]*Job, error) {
	var rows []JobModel
	db := s.applyListQuery(s.db.WithContext(ctx).Model(&JobModel{}), q).
		Order("priority DESC, created_at ASC")
	if q.Offset > 0 {
		db = db.Offset(q.Offset)
	}
	if q.Limit > 0 {
		db = db.Limit(q.Limit)
	}
	if err := db.Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]*Job, 0, len(rows))
	for i := range rows {
		out = append(out, modelToJob(&rows[i]))
	}
	return out, nil
}

func (s *GormStore) Count(ctx context.Context, q ListQuery) (int64, error) {
	var n int64
	err := s.applyListQuery(s.db.WithContext(ctx).Model(&JobModel{}), q).Count(&n).Error
	return n, err
}

func (s *GormStore) ListByStatus(ctx context.Context, pool string, statuses ...Status) ([]*Job, error) {
	return s.List(ctx, ListQuery{Pool: pool, Statuses: statuses})
}

func (s *GormStore) Delete(ctx context.Context, id string) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("job_id = ?", id).Delete(&JobLogModel{}).Error; err != nil {
			return err
		}
		res := tx.Where("id = ?", id).Delete(&JobModel{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrNotFound
		}
		return nil
	})
}

func (s *GormStore) DeleteByStatus(ctx context.Context, pool string, statuses ...Status) (int64, error) {
	q := ListQuery{Pool: pool, Statuses: statuses}
	var ids []string
	if err := s.applyListQuery(s.db.WithContext(ctx).Model(&JobModel{}), q).
		Pluck("id", &ids).Error; err != nil {
		return 0, err
	}
	if len(ids) == 0 {
		return 0, nil
	}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("job_id IN ?", ids).Delete(&JobLogModel{}).Error; err != nil {
			return err
		}
		return tx.Where("id IN ?", ids).Delete(&JobModel{}).Error
	})
	if err != nil {
		return 0, err
	}
	return int64(len(ids)), nil
}

func (s *GormStore) applyListQuery(db *gorm.DB, q ListQuery) *gorm.DB {
	if q.Pool != "" {
		db = db.Where("pool = ?", q.Pool)
	}
	if q.Kind != "" {
		db = db.Where("kind = ?", q.Kind)
	}
	if len(q.Statuses) > 0 {
		sts := make([]string, len(q.Statuses))
		for i, st := range q.Statuses {
			sts[i] = string(st)
		}
		db = db.Where("status IN ?", sts)
	}
	return db
}

func (s *GormStore) AppendLog(ctx context.Context, log JobLog) error {
	m := JobLogModel{
		JobID:   log.JobID,
		Pool:    log.Pool,
		Level:   log.Level,
		Message: log.Message,
		Fields:  log.Fields,
	}
	if !log.CreatedAt.IsZero() {
		m.CreatedAt = log.CreatedAt
	}
	return s.db.WithContext(ctx).Create(&m).Error
}

func (s *GormStore) ListLogs(ctx context.Context, jobID string, limit int) ([]JobLog, error) {
	q := s.db.WithContext(ctx).Where("job_id = ?", jobID).Order("created_at ASC, id ASC")
	if limit > 0 {
		// 取最近 limit：先倒序再反转
		var rows []JobLogModel
		if err := s.db.WithContext(ctx).Where("job_id = ?", jobID).
			Order("created_at DESC, id DESC").Limit(limit).Find(&rows).Error; err != nil {
			return nil, err
		}
		for i, j := 0, len(rows)-1; i < j; i, j = i+1, j-1 {
			rows[i], rows[j] = rows[j], rows[i]
		}
		return modelsToLogs(rows), nil
	}
	var rows []JobLogModel
	if err := q.Find(&rows).Error; err != nil {
		return nil, err
	}
	return modelsToLogs(rows), nil
}

func (s *GormStore) DeleteLogs(ctx context.Context, jobID string) error {
	return s.db.WithContext(ctx).Where("job_id = ?", jobID).Delete(&JobLogModel{}).Error
}

// ToJob 将 GORM 行转为领域 Job。
func (m *JobModel) ToJob() *Job {
	if m == nil {
		return nil
	}
	return modelToJob(m)
}

// FromJob 用领域 Job 填充 GORM 行（新建或覆盖字段）。
func (m *JobModel) FromJob(j *Job) {
	if m == nil || j == nil {
		return
	}
	*m = *jobToModel(j)
}

// JobModelFrom 从领域 Job 构造 GORM 行。
func JobModelFrom(j *Job) *JobModel {
	if j == nil {
		return nil
	}
	return jobToModel(j)
}

func jobToModel(j *Job) *JobModel {
	meta := ""
	if len(j.Meta) > 0 {
		b, _ := json.Marshal(j.Meta)
		meta = string(b)
	}
	return &JobModel{
		ID:          j.ID,
		Pool:        j.Pool,
		Kind:        j.Kind,
		Payload:     []byte(j.Payload),
		Status:      string(j.Status),
		Attempts:    j.Attempts,
		MaxAttempts: j.MaxAttempts,
		Priority:    j.Priority,
		LastError:   j.LastError,
		Result:      []byte(j.Result),
		ScheduledAt: j.ScheduledAt,
		StartedAt:   j.StartedAt,
		FinishedAt:  j.FinishedAt,
		MetaJSON:    meta,
		CreatedAt:   j.CreatedAt,
		UpdatedAt:   j.UpdatedAt,
	}
}

func modelToJob(m *JobModel) *Job {
	j := &Job{
		ID:          m.ID,
		Pool:        m.Pool,
		Kind:        m.Kind,
		Payload:     json.RawMessage(m.Payload),
		Status:      Status(m.Status),
		Attempts:    m.Attempts,
		MaxAttempts: m.MaxAttempts,
		Priority:    m.Priority,
		LastError:   m.LastError,
		Result:      json.RawMessage(m.Result),
		ScheduledAt: m.ScheduledAt,
		StartedAt:   m.StartedAt,
		FinishedAt:  m.FinishedAt,
		CreatedAt:   m.CreatedAt,
		UpdatedAt:   m.UpdatedAt,
	}
	if m.MetaJSON != "" {
		_ = json.Unmarshal([]byte(m.MetaJSON), &j.Meta)
	}
	return j
}

func modelsToLogs(rows []JobLogModel) []JobLog {
	out := make([]JobLog, len(rows))
	for i, r := range rows {
		out[i] = JobLog{
			ID:        r.ID,
			JobID:     r.JobID,
			Pool:      r.Pool,
			Level:     r.Level,
			Message:   r.Message,
			Fields:    r.Fields,
			CreatedAt: r.CreatedAt,
		}
	}
	return out
}

func isDuplicate(err error) bool {
	if err == nil {
		return false
	}
	// SQLite / MySQL / Postgres 粗匹配；精确约束交给上层 ErrDuplicate。
	msg := err.Error()
	return containsAny(msg, "UNIQUE", "unique", "Duplicate", "duplicate")
}

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if len(sub) == 0 {
			continue
		}
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
	}
	return false
}
