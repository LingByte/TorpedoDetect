// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package workpool

import (
	"context"
	"encoding/json"
	"time"
)

// Status 作业生命周期状态。
type Status string

const (
	StatusPending   Status = "pending"
	StatusRunning   Status = "running"
	StatusSucceeded Status = "succeeded"
	StatusFailed    Status = "failed"
	StatusDead      Status = "dead"
	StatusCancelled Status = "cancelled"
)

// Terminal 是否终态（不再入队）。
func (s Status) Terminal() bool {
	switch s {
	case StatusSucceeded, StatusDead, StatusCancelled:
		return true
	default:
		return false
	}
}

// Resumable 启动时可重新入队的状态。
func (s Status) Resumable() bool {
	return s == StatusPending || s == StatusRunning || s == StatusFailed
}

// Job 持久化作业记录（调用方只读；写入由池内部完成）。
type Job struct {
	ID          string          `json:"id"`
	Pool        string          `json:"pool"`
	Kind        string          `json:"kind"`
	Payload     json.RawMessage `json:"payload,omitempty"`
	Status      Status          `json:"status"`
	Attempts    int             `json:"attempts"`
	MaxAttempts int             `json:"maxAttempts"`
	Priority    int             `json:"priority"` // 越大越先跑
	LastError   string          `json:"lastError,omitempty"`
	Result      json.RawMessage `json:"result,omitempty"`
	ScheduledAt time.Time       `json:"scheduledAt"` // 到点才可执行（退避）
	StartedAt   *time.Time      `json:"startedAt,omitempty"`
	FinishedAt  *time.Time      `json:"finishedAt,omitempty"`
	CreatedAt   time.Time       `json:"createdAt"`
	UpdatedAt   time.Time       `json:"updatedAt"`
	Meta        map[string]string `json:"meta,omitempty"`
}

// JobLog 单条作业日志（结构化，可落库）。
type JobLog struct {
	ID        uint64    `json:"id,omitempty"`
	JobID     string    `json:"jobId"`
	Pool      string    `json:"pool"`
	Level     string    `json:"level"` // info|warn|error|debug
	Message   string    `json:"message"`
	Fields    string    `json:"fields,omitempty"` // JSON object
	CreatedAt time.Time `json:"createdAt"`
}

// SubmitRequest 提交作业入参。
type SubmitRequest struct {
	Kind        string
	Payload     any               // 会 JSON marshal；已是 []byte/json.RawMessage 则原样存
	Priority    int
	MaxAttempts int               // 0 → 用 Config.DefaultMaxAttempts
	Meta        map[string]string
	RunAt       time.Time         // 零值 → 立即
	ID          string            // 可选；空则自动生成
}

// Handler 处理某 Kind 的作业。通过 [JobContext] 写进度日志 / 结果。
type Handler func(ctx JobContext) error

// JobContext 交给 Handler 的执行上下文。
type JobContext interface {
	context.Context
	Job() Job
	// Log 追加作业日志（同时打到 zap）。
	Log(level, msg string, fields ...zapField)
	Infof(format string, args ...any)
	Warnf(format string, args ...any)
	Errorf(format string, args ...any)
	// SetResult 成功结束前写入结果（JSON）。
	SetResult(v any) error
	Attempt() int
}

// Stats 池运行时快照。
type Stats struct {
	Name       string         `json:"name"`
	Workers    int            `json:"workers"`
	QueueLen   int            `json:"queueLen"`
	QueueCap   int            `json:"queueCap"`
	SpillLen   int            `json:"spillLen"` // reject 策略下等待 admit 的数量
	Overflow   OverflowPolicy `json:"overflow"`
	Running    int64          `json:"running"`
	Submitted  int64          `json:"submitted"`
	Succeeded  int64          `json:"succeeded"`
	Failed     int64          `json:"failed"`
	Dead       int64          `json:"dead"`
	Cancelled  int64          `json:"cancelled"`
	Resumed    int64          `json:"resumed"`
	Rejected  int64          `json:"rejected"` // 累计满队进 spill 次数
	Started   bool           `json:"started"`
	Unusable  bool           `json:"unusable"` // 非干净 Stop 后为 true
}

// EventType 池级事件（供外部订阅/指标）。
type EventType string

const (
	EventSubmitted EventType = "submitted"
	EventStarted   EventType = "started"
	EventSucceeded EventType = "succeeded"
	EventFailed    EventType = "failed"
	EventRetry     EventType = "retry"
	EventDead      EventType = "dead"
	EventCancelled EventType = "cancelled"
	EventResumed   EventType = "resumed"
	EventQueueFull EventType = "queue_full"
)

// Event 池级事件载荷。
type Event struct {
	Type      EventType
	Job       Job
	Err       error
	Timestamp time.Time
}

// EventHandler 可选事件回调（同步、勿阻塞）。
type EventHandler func(Event)

// zapField 轻量字段，避免 Handler 直接依赖 zap 类型铺开。
type zapField struct {
	Key   string
	Value any
}

// F 构造日志字段。
func F(key string, value any) zapField { return zapField{Key: key, Value: value} }
