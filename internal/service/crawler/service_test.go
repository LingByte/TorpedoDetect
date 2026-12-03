// Copyright (c) 2026 lingbyte. All rights reserved.

package crawler

import (
	"context"
	"testing"
	"time"

	crawmodels "github.com/LingByte/TorpedoDetect/internal/service/crawler/models"
	"github.com/LingByte/TorpedoDetect/internal/service/crawler/scheduler"
	"github.com/LingByte/TorpedoDetect/internal/service/crawler/workpool"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func testServiceDB(t *testing.T) *gorm.DB {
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

func TestServiceLifecycle(t *testing.T) {
	svc := New(Options{Workers: 1, QueueSize: 4, Admit: workpool.AdmitReject}, Deps{
		DB: testServiceDB(t),
		Handler: func(ctx context.Context, job *workpool.Job, log workpool.TaskLogger) error {
			log.Info("ok")
			return nil
		},
		Sessions: NewMemorySessionPool(Session{ID: "s", Enabled: true}),
	})
	ctx := context.Background()
	if err := svc.Start(ctx); err != nil {
		t.Fatal(err)
	}
	_ = svc.Start(ctx)
	defer svc.Stop()

	id, err := svc.EnqueueContext(ctx, workpool.Job{Target: "svc"})
	if err != nil {
		t.Fatal(err)
	}
	waitForCrawler(t, func() bool {
		v, err := svc.GetJob(ctx, id)
		return err == nil && v.Status == workpool.JobDone
	}, time.Second)

	logs, err := svc.JobLogs(ctx, id, 10)
	if err != nil || len(logs) == 0 {
		t.Fatalf("%v %v", logs, err)
	}
	h := svc.Health()
	if !h.Running || h.AdmitPolicy != string(workpool.AdmitReject) {
		t.Fatalf("%+v", h)
	}
	svc.EnsureWorkers(2)
	svc.ResizeWorkers(1)
	svc.PauseAll()
	svc.ResumeAll()
	if svc.Sessions() == nil || svc.Work() == nil || svc.DB() == nil {
		t.Fatal("nil accessors")
	}
	_ = svc.Stop()
	_ = svc.Stop()
}

func TestServiceEnqueueAndPauseJob(t *testing.T) {
	block := make(chan struct{})
	svc := New(Options{Workers: 1, QueueSize: 8, Admit: workpool.AdmitReject}, Deps{
		Handler: func(ctx context.Context, job *workpool.Job, log workpool.TaskLogger) error {
			<-block
			return nil
		},
	})
	ctx := context.Background()
	_ = svc.Start(ctx)
	defer func() { close(block); _ = svc.Stop() }()

	svc.PauseAll()
	if err := svc.Enqueue(workpool.Job{ID: "e1", Target: "t"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.PauseJob(ctx, "e1"); err != nil {
		t.Fatal(err)
	}
	svc.ResumeAll()
	if err := svc.ResumeJob(ctx, "e1"); err != nil {
		t.Fatal(err)
	}
	_, _ = svc.JobPosition(ctx, "e1")
	_ = svc.CancelJob(ctx, "e1")
}

func TestOptionsDefaults(t *testing.T) {
	o := Options{}.withDefaults()
	if o.Workers != 1 || o.QueueSize != 32 || o.Admit != workpool.AdmitReject {
		t.Fatalf("%+v", o)
	}
}

func TestServiceScheduleTriggerNow(t *testing.T) {
	svc := New(Options{Workers: 1, QueueSize: 8}, Deps{
		DB: testServiceDB(t),
		Handler: func(ctx context.Context, job *workpool.Job, log workpool.TaskLogger) error {
			return nil
		},
	})
	ctx := context.Background()
	_ = svc.Start(ctx)
	defer svc.Stop()

	ent, err := svc.Schedule().Add(scheduler.Spec{
		ID: "sch1", Kind: scheduler.KindInterval, Every: time.Hour, Target: "kw", RunNow: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if ent.ID != "sch1" {
		t.Fatal(ent)
	}
	_ = svc.Schedule().TriggerNow(ctx, "sch1")
}

func waitForCrawler(t *testing.T, ok func() bool, d time.Duration) {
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
