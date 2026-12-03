// Copyright (c) 2026 lingbyte. All rights reserved.

package crawler

import (
	"errors"
	"sync"

	"github.com/LingByte/TorpedoDetect/internal/service/crawler/workpool"
)

var (
	// ErrQueueFull is returned when the hard capacity is reached.
	ErrQueueFull = errors.New("crawler: job queue full")
	// ErrQueueClosed is returned after Close.
	ErrQueueClosed = errors.New("crawler: job queue closed")
)

// JobQueue is a bounded in-memory job queue (legacy helper; prefer workpool).
type JobQueue struct {
	ch     chan *workpool.Job
	mu     sync.Mutex
	closed bool
}

// NewJobQueue creates a queue with the given capacity.
func NewJobQueue(capacity int) *JobQueue {
	if capacity < 1 {
		capacity = 1
	}
	return &JobQueue{ch: make(chan *workpool.Job, capacity)}
}

// Enqueue adds a job. Returns ErrQueueFull when capacity is exhausted.
func (q *JobQueue) Enqueue(job *workpool.Job) error {
	if job == nil {
		return errors.New("crawler: nil job")
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed {
		return ErrQueueClosed
	}
	select {
	case q.ch <- job:
		return nil
	default:
		return ErrQueueFull
	}
}

// Chan exposes the receive channel for workers.
func (q *JobQueue) Chan() <-chan *workpool.Job { return q.ch }

// Len returns the current buffered length.
func (q *JobQueue) Len() int { return len(q.ch) }

// Cap returns the hard capacity.
func (q *JobQueue) Cap() int { return cap(q.ch) }

// Close prevents further enqueue and closes the channel once.
func (q *JobQueue) Close() {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed {
		return
	}
	q.closed = true
	close(q.ch)
}
