// Copyright (c) 2026 lingbyte. All rights reserved.

package scheduler

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	crawmodels "github.com/LingByte/TorpedoDetect/internal/service/crawler/models"
	"github.com/LingByte/TorpedoDetect/internal/service/crawler/workpool"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func testDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := crawmodels.AutoMigrate(db); err != nil {
		t.Fatal(err)
	}
	return db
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
	t.Fatal("timeout")
}

func TestIntervalAndTriggerNow(t *testing.T) {
	db := testDB(t)
	var n atomic.Int32
	var lastJobID string
	eng := New(db)
	eng.tick = 20 * time.Millisecond
	ctx := context.Background()
	_ = eng.Start(ctx, func(ctx context.Context, job workpool.Job) error {
		if job.Meta["schedule_id"] != "i1" || job.ID == "" {
			t.Fatalf("meta=%v id=%s", job.Meta, job.ID)
		}
		lastJobID = job.ID
		n.Add(1)
		return nil
	})
	defer eng.Stop()

	ent, err := eng.Add(Spec{ID: "i1", Kind: KindInterval, Every: time.Hour, Target: "t"})
	if err != nil || ent.NextRunAt.IsZero() {
		t.Fatal(err, ent)
	}
	if err := eng.TriggerNow(ctx, "i1"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return n.Load() >= 1 }, time.Second)
	got, _ := eng.Get("i1")
	if got.RunCount < 1 || !got.Enabled {
		t.Fatalf("%+v", got)
	}
	runs, err := eng.ListRuns("i1", 10)
	if err != nil || len(runs) < 1 || runs[0].JobID != lastJobID || runs[0].Status != "ok" {
		t.Fatalf("runs=%+v err=%v last=%s", runs, err, lastJobID)
	}
}

func TestOnceFiresOnAdd(t *testing.T) {
	var n atomic.Int32
	eng := New(nil)
	eng.tick = 20 * time.Millisecond
	_ = eng.Start(context.Background(), func(ctx context.Context, job workpool.Job) error {
		n.Add(1)
		return nil
	})
	defer eng.Stop()

	ent, err := eng.Add(Spec{ID: "o1", Kind: KindOnce, Target: "x"})
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return n.Load() >= 1 }, time.Second)
	got, _ := eng.Get(ent.ID)
	if got.Enabled || got.RunCount != 1 {
		t.Fatalf("%+v", got)
	}
	if err := eng.Enable("o1"); err != ErrExhausted {
		t.Fatalf("want ErrExhausted, got %v", err)
	}
}

func TestAtFutureFires(t *testing.T) {
	var n atomic.Int32
	eng := New(nil)
	eng.tick = 15 * time.Millisecond
	_ = eng.Start(context.Background(), func(ctx context.Context, job workpool.Job) error {
		n.Add(1)
		return nil
	})
	defer eng.Stop()

	_, err := eng.Add(Spec{
		ID: "at1", Kind: KindAt, At: time.Now().Add(45 * time.Millisecond), Target: "soon",
	})
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return n.Load() >= 1 }, time.Second)
	got, _ := eng.Get("at1")
	if got.Enabled {
		t.Fatal("at should disable")
	}
}

func TestAtPastSkipDisables(t *testing.T) {
	db := testDB(t)
	past := time.Now().Add(-time.Minute)
	row := &crawmodels.Schedule{
		ScheduleID: "atpast", Kind: string(KindAt), Target: "t", Enabled: true,
		MissPolicy: string(MissSkip), MaxRuns: 1,
	}
	row.At = &past
	_ = (crawmodels.Schedule{}).Save(db, row)

	eng := New(db)
	_ = eng.Start(context.Background(), func(ctx context.Context, job workpool.Job) error {
		t.Fatal("should not fire")
		return nil
	})
	defer eng.Stop()
	got, err := eng.Get("atpast")
	if err != nil || got.Enabled {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestCronExprValidation(t *testing.T) {
	eng := New(nil)
	if _, err := eng.Add(Spec{Kind: KindCron, Expr: "not-cron"}); err == nil {
		t.Fatal("want invalid")
	}
	ent, err := eng.Add(Spec{ID: "c1", Kind: KindCron, Expr: "@every 1h", Target: "t"})
	if err != nil || ent.NextRunAt.IsZero() {
		t.Fatal(err, ent)
	}
}

func TestMissCatchUpOnRecover(t *testing.T) {
	db := testDB(t)
	past := time.Now().Add(-time.Hour)
	row := &crawmodels.Schedule{
		ScheduleID: "m1", Kind: string(KindInterval), EveryMS: int64(time.Hour / time.Millisecond),
		Target: "t", Enabled: true, MissPolicy: string(MissCatchUp),
	}
	row.NextRunAt = &past
	_ = (crawmodels.Schedule{}).Save(db, row)

	var n atomic.Int32
	eng := New(db)
	eng.tick = 20 * time.Millisecond
	_ = eng.Start(context.Background(), func(ctx context.Context, job workpool.Job) error {
		n.Add(1)
		return nil
	})
	defer eng.Stop()
	waitFor(t, func() bool { return n.Load() >= 1 }, 2*time.Second)
}

func TestMissSkipOnRecover(t *testing.T) {
	db := testDB(t)
	past := time.Now().Add(-time.Hour)
	row := &crawmodels.Schedule{
		ScheduleID: "s1", Kind: string(KindInterval), EveryMS: int64(time.Hour / time.Millisecond),
		Target: "t", Enabled: true, MissPolicy: string(MissSkip),
	}
	row.NextRunAt = &past
	_ = (crawmodels.Schedule{}).Save(db, row)

	eng := New(db)
	_ = eng.Start(context.Background(), func(ctx context.Context, job workpool.Job) error {
		t.Fatal("should not catch up")
		return nil
	})
	defer eng.Stop()
	got, err := eng.Get("s1")
	if err != nil || !got.NextRunAt.After(time.Now()) {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestEnableDisableRemoveList(t *testing.T) {
	eng := New(nil)
	_ = eng.Start(context.Background(), func(ctx context.Context, job workpool.Job) error { return nil })
	defer eng.Stop()
	_, _ = eng.Add(Spec{ID: "e1", Kind: KindInterval, Every: time.Hour, Target: "t"})
	if err := eng.Disable("e1"); err != nil {
		t.Fatal(err)
	}
	got, _ := eng.Get("e1")
	if got.Enabled {
		t.Fatal()
	}
	if err := eng.Enable("e1"); err != nil {
		t.Fatal(err)
	}
	if len(eng.List()) != 1 {
		t.Fatal(eng.List())
	}
	if err := eng.Remove("e1"); err != nil {
		t.Fatal(err)
	}
	if _, err := eng.Get("e1"); err != ErrNotFound {
		t.Fatal(err)
	}
}

func TestRunNowFlag(t *testing.T) {
	var n atomic.Int32
	eng := New(nil)
	_ = eng.Start(context.Background(), func(ctx context.Context, job workpool.Job) error {
		n.Add(1)
		return nil
	})
	defer eng.Stop()
	_, err := eng.Add(Spec{
		ID: "rn", Kind: KindInterval, Every: time.Hour, Target: "t", RunNow: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return n.Load() >= 1 }, time.Second)
}

func TestTriggerNowNotStartedAndMissing(t *testing.T) {
	eng := New(nil)
	if err := eng.TriggerNow(context.Background(), "x"); err != ErrNotStarted {
		t.Fatal(err)
	}
	_ = eng.Start(context.Background(), nil)
	defer eng.Stop()
	if err := eng.TriggerNow(context.Background(), "missing"); err != ErrNotFound {
		t.Fatal(err)
	}
}

func TestAlreadyExistsAndDispatchError(t *testing.T) {
	db := testDB(t)
	eng := New(db)
	_ = eng.Start(context.Background(), func(ctx context.Context, job workpool.Job) error {
		return errors.New("boom")
	})
	defer eng.Stop()
	_, err := eng.Add(Spec{ID: "dup", Kind: KindInterval, Every: time.Hour, Target: "t"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := eng.Add(Spec{ID: "dup", Kind: KindInterval, Every: time.Hour, Target: "t"}); err != ErrAlreadyExists {
		t.Fatal(err)
	}
	_ = eng.TriggerNow(context.Background(), "dup")
	got, _ := eng.Get("dup")
	if got.LastError != "boom" || got.RunCount != 1 {
		t.Fatalf("%+v", got)
	}
	runs, err := eng.ListRuns("dup", 5)
	if err != nil || len(runs) != 1 || runs[0].Status != "dispatch_failed" || runs[0].Error != "boom" {
		t.Fatalf("%+v %v", runs, err)
	}
}

func TestShortIntervalTicker(t *testing.T) {
	var n atomic.Int32
	eng := New(nil)
	eng.tick = 20 * time.Millisecond
	_ = eng.Start(context.Background(), func(ctx context.Context, job workpool.Job) error {
		n.Add(1)
		return nil
	})
	defer eng.Stop()
	_, _ = eng.Add(Spec{ID: "tick", Kind: KindInterval, Every: 30 * time.Millisecond, Target: "t"})
	waitFor(t, func() bool { return n.Load() >= 2 }, 2*time.Second)
}

func TestNoDoubleFireUnderConcurrency(t *testing.T) {
	var n atomic.Int32
	var mu sync.Mutex
	active := 0
	eng := New(nil)
	eng.tick = 10 * time.Millisecond
	_ = eng.Start(context.Background(), func(ctx context.Context, job workpool.Job) error {
		mu.Lock()
		active++
		if active > 1 {
			mu.Unlock()
			t.Error("overlapping dispatch")
			return nil
		}
		mu.Unlock()
		n.Add(1)
		time.Sleep(40 * time.Millisecond)
		mu.Lock()
		active--
		mu.Unlock()
		return nil
	})
	defer eng.Stop()
	_, _ = eng.Add(Spec{ID: "d1", Kind: KindInterval, Every: 15 * time.Millisecond, Target: "t"})

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = eng.TriggerNow(context.Background(), "d1")
		}()
	}
	wg.Wait()
	waitFor(t, func() bool { return n.Load() >= 1 }, time.Second)
}

func TestMaxRuns(t *testing.T) {
	var n atomic.Int32
	eng := New(nil)
	eng.tick = 15 * time.Millisecond
	_ = eng.Start(context.Background(), func(ctx context.Context, job workpool.Job) error {
		n.Add(1)
		return nil
	})
	defer eng.Stop()
	_, _ = eng.Add(Spec{
		ID: "max", Kind: KindInterval, Every: 20 * time.Millisecond, Target: "t", MaxRuns: 2,
	})
	waitFor(t, func() bool { return n.Load() >= 2 }, 2*time.Second)
	time.Sleep(80 * time.Millisecond)
	if n.Load() != 2 {
		t.Fatalf("ran %d want 2", n.Load())
	}
	got, _ := eng.Get("max")
	if got.Enabled {
		t.Fatal("should disable at max")
	}
}

func TestTriggerNowOnDisabled(t *testing.T) {
	var n atomic.Int32
	eng := New(nil)
	_ = eng.Start(context.Background(), func(ctx context.Context, job workpool.Job) error {
		n.Add(1)
		return nil
	})
	defer eng.Stop()
	_, _ = eng.Add(Spec{ID: "dis", Kind: KindInterval, Every: time.Hour, Target: "t"})
	_ = eng.Disable("dis")
	if err := eng.TriggerNow(context.Background(), "dis"); err != ErrDisabled {
		t.Fatalf("want ErrDisabled, got %v", err)
	}
	if n.Load() != 0 {
		t.Fatal("should not dispatch")
	}
	got, _ := eng.Get("dis")
	if got.Enabled {
		t.Fatal("should stay disabled")
	}
}

func TestStopIdempotentAndDoubleStart(t *testing.T) {
	eng := New(nil)
	ctx := context.Background()
	_ = eng.Start(ctx, nil)
	_ = eng.Start(ctx, nil)
	_ = eng.Stop()
	_ = eng.Stop()
}
