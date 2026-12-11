// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package workpool_test

import (
	"context"
	"testing"
	"time"

	"github.com/LingByte/TorpedoDetect/pkg/workpool"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestGormStorePersistAndResume(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:workpool_test?mode=memory&cache=shared"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	store, err := workpool.NewGormStore(db)
	if err != nil {
		t.Fatal(err)
	}

	now := time.Now().UTC().Truncate(time.Millisecond)
	job := &workpool.Job{
		ID:          "gorm-1",
		Pool:        "g",
		Kind:        "task",
		Status:      workpool.StatusRunning,
		Attempts:    1,
		MaxAttempts: 2,
		Payload:     []byte(`{"x":1}`),
		ScheduledAt: now,
		CreatedAt:   now,
		UpdatedAt:   now,
		Meta:        map[string]string{"k": "v"},
	}
	if err := store.Save(context.Background(), job); err != nil {
		t.Fatal(err)
	}
	if err := store.AppendLog(context.Background(), workpool.JobLog{
		JobID:   job.ID,
		Pool:    "g",
		Level:   "info",
		Message: "checkpoint",
	}); err != nil {
		t.Fatal(err)
	}

	pool, err := workpool.New(workpool.Config{
		Name:    "g",
		Workers: 1,
		Store:   store,
		Handlers: map[string]workpool.Handler{
			"task": func(ctx workpool.JobContext) error {
				ctx.Infof("resumed ok")
				return ctx.SetResult(map[string]int{"n": 7})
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

	got := waitStatus(t, pool, "gorm-1", workpool.StatusSucceeded, 3*time.Second)
	if string(got.Result) == "" {
		t.Fatal("empty result")
	}
	logs, err := store.ListLogs(context.Background(), "gorm-1", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(logs) < 1 {
		t.Fatalf("logs=%d", len(logs))
	}
}
