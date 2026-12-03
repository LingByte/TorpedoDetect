// Copyright (c) 2026 lingbyte. All rights reserved.

package workpool

import (
	"context"
	"errors"
	"time"
)

var (
	// ErrTaskNotFound is returned when a job id is unknown.
	ErrTaskNotFound = errors.New("workpool: task not found")
	// ErrTaskNotPausable is returned when pause is not valid for the current state.
	ErrTaskNotPausable = errors.New("workpool: task not pausable")
	// ErrTaskNotResumable is returned when resume is not valid for the current state.
	ErrTaskNotResumable = errors.New("workpool: task not resumable")
	// ErrTaskNotCancellable is returned when cancel is not valid for the current state.
	ErrTaskNotCancellable = errors.New("workpool: task not cancellable")
	// ErrWorkPaused is returned when the work pool is globally paused and admit rejects.
	ErrWorkPaused = errors.New("workpool: work pool paused")
	// ErrOverflowFull is returned when AdmitOverflow has no room.
	ErrOverflowFull = errors.New("workpool: overflow queue full")
	// ErrQueueFull is returned when AdmitReject finds the ready queue full.
	ErrQueueFull = errors.New("workpool: ready queue full")
	// ErrNotImplemented is used when no TaskHandler is configured.
	ErrNotImplemented = errors.New("workpool: not implemented")
)

// JobStatus is the lifecycle of a managed work item.
type JobStatus string

const (
	JobPending   JobStatus = "pending"   // accepted, not yet queued
	JobQueued    JobStatus = "queued"    // in ready queue waiting for a worker
	JobRunning   JobStatus = "running"   // executing
	JobPaused    JobStatus = "paused"    // held; will not be dispatched until Resume
	JobDone      JobStatus = "done"      // success terminal
	JobFailed    JobStatus = "failed"    // failure terminal
	JobCancelled JobStatus = "cancelled" // cancelled terminal
	JobRejected  JobStatus = "rejected"  // admission rejected (queue full / policy)
)

// Terminal reports whether the status will no longer change by the pool.
func (s JobStatus) Terminal() bool {
	switch s {
	case JobDone, JobFailed, JobCancelled, JobRejected:
		return true
	default:
		return false
	}
}

// Job is one unit of work accepted by the crawl / work pool.
type Job struct {
	ID       string
	Target   string // URL, keyword, or site-specific locator
	Priority int    // higher runs first
	Meta     map[string]string
	Status   JobStatus
	Attempts int
	MaxTries int // 0 = 1 attempt
	CreatedAt time.Time
	UpdatedAt time.Time
	StartedAt time.Time
	Finished  time.Time
	Err       string

	// seq is an internal FIFO tie-break assigned on submit (not persisted by callers).
	seq int64
}

// JobView is a query projection including queue position.
type JobView struct {
	Job
	Ahead int // how many ready jobs are ahead; 0 if next; -1 if not in ready queue
}

// LogLevel classifies a task execution log line.
type LogLevel string

const (
	LogInfo  LogLevel = "info"
	LogWarn  LogLevel = "warn"
	LogError LogLevel = "error"
	LogDebug LogLevel = "debug"
)

// TaskLog is one execution log line bound to a job.
type TaskLog struct {
	ID     string
	JobID  string
	Level  LogLevel
	Message string
	Fields map[string]string
	At     time.Time
}

// TaskLogger is handed to handlers for structured per-job logs.
type TaskLogger interface {
	Info(msg string, kv ...string)
	Warn(msg string, kv ...string)
	Error(msg string, kv ...string)
	Debug(msg string, kv ...string)
}

// TaskHandler executes one job inside the work pool.
type TaskHandler func(ctx context.Context, job *Job, log TaskLogger) error
