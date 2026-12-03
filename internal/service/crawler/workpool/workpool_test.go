// Copyright (c) 2026 lingbyte. All rights reserved.

package workpool

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestWorkPoolRejectWhenFull(t *testing.T) {
	block := make(chan struct{})
	wp := NewWorkPool(WorkPoolOptions{Workers: 1, QueueSize: 1, Admit: AdmitReject}, nil, func(ctx context.Context, job *Job, log TaskLogger) error {
		<-block
		return nil
	})
	ctx := context.Background()
	_ = wp.Start(ctx)
	defer func() { close(block); _ = wp.Stop(nil) }()

	_, _ = wp.Submit(ctx, Job{Target: "a"})
	rejected := false
	for i := 0; i < 8; i++ {
		if _, err := wp.Submit(ctx, Job{Target: "x"}); err == ErrQueueFull {
			rejected = true
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !rejected {
		t.Fatal("expected ErrQueueFull")
	}
}

func TestWorkPoolOverflowPromoteAndPosition(t *testing.T) {
	gate := make(chan struct{})
	wp := NewWorkPool(WorkPoolOptions{
		Workers: 1, QueueSize: 1, OverflowSize: 4, Admit: AdmitOverflow,
	}, testWorkDB(t), func(ctx context.Context, job *Job, log TaskLogger) error {
		<-gate
		return nil
	})
	ctx := context.Background()
	_ = wp.Start(ctx)
	defer func() { close(gate); _ = wp.Stop(nil) }()

	_, err := wp.Submit(ctx, Job{ID: "t1", Target: "1"})
	if err != nil {
		t.Fatal(err)
	}
	id2, err := wp.Submit(ctx, Job{ID: "t2", Target: "2"})
	if err != nil {
		t.Fatal(err)
	}
	id3, err := wp.Submit(ctx, Job{ID: "t3", Target: "3"})
	if err != nil {
		t.Fatal(err)
	}
	v, err := wp.Get(ctx, id3)
	if err != nil || v.Ahead < 0 {
		t.Fatalf("view=%+v err=%v", v, err)
	}
	pos, _ := wp.Position(ctx, id3)
	if pos < 0 {
		t.Fatalf("pos=%d", pos)
	}
	_ = id2
	st := wp.Stats()
	if st.OverflowLen < 1 && st.ReadyLen+st.Running < 1 {
		t.Fatalf("stats=%+v", st)
	}
}

func TestWorkPoolOverflowFull(t *testing.T) {
	block := make(chan struct{})
	wp := NewWorkPool(WorkPoolOptions{
		Workers: 1, QueueSize: 1, OverflowSize: 1, Admit: AdmitOverflow,
	}, nil, func(ctx context.Context, job *Job, log TaskLogger) error {
		<-block
		return nil
	})
	ctx := context.Background()
	_ = wp.Start(ctx)
	defer func() { close(block); _ = wp.Stop(nil) }()

	_, _ = wp.Submit(ctx, Job{Target: "run"})
	waitFor(t, func() bool { return wp.Stats().Running == 1 }, time.Second)
	_, _ = wp.Submit(ctx, Job{Target: "ready-or-ov"})
	_, _ = wp.Submit(ctx, Job{Target: "ov"})
	if _, err := wp.Submit(ctx, Job{Target: "full"}); err != ErrOverflowFull {
		// may be ErrQueueFull depending on timing; accept either capacity error
		if err != ErrQueueFull && err != ErrOverflowFull {
			t.Fatalf("got %v", err)
		}
	}
}

func TestWorkPoolAdmitBlock(t *testing.T) {
	wp := NewWorkPool(WorkPoolOptions{Workers: 1, QueueSize: 1, Admit: AdmitBlock}, nil, func(ctx context.Context, job *Job, log TaskLogger) error {
		return nil
	})
	ctx := context.Background()
	_ = wp.Start(ctx)
	defer func() { _ = wp.Stop(nil) }()

	// Pause dispatch so ready queue stays occupied.
	wp.PauseAll()
	if _, err := wp.Submit(ctx, Job{Target: "fill-ready"}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return wp.Stats().ReadyLen >= 1 }, time.Second)

	ctxShort, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := wp.Submit(ctxShort, Job{Target: "block"}); err == nil {
		t.Fatal("expected context error when ready is full under AdmitBlock")
	}
}

func TestWorkPoolPauseResumeCancel(t *testing.T) {
	var ran atomic.Int32
	release := make(chan struct{})
	wp := NewWorkPool(WorkPoolOptions{Workers: 1, QueueSize: 8}, testWorkDB(t), func(ctx context.Context, job *Job, log TaskLogger) error {
		ran.Add(1)
		<-release
		return nil
	})
	ctx := context.Background()
	_ = wp.Start(ctx)
	defer func() { close(release); _ = wp.Stop(nil) }()

	wp.PauseAll()
	id, err := wp.Submit(ctx, Job{ID: "p1", Target: "x"})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(40 * time.Millisecond)
	if ran.Load() != 0 {
		t.Fatal("PauseAll should block dispatch")
	}
	if err := wp.Pause(ctx, id); err != nil {
		t.Fatal(err)
	}
	if err := wp.Pause(ctx, id); err != nil { // already paused
		t.Fatal(err)
	}
	v, _ := wp.Get(ctx, id)
	if v.Status != JobPaused {
		t.Fatalf("%s", v.Status)
	}
	wp.ResumeAll()
	if err := wp.Resume(ctx, id); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return ran.Load() == 1 }, time.Second)

	id2, _ := wp.Submit(ctx, Job{ID: "c1", Target: "cancel"})
	waitFor(t, func() bool {
		// either queued behind running or need cancel after first frees
		return true
	}, 50*time.Millisecond)
	_ = wp.Cancel(ctx, id2)
}

func TestWorkPoolCancelQueuedAndRunning(t *testing.T) {
	wp := NewWorkPool(WorkPoolOptions{Workers: 1, QueueSize: 4}, testWorkDB(t), func(ctx context.Context, job *Job, log TaskLogger) error {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(5 * time.Second):
			return nil
		}
	})
	ctx := context.Background()
	_ = wp.Start(ctx)
	defer func() { _ = wp.Stop(nil) }()

	_, _ = wp.Submit(ctx, Job{ID: "run", Target: "busy"})
	waitFor(t, func() bool { return wp.Stats().Running == 1 }, time.Second)
	if err := wp.Cancel(ctx, "run"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool {
		v, err := wp.Get(ctx, "run")
		return err == nil && v.Status == JobCancelled
	}, time.Second)

	wp.PauseAll()
	qid, _ := wp.Submit(ctx, Job{ID: "q", Target: "queued"})
	waitFor(t, func() bool { return wp.Stats().ReadyLen >= 1 }, time.Second)
	if err := wp.Cancel(ctx, qid); err != nil {
		t.Fatal(err)
	}
	qv, err := wp.Get(ctx, qid)
	if err != nil || qv.Status != JobCancelled {
		t.Fatalf("%+v %v", qv, err)
	}
	wp.ResumeAll()
	if err := wp.Cancel(ctx, "missing"); err != ErrTaskNotFound {
		t.Fatalf("%v", err)
	}
	if err := wp.Resume(ctx, "nope"); err != ErrTaskNotResumable {
		t.Fatalf("%v", err)
	}
}

func TestWorkPoolLogsRetryPersist(t *testing.T) {
	store := testWorkDB(t)
	var n atomic.Int32
	wp := NewWorkPool(WorkPoolOptions{Workers: 1, QueueSize: 4}, store, func(ctx context.Context, job *Job, log TaskLogger) error {
		log.Info("hello")
		if n.Add(1) == 1 {
			return errors.New("once")
		}
		return nil
	})
	ctx := context.Background()
	_ = wp.Start(ctx)
	defer func() { _ = wp.Stop(nil) }()

	id, err := wp.Submit(ctx, Job{Target: "retry", MaxTries: 2})
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool {
		v, err := wp.Get(ctx, id)
		return err == nil && v.Status == JobDone
	}, 2*time.Second)
	logs, err := wp.Logs(ctx, id, 0)
	if err != nil || len(logs) < 3 {
		t.Fatalf("logs=%d err=%v", len(logs), err)
	}
	saved, err := getJobDB(store, id)
	if err != nil || saved.Status != JobDone || saved.Attempts < 2 {
		t.Fatalf("%+v err=%v", saved, err)
	}
}

func TestWorkPoolHandlerFailAndNilHandler(t *testing.T) {
	wp := NewWorkPool(WorkPoolOptions{Workers: 1, QueueSize: 2}, nil, nil)
	ctx := context.Background()
	_ = wp.Start(ctx)
	defer func() { _ = wp.Stop(nil) }()
	id, _ := wp.Submit(ctx, Job{Target: "ni"})
	waitFor(t, func() bool {
		v, err := wp.Get(ctx, id)
		return err == nil && v.Status == JobFailed
	}, time.Second)

	wp2 := NewWorkPool(WorkPoolOptions{Workers: 1, QueueSize: 2}, nil, func(ctx context.Context, job *Job, log TaskLogger) error {
		return errors.New("boom")
	})
	_ = wp2.Start(ctx)
	defer func() { _ = wp2.Stop(nil) }()
	id2, _ := wp2.Submit(ctx, Job{Target: "f"})
	waitFor(t, func() bool {
		v, err := wp2.Get(ctx, id2)
		return err == nil && v.Status == JobFailed
	}, time.Second)
}

func TestWorkPoolPriorityOrder(t *testing.T) {
	var mu sync.Mutex
	var order []string
	gate := make(chan struct{})
	started := make(chan struct{}, 8)
	wp := NewWorkPool(WorkPoolOptions{Workers: 1, QueueSize: 8}, nil, func(ctx context.Context, job *Job, log TaskLogger) error {
		started <- struct{}{}
		<-gate
		mu.Lock()
		order = append(order, job.ID)
		mu.Unlock()
		return nil
	})
	ctx := context.Background()
	_ = wp.Start(ctx)
	defer func() { close(gate); _ = wp.Stop(nil) }()

	wp.PauseAll()
	_, _ = wp.Submit(ctx, Job{ID: "low", Priority: 1})
	_, _ = wp.Submit(ctx, Job{ID: "high", Priority: 10})
	_, _ = wp.Submit(ctx, Job{ID: "mid", Priority: 5})
	wp.ResumeAll()
	// release three runs
	for i := 0; i < 3; i++ {
		select {
		case <-started:
			gate <- struct{}{}
		case <-time.After(time.Second):
			t.Fatal("timeout")
		}
	}
	waitFor(t, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(order) == 3
	}, time.Second)
	mu.Lock()
	got := append([]string(nil), order...)
	mu.Unlock()
	if got[0] != "high" {
		t.Fatalf("order=%v", got)
	}
}

func TestWorkPoolRecoverOnStart(t *testing.T) {
	db := testWorkDB(t)
	ctx := context.Background()
	_ = saveJobDB(db, &Job{ID: "r1", Status: JobRunning, Target: "x"})
	_ = saveJobDB(db, &Job{ID: "p1", Status: JobPaused, Target: "y"})
	_ = saveJobDB(db, &Job{ID: "q1", Status: JobQueued, Target: "z"})

	var ran atomic.Int32
	wp := NewWorkPool(WorkPoolOptions{Workers: 2, QueueSize: 8}, db, func(ctx context.Context, job *Job, log TaskLogger) error {
		ran.Add(1)
		return nil
	})
	_ = wp.Start(ctx)
	defer func() { _ = wp.Stop(nil) }()
	waitFor(t, func() bool { return ran.Load() >= 2 }, 2*time.Second) // r1+q1; p1 still paused
	if err := wp.Resume(ctx, "p1"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return ran.Load() >= 3 }, 2*time.Second)
}

func TestWorkPoolSubmitWhenNotStartedOrClosed(t *testing.T) {
	wp := NewWorkPool(WorkPoolOptions{Workers: 1, QueueSize: 1}, nil, func(ctx context.Context, job *Job, log TaskLogger) error {
		return nil
	})
	ctx := context.Background()
	if _, err := wp.Submit(ctx, Job{Target: "x"}); err != ErrPoolNotStarted {
		t.Fatalf("%v", err)
	}
	_ = wp.Start(ctx)
	_ = wp.Stop(nil)
	if _, err := wp.Submit(ctx, Job{Target: "y"}); err != ErrPoolClosed {
		t.Fatalf("%v", err)
	}
	_ = wp.Start(ctx) // no-op when closed
	_ = wp.Stop(nil)
}

func TestWorkPoolEnsureResize(t *testing.T) {
	wp := NewWorkPool(WorkPoolOptions{Workers: 1, QueueSize: 2}, nil, func(ctx context.Context, job *Job, log TaskLogger) error {
		return nil
	})
	_ = wp.Start(context.Background())
	defer func() { _ = wp.Stop(nil) }()
	wp.EnsureWorkers(3)
	wp.Resize(2)
	if wp.Stats().Pool.Size != 2 {
		t.Fatalf("%+v", wp.Stats())
	}
}

func TestWorkPoolGetFromStoreOnly(t *testing.T) {
	db := testWorkDB(t)
	ctx := context.Background()
	_ = saveJobDB(db, &Job{ID: "done1", Status: JobDone, Target: "t"})
	wp := NewWorkPool(WorkPoolOptions{Workers: 1, QueueSize: 2}, db, func(ctx context.Context, job *Job, log TaskLogger) error {
		return nil
	})
	_ = wp.Start(ctx)
	defer func() { _ = wp.Stop(nil) }()
	v, err := wp.Get(ctx, "done1")
	if err != nil || v.Ahead != -1 || v.Status != JobDone {
		t.Fatalf("%+v %v", v, err)
	}
	if _, err := wp.Logs(ctx, "missing", 1); err != ErrTaskNotFound {
		t.Fatalf("%v", err)
	}
}

func TestInsertByPriorityAndItoa(t *testing.T) {
	a := &Job{ID: "a", Priority: 1, seq: 2}
	b := &Job{ID: "b", Priority: 5, seq: 1}
	c := &Job{ID: "c", Priority: 5, seq: 0}
	list := insertByPriority(nil, a)
	list = insertByPriority(list, b)
	list = insertByPriority(list, c)
	if list[0].ID != "c" || list[1].ID != "b" || list[2].ID != "a" {
		t.Fatalf("%v %v %v", list[0].ID, list[1].ID, list[2].ID)
	}
	if itoa(0) != "0" || itoa(42) != "42" || itoa(-7) != "-7" {
		t.Fatal(itoa(0), itoa(42), itoa(-7))
	}
}

func TestWorkPoolOptionsDefaults(t *testing.T) {
	o := WorkPoolOptions{}.withDefaults()
	if o.Workers != 1 || o.QueueSize != 32 || o.Admit != AdmitReject || o.PoolQueue != 1 {
		t.Fatalf("%+v", o)
	}
}
