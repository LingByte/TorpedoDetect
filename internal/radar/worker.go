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

// ErrPoolClosed is returned when submitting after Stop.
var ErrPoolClosed = errors.New("扫描池已关闭")

// ErrPoolFull is returned when the hard queue capacity is reached.
var ErrPoolFull = errors.New("扫描队列已满，请稍后再试")

// scanJob is one watch scan execution owned by a ScanRun row.
type scanJob struct {
	runID   uint
	watchID uint
}

// WorkerPool is a bounded-worker, hard-capped queue for browser-backed scans.
// Workers pull FIFO. Capacity is QueueSize; Submit rejects when full.
type WorkerPool struct {
	workers  int
	capacity int // hard queue cap
	handle   func(ctx context.Context, job scanJob)

	mu       sync.Mutex
	cond     *sync.Cond
	queue    []scanJob
	closed   bool
	started  bool
	wg       sync.WaitGroup
	stopOnce sync.Once
}

// PoolOptions configures the scan worker pool.
type PoolOptions struct {
	Workers   int // concurrent scan workers (capped by session pool in practice)
	QueueSize int // hard queue capacity (0 = default 32)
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
	p := &WorkerPool{
		workers:  opt.Workers,
		capacity: opt.QueueSize,
		handle:   handle,
		queue:    make([]scanJob, 0, opt.QueueSize),
	}
	p.cond = sync.NewCond(&p.mu)
	return p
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
			zap.Int("queueCapacity", p.capacity),
		)
	}
}

func (p *WorkerPool) loop(workerID int) {
	defer p.wg.Done()
	for {
		job, ok := p.dequeue()
		if !ok {
			return
		}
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

// dequeue waits for a job or pool close. ok=false means worker should exit.
func (p *WorkerPool) dequeue() (scanJob, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for len(p.queue) == 0 && !p.closed {
		p.cond.Wait()
	}
	if len(p.queue) == 0 {
		return scanJob{}, false
	}
	job := p.queue[0]
	p.queue = p.queue[1:]
	return job, true
}

// Submit enqueues a job or returns ErrPoolFull when at capacity.
func (p *WorkerPool) Submit(job scanJob) error {
	if p == nil {
		return fmt.Errorf("scan worker pool not configured")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return ErrPoolClosed
	}
	if !p.started {
		return fmt.Errorf("scan worker pool not started")
	}
	if p.capacity > 0 && len(p.queue) >= p.capacity {
		return ErrPoolFull
	}
	p.queue = append(p.queue, job)
	p.cond.Signal()
	return nil
}

// Len returns the number of queued (not yet running) jobs.
func (p *WorkerPool) Len() int {
	if p == nil {
		return 0
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.queue)
}

// Cap returns the hard queue capacity.
func (p *WorkerPool) Cap() int {
	if p == nil {
		return 0
	}
	return p.capacity
}

// Workers returns configured worker count.
func (p *WorkerPool) Workers() int {
	if p == nil {
		return 0
	}
	return p.workers
}

// Stop wakes workers, drains remaining queued jobs, then waits for exit.
// ctx bounds how long to wait after close.
func (p *WorkerPool) Stop(ctx context.Context) error {
	if p == nil {
		return nil
	}
	p.stopOnce.Do(func() {
		p.mu.Lock()
		queued := len(p.queue)
		p.closed = true
		p.cond.Broadcast()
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
