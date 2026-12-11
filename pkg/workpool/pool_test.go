// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package workpool_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/LingByte/TorpedoDetect/pkg/workpool"
)

func TestSubmitSucceedsAndPersistsLogs(t *testing.T) {
	store := workpool.NewMemoryStore()
	var events []workpool.EventType

	pool, err := workpool.New(workpool.Config{
		Name:    "test",
		Workers: 2,
		Store:   store,
		Handlers: map[string]workpool.Handler{
			"echo": func(ctx workpool.JobContext) error {
				ctx.Infof("hello %s", "world")
				ctx.Log("info", "done", workpool.F("n", 1))
				return ctx.SetResult(map[string]string{"ok": "1"})
			},
		},
		OnEvent: func(e workpool.Event) {
			events = append(events, e.Type)
		},
		RetryBase: 10 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := pool.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = pool.Stop(context.Background()) }()

	id, err := pool.Submit(ctx, workpool.SubmitRequest{
		Kind:    "echo",
		Payload: map[string]string{"a": "b"},
	})
	if err != nil {
		t.Fatal(err)
	}

	job := waitStatus(t, pool, id, workpool.StatusSucceeded, 3*time.Second)
	if job.Result == nil {
		t.Fatal("expected result")
	}
	var res map[string]string
	if err := json.Unmarshal(job.Result, &res); err != nil {
		t.Fatal(err)
	}
	if res["ok"] != "1" {
		t.Fatalf("result=%v", res)
	}

	logs, err := pool.Logs(ctx, id, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(logs) < 2 {
		t.Fatalf("expected >=2 logs, got %d", len(logs))
	}
	if pool.Stats().Succeeded < 1 {
		t.Fatalf("stats=%+v", pool.Stats())
	}
}

func TestRetryThenDead(t *testing.T) {
	store := workpool.NewMemoryStore()
	var calls atomic.Int32

	pool, err := workpool.New(workpool.Config{
		Name:               "retry",
		Workers:            1,
		Store:              store,
		DefaultMaxAttempts: 3,
		RetryBase:          5 * time.Millisecond,
		RetryMax:           20 * time.Millisecond,
		Handlers: map[string]workpool.Handler{
			"fail": func(ctx workpool.JobContext) error {
				calls.Add(1)
				return errors.New("boom")
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := pool.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = pool.Stop(context.Background()) }()

	id, err := pool.Submit(ctx, workpool.SubmitRequest{Kind: "fail"})
	if err != nil {
		t.Fatal(err)
	}

	job := waitStatus(t, pool, id, workpool.StatusDead, 3*time.Second)
	if job.Attempts != 3 {
		t.Fatalf("attempts=%d", job.Attempts)
	}
	if calls.Load() != 3 {
		t.Fatalf("calls=%d", calls.Load())
	}
}

func TestResumeAfterCrash(t *testing.T) {
	store := workpool.NewMemoryStore()
	now := time.Now()

	running := &workpool.Job{
		ID: "j-running", Pool: "resume", Kind: "work",
		Status: workpool.StatusRunning, Attempts: 1, MaxAttempts: 3,
		ScheduledAt: now, CreatedAt: now, UpdatedAt: now,
	}
	pending := &workpool.Job{
		ID: "j-pending", Pool: "resume", Kind: "work",
		Status: workpool.StatusPending, Attempts: 0, MaxAttempts: 3,
		ScheduledAt: now, CreatedAt: now, UpdatedAt: now,
	}
	_ = store.Save(context.Background(), running)
	_ = store.Save(context.Background(), pending)

	var done atomic.Int32
	pool, err := workpool.New(workpool.Config{
		Name:    "resume",
		Workers: 2,
		Store:   store,
		Handlers: map[string]workpool.Handler{
			"work": func(ctx workpool.JobContext) error {
				done.Add(1)
				return nil
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := pool.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = pool.Stop(context.Background()) }()

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if done.Load() >= 2 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if done.Load() < 2 {
		t.Fatalf("expected 2 resumed jobs, got %d; stats=%+v", done.Load(), pool.Stats())
	}
}

func TestCancel(t *testing.T) {
	store := workpool.NewMemoryStore()
	block := make(chan struct{})

	pool, err := workpool.New(workpool.Config{
		Name:    "cancel",
		Workers: 1,
		Store:   store,
		Handlers: map[string]workpool.Handler{
			"slow": func(ctx workpool.JobContext) error {
				select {
				case <-block:
					return nil
				case <-ctx.Done():
					return ctx.Err()
				}
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := pool.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer func() {
		close(block)
		_ = pool.Stop(context.Background())
	}()

	id, err := pool.Submit(ctx, workpool.SubmitRequest{
		Kind:  "slow",
		RunAt: time.Now().Add(time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := pool.Cancel(ctx, id); err != nil {
		t.Fatal(err)
	}
	job, err := pool.Get(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if job.Status != workpool.StatusCancelled {
		t.Fatalf("status=%s", job.Status)
	}
}

func TestOverflowRejectAndPosition(t *testing.T) {
	gate := make(chan struct{})
	pool, err := workpool.New(workpool.Config{
		Name:      "ov",
		Workers:   1,
		QueueSize: 1,
		Overflow:  workpool.OverflowReject,
		Store:     workpool.NewMemoryStore(),
		Handlers: map[string]workpool.Handler{
			"hold": func(ctx workpool.JobContext) error {
				<-gate
				return nil
			},
		},
		ResumeOnStart: boolPtr(false),
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := pool.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer func() {
		close(gate)
		_ = pool.Stop(context.Background())
	}()

	id1, err := pool.Submit(ctx, workpool.SubmitRequest{Kind: "hold", ID: "j1"})
	if err != nil {
		t.Fatal(err)
	}
	// 等 j1 进入 running，队列腾空后再填满
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		j, _ := pool.Get(ctx, id1)
		if j != nil && j.Status == workpool.StatusRunning {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}

	id2, err := pool.Submit(ctx, workpool.SubmitRequest{Kind: "hold", ID: "j2"})
	if err != nil {
		t.Fatal(err)
	}
	id3, err := pool.Submit(ctx, workpool.SubmitRequest{Kind: "hold", ID: "j3"})
	if err != nil {
		t.Fatalf("default submit must not fail on full queue, got %v", err)
	}
	if id3 == "" {
		t.Fatal("id should be returned even when full")
	}

	pos2, err := pool.Position(ctx, id2)
	if err != nil || !pos2.InQueue || pos2.Ahead != 0 {
		t.Fatalf("pos2=%+v err=%v", pos2, err)
	}
	pos3, err := pool.Position(ctx, id3)
	if err != nil || !pos3.WaitingAdmit || pos3.Ahead < 1 {
		t.Fatalf("pos3=%+v err=%v", pos3, err)
	}
	if len(pool.ListWaitingAdmit()) < 1 {
		t.Fatal("expected spill list")
	}
	if pool.Stats().Rejected < 1 || pool.Stats().SpillLen < 1 {
		t.Fatalf("stats=%+v", pool.Stats())
	}

	// 放行后 spill 应被 admit 并完成
	gate <- struct{}{} // finish j1
	gate <- struct{}{} // finish j2
	gate <- struct{}{} // finish j3
	_ = waitStatus(t, pool, id3, workpool.StatusSucceeded, 3*time.Second)
	_ = id1
}

func TestOverflowBlock(t *testing.T) {
	gate := make(chan struct{})
	pool, err := workpool.New(workpool.Config{
		Name:      "block",
		Workers:   1,
		QueueSize: 1,
		Overflow:  workpool.OverflowBlock,
		Store:     workpool.NewMemoryStore(),
		Handlers: map[string]workpool.Handler{
			"hold": func(ctx workpool.JobContext) error {
				<-gate
				return nil
			},
		},
		ResumeOnStart: boolPtr(false),
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := pool.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer func() {
		close(gate)
		_ = pool.Stop(context.Background())
	}()

	_, _ = pool.Submit(ctx, workpool.SubmitRequest{Kind: "hold", ID: "b1"})
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		j, _ := pool.Get(ctx, "b1")
		if j != nil && j.Status == workpool.StatusRunning {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	_, _ = pool.Submit(ctx, workpool.SubmitRequest{Kind: "hold", ID: "b2"}) // fills queue

	submitted := make(chan error, 1)
	go func() {
		_, err := pool.Submit(ctx, workpool.SubmitRequest{Kind: "hold", ID: "b3"})
		submitted <- err
	}()

	select {
	case <-submitted:
		t.Fatal("block submit should still be waiting")
	case <-time.After(50 * time.Millisecond):
	}

	gate <- struct{}{} // free worker → pop b2 → room for b3
	select {
	case err := <-submitted:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("blocked submit did not complete")
	}
}

func TestWaitAndPriority(t *testing.T) {
	gate := make(chan struct{})

	pool, err := workpool.New(workpool.Config{
		Name:      "prio",
		Workers:   1,
		QueueSize: 8,
		Store:     workpool.NewMemoryStore(),
		Handlers: map[string]workpool.Handler{
			"job": func(ctx workpool.JobContext) error {
				<-gate
				return nil
			},
		},
		ResumeOnStart: boolPtr(false),
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := pool.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer func() {
		close(gate)
		_ = pool.Stop(context.Background())
	}()

	_, _ = pool.Submit(ctx, workpool.SubmitRequest{Kind: "job", ID: "holder", Priority: 0})
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		j, _ := pool.Get(ctx, "holder")
		if j != nil && j.Status == workpool.StatusRunning {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}

	_, _ = pool.Submit(ctx, workpool.SubmitRequest{Kind: "job", ID: "low", Priority: 1})
	_, _ = pool.Submit(ctx, workpool.SubmitRequest{Kind: "job", ID: "high", Priority: 100})

	queued := pool.ListQueued()
	hi, lo := -1, -1
	for _, e := range queued {
		if e.ID == "high" {
			hi = e.Index
		}
		if e.ID == "low" {
			lo = e.Index
		}
	}
	if hi < 0 || lo < 0 || hi >= lo {
		t.Fatalf("want high before low, queue=%+v", queued)
	}

	// 放行 holder + low + high
	gate <- struct{}{}
	gate <- struct{}{}
	gate <- struct{}{}
	job, err := pool.Wait(ctx, "high")
	if err != nil || job.Status != workpool.StatusSucceeded {
		t.Fatalf("%+v %v", job, err)
	}
}

func TestSubmitBatchAndRegister(t *testing.T) {
	pool, err := workpool.New(workpool.Config{
		Name:          "batch",
		Workers:       2,
		Store:         workpool.NewMemoryStore(),
		ResumeOnStart: boolPtr(false),
		Handlers:      map[string]workpool.Handler{},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := pool.Register("x", func(ctx workpool.JobContext) error { return nil }); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := pool.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = pool.Stop(context.Background()) }()

	ids, err := pool.SubmitBatch(ctx, []workpool.SubmitRequest{
		{Kind: "x", ID: "b1"},
		{Kind: "x", ID: "b2"},
	})
	if err != nil || len(ids) != 2 {
		t.Fatalf("%v %v", ids, err)
	}
	_ = waitStatus(t, pool, "b1", workpool.StatusSucceeded, 2*time.Second)
	_ = waitStatus(t, pool, "b2", workpool.StatusSucceeded, 2*time.Second)
}

func TestDoubleStartAndUnknownKind(t *testing.T) {
	pool, err := workpool.New(workpool.Config{
		Name:     "dup",
		Handlers: map[string]workpool.Handler{"ok": func(workpool.JobContext) error { return nil }},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := pool.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = pool.Stop(context.Background()) }()
	if err := pool.Start(ctx); !errors.Is(err, workpool.ErrAlreadyStarted) {
		t.Fatalf("%v", err)
	}
	_, err = pool.Submit(ctx, workpool.SubmitRequest{Kind: "nope"})
	if !errors.Is(err, workpool.ErrUnknownKind) {
		t.Fatalf("%v", err)
	}
}

func TestPersistWithoutStartThenRun(t *testing.T) {
	store := workpool.NewMemoryStore()
	pool, err := workpool.New(workpool.Config{
		Name:          "full",
		Workers:       1,
		Store:         store,
		ResumeOnStart: boolPtr(false),
		Handlers: map[string]workpool.Handler{
			"x": func(ctx workpool.JobContext) error { return nil },
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	id, err := pool.Submit(context.Background(), workpool.SubmitRequest{Kind: "x", ID: "early"})
	if err != nil {
		t.Fatal(err)
	}
	if pool.ListQueued()[0].ID != "early" {
		t.Fatalf("expected in-memory queue before Start: %+v", pool.ListQueued())
	}
	if err := pool.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = pool.Stop(context.Background()) }()
	_ = waitStatus(t, pool, id, workpool.StatusSucceeded, 2*time.Second)
}

func TestStrictBackpressureAndStrictSubmit(t *testing.T) {
	gate := make(chan struct{})
	pool, err := workpool.New(workpool.Config{
		Name:               "strict",
		Workers:            1,
		QueueSize:          1,
		StrictBackpressure: true,
		StrictSubmit:       true,
		Store:              workpool.NewMemoryStore(),
		Handlers: map[string]workpool.Handler{
			"hold": func(ctx workpool.JobContext) error {
				<-gate
				return nil
			},
		},
		ResumeOnStart: boolPtr(false),
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = pool.Submit(context.Background(), workpool.SubmitRequest{Kind: "hold"})
	if !errors.Is(err, workpool.ErrNotStarted) {
		t.Fatalf("want ErrNotStarted, got %v", err)
	}
	ctx := context.Background()
	if err := pool.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer func() {
		close(gate)
		_ = pool.Stop(context.Background())
	}()

	_, _ = pool.Submit(ctx, workpool.SubmitRequest{Kind: "hold", ID: "s1"})
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		j, _ := pool.Get(ctx, "s1")
		if j != nil && j.Status == workpool.StatusRunning {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	_, _ = pool.Submit(ctx, workpool.SubmitRequest{Kind: "hold", ID: "s2"})
	var last error
	for i := 0; i < 5; i++ {
		_, last = pool.Submit(ctx, workpool.SubmitRequest{Kind: "hold", ID: fmt.Sprintf("sx-%d", i)})
		if errors.Is(last, workpool.ErrQueueFull) {
			break
		}
	}
	if !errors.Is(last, workpool.ErrQueueFull) {
		t.Fatalf("expected ErrQueueFull under StrictBackpressure, last=%v stats=%+v", last, pool.Stats())
	}
}

func TestCancelRunningHandler(t *testing.T) {
	started := make(chan struct{})
	pool, err := workpool.New(workpool.Config{
		Name:    "cancel-run",
		Workers: 1,
		Store:   workpool.NewMemoryStore(),
		Handlers: map[string]workpool.Handler{
			"block": func(ctx workpool.JobContext) error {
				close(started)
				<-ctx.Done()
				return ctx.Err()
			},
		},
		ResumeOnStart: boolPtr(false),
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := pool.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = pool.Stop(context.Background()) }()

	id, err := pool.Submit(ctx, workpool.SubmitRequest{Kind: "block", ID: "c1"})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("handler not started")
	}
	if err := pool.Cancel(ctx, id); err != nil {
		t.Fatal(err)
	}
	job, err := pool.WaitTimeout(ctx, id, 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if job.Status != workpool.StatusCancelled {
		t.Fatalf("status=%s", job.Status)
	}
}

func TestDelayedDoesNotBlockWorker(t *testing.T) {
	var ran []string
	var mu sync.Mutex
	pool, err := workpool.New(workpool.Config{
		Name:    "delay",
		Workers: 1,
		Store:   workpool.NewMemoryStore(),
		Handlers: map[string]workpool.Handler{
			"job": func(ctx workpool.JobContext) error {
				mu.Lock()
				ran = append(ran, ctx.Job().ID)
				mu.Unlock()
				return nil
			},
		},
		ResumeOnStart: boolPtr(false),
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := pool.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = pool.Stop(context.Background()) }()

	_, _ = pool.Submit(ctx, workpool.SubmitRequest{
		Kind: "job", ID: "later", RunAt: time.Now().Add(500 * time.Millisecond),
	})
	_, _ = pool.Submit(ctx, workpool.SubmitRequest{Kind: "job", ID: "now"})
	_ = waitStatus(t, pool, "now", workpool.StatusSucceeded, 2*time.Second)
	mu.Lock()
	if len(ran) < 1 || ran[0] != "now" {
		mu.Unlock()
		t.Fatalf("expected now first, ran=%v", ran)
	}
	mu.Unlock()
	_ = waitStatus(t, pool, "later", workpool.StatusSucceeded, 2*time.Second)
}

func TestParentContextCancelDoesNotKillPool(t *testing.T) {
	parent, cancel := context.WithCancel(context.Background())
	pool, err := workpool.New(workpool.Config{
		Name:    "ctx",
		Workers: 1,
		Store:   workpool.NewMemoryStore(),
		Handlers: map[string]workpool.Handler{
			"x": func(ctx workpool.JobContext) error { return nil },
		},
		ResumeOnStart: boolPtr(false),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := pool.Start(parent); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = pool.Stop(context.Background()) }()
	cancel() // 不应拖垮池
	time.Sleep(20 * time.Millisecond)
	id, err := pool.Submit(context.Background(), workpool.SubmitRequest{Kind: "x", ID: "after"})
	if err != nil {
		t.Fatal(err)
	}
	_ = waitStatus(t, pool, id, workpool.StatusSucceeded, 2*time.Second)
}

func TestOnEventPanicIsolated(t *testing.T) {
	pool, err := workpool.New(workpool.Config{
		Name:    "panic-ev",
		Workers: 1,
		Store:   workpool.NewMemoryStore(),
		OnEvent: func(e workpool.Event) {
			panic("boom")
		},
		Handlers: map[string]workpool.Handler{
			"x": func(ctx workpool.JobContext) error { return nil },
		},
		ResumeOnStart: boolPtr(false),
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := pool.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = pool.Stop(context.Background()) }()
	id, err := pool.Submit(ctx, workpool.SubmitRequest{Kind: "x", ID: "p1"})
	if err != nil {
		t.Fatal(err)
	}
	_ = waitStatus(t, pool, id, workpool.StatusSucceeded, 2*time.Second)
}

func TestRestartAfterCleanStop(t *testing.T) {
	pool, err := workpool.New(workpool.Config{
		Name:    "restart",
		Workers: 1,
		Store:   workpool.NewMemoryStore(),
		Handlers: map[string]workpool.Handler{
			"x": func(ctx workpool.JobContext) error { return nil },
		},
		ResumeOnStart: boolPtr(false),
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := pool.Start(ctx); err != nil {
		t.Fatal(err)
	}
	id1, _ := pool.Submit(ctx, workpool.SubmitRequest{Kind: "x", ID: "r1"})
	_ = waitStatus(t, pool, id1, workpool.StatusSucceeded, 2*time.Second)
	if err := pool.Stop(ctx); err != nil {
		t.Fatal(err)
	}
	if err := pool.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = pool.Stop(context.Background()) }()
	id2, err := pool.Submit(ctx, workpool.SubmitRequest{Kind: "x", ID: "r2"})
	if err != nil {
		t.Fatal(err)
	}
	_ = waitStatus(t, pool, id2, workpool.StatusSucceeded, 2*time.Second)
}

func TestWaitTimeout(t *testing.T) {
	pool, err := workpool.New(workpool.Config{
		Name:    "wto",
		Workers: 1,
		Store:   workpool.NewMemoryStore(),
		Handlers: map[string]workpool.Handler{
			"slow": func(ctx workpool.JobContext) error {
				<-ctx.Done()
				return ctx.Err()
			},
		},
		ResumeOnStart: boolPtr(false),
		ShutdownTimeout: 2 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := pool.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = pool.Stop(context.Background()) }()
	id, _ := pool.Submit(ctx, workpool.SubmitRequest{Kind: "slow", ID: "w1"})
	_, err = pool.WaitTimeout(ctx, id, 30*time.Millisecond)
	if !errors.Is(err, workpool.ErrTimeout) {
		t.Fatalf("want ErrTimeout, got %v", err)
	}
}

func waitStatus(t *testing.T, pool *workpool.Pool, id string, want workpool.Status, timeout time.Duration) *workpool.Job {
	t.Helper()
	deadline := time.Now().Add(timeout)
	var last *workpool.Job
	for time.Now().Before(deadline) {
		job, err := pool.Get(context.Background(), id)
		if err == nil {
			last = job
			if job.Status == want {
				return job
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	if last != nil {
		t.Fatalf("want %s, last=%s err=%s attempts=%d", want, last.Status, last.LastError, last.Attempts)
	}
	t.Fatalf("want %s, job missing", want)
	return nil
}

func boolPtr(v bool) *bool { return &v }
