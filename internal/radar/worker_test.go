// Copyright (c) 2026 lingbyte. All rights reserved.

package radar

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestWorkerPoolSerialExecution(t *testing.T) {
	var running atomic.Int32
	var maxRunning atomic.Int32
	var wg sync.WaitGroup

	p := newWorkerPool(PoolOptions{Workers: 1, QueueSize: 8}, func(ctx context.Context, job scanJob) {
		cur := running.Add(1)
		for {
			prev := maxRunning.Load()
			if cur <= prev || maxRunning.CompareAndSwap(prev, cur) {
				break
			}
		}
		time.Sleep(25 * time.Millisecond)
		running.Add(-1)
		wg.Done()
	})
	p.Start()
	t.Cleanup(func() { _ = p.Stop(context.Background()) })

	const n = 4
	wg.Add(n)
	for i := 1; i <= n; i++ {
		if err := p.Submit(scanJob{runID: uint(i), watchID: uint(i)}); err != nil {
			t.Fatalf("submit %d: %v", i, err)
		}
	}
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for jobs")
	}
	if got := maxRunning.Load(); got != 1 {
		t.Fatalf("expected max concurrent=1, got %d", got)
	}
}

func TestWorkerPoolQueuesWhenBusy(t *testing.T) {
	block := make(chan struct{})
	var startedOnce sync.Once
	started := make(chan struct{})
	var ran atomic.Int32

	p := newWorkerPool(PoolOptions{Workers: 1, QueueSize: 1}, func(ctx context.Context, job scanJob) {
		startedOnce.Do(func() { close(started) })
		<-block
		ran.Add(1)
	})
	p.Start()
	t.Cleanup(func() {
		close(block)
		_ = p.Stop(context.Background())
	})

	if err := p.Submit(scanJob{runID: 1}); err != nil {
		t.Fatalf("first submit: %v", err)
	}
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("worker did not start")
	}
	// Hard capacity is 1; one more may queue, then reject.
	if err := p.Submit(scanJob{runID: 2}); err != nil {
		t.Fatalf("second submit: %v", err)
	}
	if err := p.Submit(scanJob{runID: 3}); err != ErrPoolFull {
		t.Fatalf("expected ErrPoolFull, got %v", err)
	}
	if got := p.Len(); got != 1 {
		t.Fatalf("expected queued depth 1, got %d", got)
	}
}

func TestWorkerPoolRejectsAfterStop(t *testing.T) {
	p := newWorkerPool(PoolOptions{Workers: 1, QueueSize: 2}, func(ctx context.Context, job scanJob) {})
	p.Start()
	if err := p.Stop(context.Background()); err != nil {
		t.Fatalf("stop: %v", err)
	}
	if err := p.Submit(scanJob{runID: 1}); err != ErrPoolClosed {
		t.Fatalf("expected ErrPoolClosed, got %v", err)
	}
}
