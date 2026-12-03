// Copyright (c) 2026 lingbyte. All rights reserved.

package workpool

import (
	"context"
	"errors"
	"runtime/debug"
	"sync"
	"sync/atomic"
)

var (
	// ErrPoolClosed is returned when submitting after Stop.
	ErrPoolClosed = errors.New("workpool: goroutine pool closed")
	// ErrPoolFull is returned when the task queue is at capacity.
	ErrPoolFull = errors.New("workpool: goroutine pool full")
	// ErrPoolNotStarted is returned when submitting before Start.
	ErrPoolNotStarted = errors.New("workpool: goroutine pool not started")
)

// PoolOptions configures the goroutine pool.
type PoolOptions struct {
	Size         int                 // concurrent workers (default 1)
	QueueSize    int                 // pending task buffer (default = Size)
	PanicHandler func(recovered any) // optional; default recovers silently
}

func (o PoolOptions) withDefaults() PoolOptions {
	if o.Size < 1 {
		o.Size = 1
	}
	if o.QueueSize < 1 {
		o.QueueSize = o.Size
	}
	return o
}

// PoolStats is a point-in-time view of pool capacity and load.
type PoolStats struct {
	Size     int // target worker count
	Alive    int // live worker goroutines
	Running  int // tasks currently executing
	Waiting  int // tasks buffered in the queue
	Capacity int // hard queue capacity
	Started  bool
	Closed   bool
}

// Pool is a bounded goroutine pool: workers pull from a hard-capped task queue.
type Pool struct {
	panicHandler func(any)

	tasks    chan func()
	quit     chan struct{} // signal one worker to exit (shrink)
	closedCh chan struct{} // closed once when Stop begins

	mu      sync.Mutex
	size    int // target workers
	alive   int // running worker goroutines
	running int32
	started bool
	closed  bool
	wg      sync.WaitGroup
}

// NewPool builds a pool. Call Start before Submit.
func NewPool(opt PoolOptions) *Pool {
	opt = opt.withDefaults()
	return &Pool{
		panicHandler: opt.PanicHandler,
		tasks:        make(chan func(), opt.QueueSize),
		quit:         make(chan struct{}, 64),
		closedCh:     make(chan struct{}),
		size:         opt.Size,
	}
}

// Start launches Size worker goroutines. Safe to call once.
func (p *Pool) Start() {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.started || p.closed {
		return
	}
	p.started = true
	for i := 0; i < p.size; i++ {
		p.spawnLocked()
	}
}

func (p *Pool) spawnLocked() {
	p.alive++
	p.wg.Add(1)
	go p.loop()
}

func (p *Pool) loop() {
	defer p.wg.Done()
	for {
		select {
		case <-p.quit:
			p.mu.Lock()
			p.alive--
			p.mu.Unlock()
			return
		case <-p.closedCh:
			p.mu.Lock()
			p.alive--
			p.mu.Unlock()
			return
		case task := <-p.tasks:
			// Prefer exit if Stop raced a leftover enqueue.
			select {
			case <-p.closedCh:
				p.mu.Lock()
				p.alive--
				p.mu.Unlock()
				return
			default:
			}
			p.exec(task)
		}
	}
}

func (p *Pool) exec(task func()) {
	if task == nil {
		return
	}
	atomic.AddInt32(&p.running, 1)
	defer atomic.AddInt32(&p.running, -1)
	defer func() {
		if r := recover(); r != nil {
			if p.panicHandler != nil {
				p.panicHandler(r)
			} else {
				_ = debug.Stack()
			}
		}
	}()
	task()
}

func (p *Pool) guardSubmit() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return ErrPoolClosed
	}
	if !p.started {
		return ErrPoolNotStarted
	}
	return nil
}

func (p *Pool) acceptOrClosed() error {
	select {
	case <-p.closedCh:
		return ErrPoolClosed
	default:
		return nil
	}
}

// Submit enqueues a task, blocking until there is room or the pool is closed.
func (p *Pool) Submit(task func()) error {
	if task == nil {
		return nil
	}
	if err := p.guardSubmit(); err != nil {
		return err
	}
	select {
	case p.tasks <- task:
		return p.acceptOrClosed()
	case <-p.closedCh:
		return ErrPoolClosed
	}
}

// TrySubmit enqueues a task or returns ErrPoolFull immediately.
func (p *Pool) TrySubmit(task func()) error {
	if task == nil {
		return nil
	}
	if err := p.guardSubmit(); err != nil {
		return err
	}
	select {
	case p.tasks <- task:
		return p.acceptOrClosed()
	case <-p.closedCh:
		return ErrPoolClosed
	default:
		return ErrPoolFull
	}
}

// SubmitWait enqueues with a context deadline.
func (p *Pool) SubmitWait(ctx context.Context, task func()) error {
	if task == nil {
		return nil
	}
	if err := p.guardSubmit(); err != nil {
		return err
	}
	select {
	case p.tasks <- task:
		return p.acceptOrClosed()
	case <-ctx.Done():
		return ctx.Err()
	case <-p.closedCh:
		return ErrPoolClosed
	}
}

// EnsureWorkers grows the pool up to n (never shrinks). Safe after Start.
func (p *Pool) EnsureWorkers(n int) {
	if p == nil || n < 1 {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.started || p.closed {
		return
	}
	if n <= p.size {
		return
	}
	extra := n - p.size
	p.size = n
	for i := 0; i < extra; i++ {
		p.spawnLocked()
	}
}

// Resize sets the target worker count. Grows immediately; shrinks via quit signals.
func (p *Pool) Resize(n int) {
	if p == nil || n < 1 {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.started || p.closed {
		return
	}
	if n == p.size {
		return
	}
	if n > p.size {
		extra := n - p.size
		p.size = n
		for i := 0; i < extra; i++ {
			p.spawnLocked()
		}
		return
	}
	drop := p.size - n
	p.size = n
	for i := 0; i < drop; i++ {
		select {
		case p.quit <- struct{}{}:
		default:
		}
	}
}

// Stats returns capacity and load.
func (p *Pool) Stats() PoolStats {
	if p == nil {
		return PoolStats{}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return PoolStats{
		Size:     p.size,
		Alive:    p.alive,
		Running:  int(atomic.LoadInt32(&p.running)),
		Waiting:  len(p.tasks),
		Capacity: cap(p.tasks),
		Started:  p.started,
		Closed:   p.closed,
	}
}

// Running returns tasks currently executing.
func (p *Pool) Running() int { return int(atomic.LoadInt32(&p.running)) }

// Waiting returns buffered (not yet running) tasks.
func (p *Pool) Waiting() int { return len(p.tasks) }

// Cap returns the hard task queue capacity.
func (p *Pool) Cap() int { return cap(p.tasks) }

// Size returns the target worker count.
func (p *Pool) Size() int {
	if p == nil {
		return 0
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.size
}

// Stop rejects new submits, drops queued tasks, and waits for workers up to
// ctx (nil ctx waits forever). The task channel is never closed so concurrent
// Submit cannot race a channel close.
func (p *Pool) Stop(ctx context.Context) error {
	if p == nil {
		return nil
	}
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return nil
	}
	p.closed = true
	close(p.closedCh)
drain:
	for {
		select {
		case <-p.tasks:
		default:
			break drain
		}
	}
	alive := p.alive
	p.mu.Unlock()

	// Nudge idle workers that may be blocked on tasks receive.
	for i := 0; i < alive; i++ {
		select {
		case p.quit <- struct{}{}:
		default:
		}
	}

	done := make(chan struct{})
	go func() {
		p.wg.Wait()
		close(done)
	}()
	if ctx == nil {
		<-done
		return nil
	}
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
