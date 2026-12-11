// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package workpool

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"sync"
	"time"
)

// Store 作业与日志持久化 seam。两个适配器：MemoryStore、GormStore。
type Store interface {
	// Save 新建作业；ID 冲突应返回错误。
	Save(ctx context.Context, job *Job) error
	// Update 按 ID 全量更新可变字段。
	Update(ctx context.Context, job *Job) error
	// CompareAndUpdate 仅当当前 status == expect 时更新；否则返回 (false, nil)。
	CompareAndUpdate(ctx context.Context, job *Job, expect Status) (updated bool, err error)
	// Get 按 ID 读取；不存在返回 ErrNotFound。
	Get(ctx context.Context, id string) (*Job, error)
	// ListByStatus 列出某池下指定状态的作业（恢复用）。
	ListByStatus(ctx context.Context, pool string, statuses ...Status) ([]*Job, error)
	// AppendLog 追加作业日志。
	AppendLog(ctx context.Context, log JobLog) error
	// ListLogs 按时间升序取最近 limit 条；limit<=0 表示全部。
	ListLogs(ctx context.Context, jobID string, limit int) ([]JobLog, error)
}

// ErrNotFound 作业不存在。
var ErrNotFound = errors.New("workpool: job not found")

// ErrDuplicate 作业 ID 已存在。
var ErrDuplicate = errors.New("workpool: duplicate job id")

// MemoryStore 进程内实现，适合测试与无持久化场景。
type MemoryStore struct {
	mu   sync.RWMutex
	jobs map[string]*Job
	logs map[string][]JobLog
	seq  uint64
}

// NewMemoryStore 创建空内存 Store。
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		jobs: make(map[string]*Job),
		logs: make(map[string][]JobLog),
	}
}

func (s *MemoryStore) Save(_ context.Context, job *Job) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.jobs[job.ID]; ok {
		return ErrDuplicate
	}
	cp := cloneJob(job)
	s.jobs[job.ID] = cp
	return nil
}

func (s *MemoryStore) Update(_ context.Context, job *Job) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.jobs[job.ID]; !ok {
		return ErrNotFound
	}
	s.jobs[job.ID] = cloneJob(job)
	return nil
}

func (s *MemoryStore) CompareAndUpdate(_ context.Context, job *Job, expect Status) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, ok := s.jobs[job.ID]
	if !ok {
		return false, ErrNotFound
	}
	if cur.Status != expect {
		return false, nil
	}
	s.jobs[job.ID] = cloneJob(job)
	return true, nil
}

func (s *MemoryStore) Get(_ context.Context, id string) (*Job, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	j, ok := s.jobs[id]
	if !ok {
		return nil, ErrNotFound
	}
	return cloneJob(j), nil
}

func (s *MemoryStore) ListByStatus(_ context.Context, pool string, statuses ...Status) ([]*Job, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	want := map[Status]struct{}{}
	for _, st := range statuses {
		want[st] = struct{}{}
	}
	out := make([]*Job, 0)
	for _, j := range s.jobs {
		if j.Pool != pool {
			continue
		}
		if _, ok := want[j.Status]; !ok {
			continue
		}
		out = append(out, cloneJob(j))
	}
	sort.Slice(out, func(i, k int) bool {
		if out[i].Priority != out[k].Priority {
			return out[i].Priority > out[k].Priority
		}
		return out[i].CreatedAt.Before(out[k].CreatedAt)
	})
	return out, nil
}

func (s *MemoryStore) AppendLog(_ context.Context, log JobLog) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seq++
	log.ID = s.seq
	if log.CreatedAt.IsZero() {
		log.CreatedAt = time.Now()
	}
	s.logs[log.JobID] = append(s.logs[log.JobID], log)
	return nil
}

func (s *MemoryStore) ListLogs(_ context.Context, jobID string, limit int) ([]JobLog, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	logs := s.logs[jobID]
	if limit > 0 && len(logs) > limit {
		logs = logs[len(logs)-limit:]
	}
	out := make([]JobLog, len(logs))
	copy(out, logs)
	return out, nil
}

func cloneJob(j *Job) *Job {
	if j == nil {
		return nil
	}
	cp := *j
	if j.Payload != nil {
		cp.Payload = append(json.RawMessage(nil), j.Payload...)
	}
	if j.Result != nil {
		cp.Result = append(json.RawMessage(nil), j.Result...)
	}
	if j.Meta != nil {
		cp.Meta = make(map[string]string, len(j.Meta))
		for k, v := range j.Meta {
			cp.Meta[k] = v
		}
	}
	if j.StartedAt != nil {
		t := *j.StartedAt
		cp.StartedAt = &t
	}
	if j.FinishedAt != nil {
		t := *j.FinishedAt
		cp.FinishedAt = &t
	}
	return &cp
}
