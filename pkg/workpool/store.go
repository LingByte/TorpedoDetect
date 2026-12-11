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

// ListQuery 作业列表 / 计数筛选。空字段表示不限。
type ListQuery struct {
	Pool     string
	Kind     string
	Statuses []Status
	Limit    int // <=0 不限制
	Offset   int // <0 当 0
}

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
	// List 按条件列出作业（priority DESC, created_at ASC）。
	List(ctx context.Context, q ListQuery) ([]*Job, error)
	// Count 按条件计数（忽略 Limit/Offset）。
	Count(ctx context.Context, q ListQuery) (int64, error)
	// ListByStatus 列出某池下指定状态的作业（恢复用）；等价于 List(ListQuery{Pool, Statuses})。
	ListByStatus(ctx context.Context, pool string, statuses ...Status) ([]*Job, error)
	// Delete 删除作业及其日志；不存在返回 ErrNotFound。
	Delete(ctx context.Context, id string) error
	// DeleteByStatus 删除某池下指定状态的作业及其日志，返回删除作业数。
	DeleteByStatus(ctx context.Context, pool string, statuses ...Status) (int64, error)
	// AppendLog 追加作业日志。
	AppendLog(ctx context.Context, log JobLog) error
	// ListLogs 按时间升序取最近 limit 条；limit<=0 表示全部。
	ListLogs(ctx context.Context, jobID string, limit int) ([]JobLog, error)
	// DeleteLogs 删除某作业全部日志。
	DeleteLogs(ctx context.Context, jobID string) error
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

func (s *MemoryStore) List(_ context.Context, q ListQuery) ([]*Job, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := s.filterJobsLocked(q)
	sortJobs(out)
	offset := q.Offset
	if offset < 0 {
		offset = 0
	}
	if offset >= len(out) {
		return []*Job{}, nil
	}
	out = out[offset:]
	if q.Limit > 0 && len(out) > q.Limit {
		out = out[:q.Limit]
	}
	return out, nil
}

func (s *MemoryStore) Count(_ context.Context, q ListQuery) (int64, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return int64(len(s.filterJobsLocked(q))), nil
}

func (s *MemoryStore) ListByStatus(ctx context.Context, pool string, statuses ...Status) ([]*Job, error) {
	return s.List(ctx, ListQuery{Pool: pool, Statuses: statuses})
}

func (s *MemoryStore) Delete(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.jobs[id]; !ok {
		return ErrNotFound
	}
	delete(s.jobs, id)
	delete(s.logs, id)
	return nil
}

func (s *MemoryStore) DeleteByStatus(_ context.Context, pool string, statuses ...Status) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	want := statusSet(statuses)
	var n int64
	for id, j := range s.jobs {
		if pool != "" && j.Pool != pool {
			continue
		}
		if len(want) > 0 {
			if _, ok := want[j.Status]; !ok {
				continue
			}
		}
		delete(s.jobs, id)
		delete(s.logs, id)
		n++
	}
	return n, nil
}

func (s *MemoryStore) filterJobsLocked(q ListQuery) []*Job {
	want := statusSet(q.Statuses)
	out := make([]*Job, 0)
	for _, j := range s.jobs {
		if q.Pool != "" && j.Pool != q.Pool {
			continue
		}
		if q.Kind != "" && j.Kind != q.Kind {
			continue
		}
		if len(want) > 0 {
			if _, ok := want[j.Status]; !ok {
				continue
			}
		}
		out = append(out, cloneJob(j))
	}
	return out
}

func statusSet(statuses []Status) map[Status]struct{} {
	want := map[Status]struct{}{}
	for _, st := range statuses {
		want[st] = struct{}{}
	}
	return want
}

func sortJobs(out []*Job) {
	sort.Slice(out, func(i, k int) bool {
		if out[i].Priority != out[k].Priority {
			return out[i].Priority > out[k].Priority
		}
		return out[i].CreatedAt.Before(out[k].CreatedAt)
	})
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

func (s *MemoryStore) DeleteLogs(_ context.Context, jobID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.logs, jobID)
	return nil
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
