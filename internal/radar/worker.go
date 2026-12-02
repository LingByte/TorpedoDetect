// Copyright (c) 2026 lingbyte. All rights reserved.

package radar

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/LingByte/TorpedoDetect/pkg/common/logger"
	"go.uber.org/zap"
)

var (
	// ErrQueueFull is returned when the scan job queue is at capacity.
	ErrQueueFull = errors.New("扫描队列已满，请稍后再试")
	// ErrPoolClosed is returned when submitting after Stop.
	ErrPoolClosed = errors.New("扫描池已关闭")
)

// scanJob is one watch scan execution owned by a ScanRun row.
type scanJob struct {
	runID   uint
	watchID uint
}

// WorkerPool is a bounded goroutine pool for browser-backed scan jobs.
// Goofish uses one chromedp session (serialized), so workers default to 1;
// the queue provides backpressure instead of unbounded go func() per request.
type WorkerPool struct {
	workers   int
	queueSize int
	jobs      chan scanJob
	handle    func(ctx context.Context, job scanJob)

	mu      sync.Mutex
	closed  bool
	started bool
	wg      sync.WaitGroup
	stopOnce sync.Once
}

// PoolOptions configures the scan worker pool.
type PoolOptions struct {
	Workers   int // concurrent scan workers (1 recommended for single browser profile)
	QueueSize int // buffered job capacity
}

func normalizePoolOptions(opt PoolOptions) PoolOptions {
	if opt.Workers < 1 {
		opt.Workers = 1
	}
	if opt.QueueSize < 1 {
		opt.QueueSize = 32
	}
	return opt
}

// newWorkerPool builds a pool; call Start before Submit.
func newWorkerPool(opt PoolOptions, handle func(ctx context.Context, job scanJob)) *WorkerPool {
	opt = normalizePoolOptions(opt)
	return &WorkerPool{
		workers:   opt.Workers,
		queueSize: opt.QueueSize,
		jobs:      make(chan scanJob, opt.QueueSize),
		handle:    handle,
	}
}

// Start launches worker goroutines. Safe to call once.
func (p *WorkerPool) Start() {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.started || p.closed {
		return
	}
	p.started = true
	for i := 0; i < p.workers; i++ {
		id := i + 1
		p.wg.Add(1)
		go p.loop(id)
	}
	if logger.Lg != nil {
		logger.Lg.Info("radar scan worker pool started",
			zap.Int("workers", p.workers),
			zap.Int("queueSize", p.queueSize),
		)
	}
}

func (p *WorkerPool) loop(workerID int) {
	defer p.wg.Done()
	for job := range p.jobs {
		if logger.Lg != nil {
			logger.Lg.Debug("radar scan worker picked job",
				zap.Int("worker", workerID),
				zap.Uint("runId", job.runID),
				zap.Uint("watchId", job.watchID),
			)
		}
		jobCtx, cancel := context.WithTimeout(context.Background(), 12*time.Minute)
		func() {
			defer cancel()
			defer func() {
				if r := recover(); r != nil {
					if logger.Lg != nil {
						logger.Lg.Error("radar scan worker panic",
							zap.Int("worker", workerID),
							zap.Uint("runId", job.runID),
							zap.Any("panic", r),
						)
					}
				}
			}()
			if p.handle != nil {
				p.handle(jobCtx, job)
			}
		}()
	}
}

// Submit enqueues a job. Non-blocking: returns ErrQueueFull when the buffer is full.
func (p *WorkerPool) Submit(job scanJob) error {
	if p == nil {
		return fmt.Errorf("scan worker pool not configured")
	}
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return ErrPoolClosed
	}
	if !p.started {
		p.mu.Unlock()
		return fmt.Errorf("scan worker pool not started")
	}
	p.mu.Unlock()

	select {
	case p.jobs <- job:
		return nil
	default:
		return ErrQueueFull
	}
}

// Len returns the number of queued (not yet running) jobs.
func (p *WorkerPool) Len() int {
	if p == nil {
		return 0
	}
	return len(p.jobs)
}

// Cap returns the job queue capacity.
func (p *WorkerPool) Cap() int {
	if p == nil {
		return 0
	}
	return cap(p.jobs)
}

// Workers returns configured worker count.
func (p *WorkerPool) Workers() int {
	if p == nil {
		return 0
	}
	return p.workers
}

// Stop closes the queue, drains remaining jobs, then waits for workers.
// ctx bounds how long to wait after close.
func (p *WorkerPool) Stop(ctx context.Context) error {
	if p == nil {
		return nil
	}
	p.stopOnce.Do(func() {
		p.mu.Lock()
		queued := 0
		if p.jobs != nil {
			queued = len(p.jobs)
		}
		p.closed = true
		if p.jobs != nil {
			close(p.jobs)
		}
		p.mu.Unlock()
		if logger.Lg != nil {
			logger.Lg.Info("radar scan worker pool stopping", zap.Int("queued", queued))
		}
	})

	done := make(chan struct{})
	go func() {
		p.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
		if logger.Lg != nil {
			logger.Lg.Info("radar scan worker pool stopped")
		}
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
