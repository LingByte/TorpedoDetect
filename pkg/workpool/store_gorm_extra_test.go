// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package workpool_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/LingByte/TorpedoDetect/pkg/workpool"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestGormStoreCRUDAndLogs(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:wp_crud?mode=memory&cache=shared"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	store, err := workpool.NewGormStore(db)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Millisecond)
	job := &workpool.Job{
		ID: "g1", Pool: "p", Kind: "k", Status: workpool.StatusPending,
		MaxAttempts: 2, Priority: 3, Payload: []byte(`{"a":1}`),
		ScheduledAt: now, CreatedAt: now, UpdatedAt: now,
		Meta: map[string]string{"m": "1"},
	}
	if err := store.Save(ctx, job); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(ctx, job); !errors.Is(err, workpool.ErrDuplicate) {
		// sqlite unique may surface as ErrDuplicate via isDuplicate
		if err == nil {
			t.Fatal("expected duplicate")
		}
	}
	got, err := store.Get(ctx, "g1")
	if err != nil || got.Meta["m"] != "1" || got.Priority != 3 {
		t.Fatalf("%+v %v", got, err)
	}
	got.Status = workpool.StatusSucceeded
	got.Result = []byte(`{"ok":true}`)
	fin := time.Now().UTC()
	got.FinishedAt = &fin
	if err := store.Update(ctx, got); err != nil {
		t.Fatal(err)
	}
	if err := store.Update(ctx, &workpool.Job{ID: "missing"}); !errors.Is(err, workpool.ErrNotFound) {
		t.Fatalf("%v", err)
	}
	if _, err := store.Get(ctx, "missing"); !errors.Is(err, workpool.ErrNotFound) {
		t.Fatal(err)
	}

	_ = store.AppendLog(ctx, workpool.JobLog{JobID: "g1", Pool: "p", Level: "info", Message: "a"})
	_ = store.AppendLog(ctx, workpool.JobLog{JobID: "g1", Pool: "p", Level: "info", Message: "b"})
	_ = store.AppendLog(ctx, workpool.JobLog{JobID: "g1", Pool: "p", Level: "info", Message: "c"})
	all, err := store.ListLogs(ctx, "g1", 0)
	if err != nil || len(all) != 3 {
		t.Fatalf("%d %v", len(all), err)
	}
	last2, err := store.ListLogs(ctx, "g1", 2)
	if err != nil || len(last2) != 2 || last2[0].Message != "b" {
		t.Fatalf("%+v", last2)
	}

	list, err := store.ListByStatus(ctx, "p", workpool.StatusSucceeded)
	if err != nil || len(list) != 1 {
		t.Fatalf("%+v %v", list, err)
	}

	got.Status = workpool.StatusRunning
	if err := store.Update(ctx, got); err != nil {
		t.Fatal(err)
	}
	got.Status = workpool.StatusDead
	ok, err := store.CompareAndUpdate(ctx, got, workpool.StatusRunning)
	if err != nil || !ok {
		t.Fatalf("cas ok=%v err=%v", ok, err)
	}
	ok, err = store.CompareAndUpdate(ctx, got, workpool.StatusRunning)
	if err != nil || ok {
		t.Fatalf("cas miss ok=%v err=%v", ok, err)
	}

	n, err := store.Count(ctx, workpool.ListQuery{Pool: "p"})
	if err != nil || n != 1 {
		t.Fatalf("count=%d err=%v", n, err)
	}
	page, err := store.List(ctx, workpool.ListQuery{Pool: "p", Kind: "k", Limit: 10})
	if err != nil || len(page) != 1 {
		t.Fatalf("%+v %v", page, err)
	}
	if err := store.DeleteLogs(ctx, "g1"); err != nil {
		t.Fatal(err)
	}
	if logs, _ := store.ListLogs(ctx, "g1", 0); len(logs) != 0 {
		t.Fatalf("logs=%d", len(logs))
	}
	m := workpool.JobModelFrom(page[0])
	if m == nil || m.ToJob().ID != "g1" {
		t.Fatalf("model helpers: %+v", m)
	}
	if err := store.Delete(ctx, "g1"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Get(ctx, "g1"); !errors.Is(err, workpool.ErrNotFound) {
		t.Fatal(err)
	}
	if err := store.Delete(ctx, "g1"); !errors.Is(err, workpool.ErrNotFound) {
		t.Fatal(err)
	}
}

func TestNewGormStoreNil(t *testing.T) {
	_, err := workpool.NewGormStore(nil)
	if err == nil {
		t.Fatal("expected error")
	}
}
