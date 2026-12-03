// Copyright (c) 2026 lingbyte. All rights reserved.

package workpool

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestPoolOptionsDefaults(t *testing.T) {
	o := PoolOptions{}.withDefaults()
	if o.Size != 1 || o.QueueSize != 1 {
		t.Fatalf("%+v", o)
	}
	o = PoolOptions{Size: 3}.withDefaults()
	if o.QueueSize != 3 {
		t.Fatalf("queue default to size: %+v", o)
	}
}

func TestPoolSubmitBeforeStart(t *testing.T) {
	p := NewPool(PoolOptions{Size: 1, QueueSize: 1})
	if err := p.Submit(func() {}); err != ErrPoolNotStarted {
		t.Fatalf("got %v", err)
	}
	if err := p.TrySubmit(func() {}); err != ErrPoolNotStarted {
		t.Fatalf("got %v", err)
	}
}

func TestPoolNilTask(t *testing.T) {
	p := NewPool(PoolOptions{Size: 1})
	p.Start()
	defer func() { _ = p.Stop(nil) }()
	if err := p.Submit(nil); err != nil {
		t.Fatal(err)
	}
	if err := p.TrySubmit(nil); err != nil {
		t.Fatal(err)
	}
}

func TestPoolSubmitAndRunning(t *testing.T) {
	var ran atomic.Int32
	gate := make(chan struct{})
	p := NewPool(PoolOptions{Size: 2, QueueSize: 4})
	p.Start()
	defer func() { _ = p.Stop(nil) }()

	for i := 0; i < 2; i++ {
		if err := p.Submit(func() {
			ran.Add(1)
			<-gate
		}); err != nil {
			t.Fatal(err)
		}
	}
	waitFor(t, func() bool { return p.Running() == 2 }, time.Second)
	if p.Stats().Running != 2 {
		t.Fatalf("stats=%+v", p.Stats())
	}
	close(gate)
	waitFor(t, func() bool { return ran.Load() == 2 && p.Running() == 0 }, time.Second)
}

func TestPoolTrySubmitFull(t *testing.T) {
	block := make(chan struct{})
	p := NewPool(PoolOptions{Size: 1, QueueSize: 1})
	p.Start()
	defer func() {
		close(block)
		_ = p.Stop(nil)
	}()

	if err := p.Submit(func() { <-block }); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return p.Running() == 1 }, time.Second)
	if err := p.TrySubmit(func() {}); err != nil {
		t.Fatal(err)
	}
	if err := p.TrySubmit(func() {}); err != ErrPoolFull {
		t.Fatalf("want ErrPoolFull, got %v", err)
	}
	if p.Waiting() != 1 || p.Cap() != 1 || p.Size() != 1 {
		t.Fatalf("waiting=%d cap=%d size=%d", p.Waiting(), p.Cap(), p.Size())
	}
}

func TestPoolSubmitWaitTimeout(t *testing.T) {
	block := make(chan struct{})
	p := NewPool(PoolOptions{Size: 1, QueueSize: 1})
	p.Start()
	defer func() {
		close(block)
		_ = p.Stop(nil)
	}()
	_ = p.Submit(func() { <-block })
	waitFor(t, func() bool { return p.Running() == 1 }, time.Second)
	_ = p.TrySubmit(func() {})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	if err := p.SubmitWait(ctx, func() {}); err != context.DeadlineExceeded {
		t.Fatalf("got %v", err)
	}
}

func TestPoolEnsureAndResize(t *testing.T) {
	p := NewPool(PoolOptions{Size: 1, QueueSize: 8})
	p.Start()
	defer func() { _ = p.Stop(nil) }()

	p.EnsureWorkers(1) // no-op
	p.EnsureWorkers(3)
	st := p.Stats()
	if st.Size != 3 || st.Alive < 3 {
		t.Fatalf("after ensure: %+v", st)
	}
	p.Resize(2)
	waitFor(t, func() bool { return p.Stats().Size == 2 }, time.Second)
	p.Resize(4)
	if p.Size() != 4 {
		t.Fatalf("size=%d", p.Size())
	}
	p.Resize(4) // no-op
}

func TestPoolPanicRecover(t *testing.T) {
	var saw atomic.Bool
	p := NewPool(PoolOptions{
		Size: 1, QueueSize: 1,
		PanicHandler: func(any) { saw.Store(true) },
	})
	p.Start()
	defer func() { _ = p.Stop(nil) }()

	if err := p.Submit(func() { panic("boom") }); err != nil {
		t.Fatal(err)
	}
	waitFor(t, saw.Load, time.Second)

	done := make(chan struct{})
	if err := p.Submit(func() { close(done) }); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("pool stuck after panic")
	}
}

func TestPoolPanicWithoutHandler(t *testing.T) {
	p := NewPool(PoolOptions{Size: 1, QueueSize: 1})
	p.Start()
	defer func() { _ = p.Stop(nil) }()
	done := make(chan struct{})
	_ = p.Submit(func() { panic("x") })
	_ = p.Submit(func() { close(done) })
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("should recover without handler")
	}
}

func TestPoolStopUnblocksSubmit(t *testing.T) {
	p := NewPool(PoolOptions{Size: 1, QueueSize: 1})
	p.Start()
	block := make(chan struct{})
	_ = p.Submit(func() { <-block })
	waitFor(t, func() bool { return p.Running() == 1 }, time.Second)
	_ = p.TrySubmit(func() {})

	var wg sync.WaitGroup
	wg.Add(1)
	var submitErr error
	go func() {
		defer wg.Done()
		submitErr = p.Submit(func() {})
	}()
	time.Sleep(30 * time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 80*time.Millisecond)
	defer cancel()
	_ = p.Stop(ctx)
	wg.Wait()
	if submitErr != ErrPoolClosed {
		t.Fatalf("want ErrPoolClosed, got %v", submitErr)
	}
	close(block)
	if err := p.Stop(nil); err != nil && err != context.DeadlineExceeded {
		// second stop is no-op
	}
	if err := p.Submit(func() {}); err != ErrPoolClosed {
		t.Fatalf("after stop: %v", err)
	}
}

func TestPoolNilReceiver(t *testing.T) {
	var p *Pool
	p.Start()
	_ = p.Stop(nil)
	p.EnsureWorkers(2)
	p.Resize(2)
	if p.Stats().Size != 0 || p.Size() != 0 {
		t.Fatal("nil pool should be zero")
	}
}

func TestPoolDoubleStart(t *testing.T) {
	p := NewPool(PoolOptions{Size: 1})
	p.Start()
	p.Start()
	defer func() { _ = p.Stop(nil) }()
	if p.Stats().Alive != 1 {
		t.Fatalf("alive=%d", p.Stats().Alive)
	}
}

func waitFor(t *testing.T, ok func() bool, d time.Duration) {
	t.Helper()
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if ok() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("condition not met in time")
}
