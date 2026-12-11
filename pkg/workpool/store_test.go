// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package workpool

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestMemoryStoreCRUD(t *testing.T) {
	s := NewMemoryStore()
	ctx := context.Background()
	now := time.Now()
	job := &Job{
		ID: "m1", Pool: "p", Kind: "k", Status: StatusPending,
		MaxAttempts: 3, ScheduledAt: now, CreatedAt: now, UpdatedAt: now,
		Payload: []byte(`{"a":1}`), Meta: map[string]string{"x": "y"},
	}
	if err := s.Save(ctx, job); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(ctx, job); !errors.Is(err, ErrDuplicate) {
		t.Fatalf("dup=%v", err)
	}
	got, err := s.Get(ctx, "m1")
	if err != nil || got.Meta["x"] != "y" {
		t.Fatalf("%+v %v", got, err)
	}
	got.Status = StatusRunning
	st := time.Now()
	got.StartedAt = &st
	if err := s.Update(ctx, got); err != nil {
		t.Fatal(err)
	}
	got2, _ := s.Get(ctx, "m1")
	if got2.Status != StatusRunning || got2.StartedAt == nil {
		t.Fatalf("%+v", got2)
	}
	if _, err := s.Get(ctx, "nope"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if err := s.Update(ctx, &Job{ID: "nope"}); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	ok, err := s.CompareAndUpdate(ctx, &Job{ID: "m1", Status: StatusSucceeded, Pool: "p", Kind: "k"}, StatusRunning)
	if err != nil || !ok {
		t.Fatalf("cas ok=%v err=%v", ok, err)
	}
	ok, err = s.CompareAndUpdate(ctx, &Job{ID: "m1", Status: StatusDead, Pool: "p", Kind: "k"}, StatusRunning)
	if err != nil || ok {
		t.Fatalf("cas should miss ok=%v err=%v", ok, err)
	}
}

func TestMemoryStoreListAndLogs(t *testing.T) {
	s := NewMemoryStore()
	ctx := context.Background()
	now := time.Now()
	_ = s.Save(ctx, &Job{ID: "1", Pool: "p", Kind: "k", Status: StatusPending, Priority: 1, CreatedAt: now, ScheduledAt: now, UpdatedAt: now})
	_ = s.Save(ctx, &Job{ID: "2", Pool: "p", Kind: "k", Status: StatusPending, Priority: 5, CreatedAt: now, ScheduledAt: now, UpdatedAt: now})
	_ = s.Save(ctx, &Job{ID: "3", Pool: "other", Kind: "k", Status: StatusPending, CreatedAt: now, ScheduledAt: now, UpdatedAt: now})

	list, err := s.ListByStatus(ctx, "p", StatusPending)
	if err != nil || len(list) != 2 || list[0].ID != "2" {
		t.Fatalf("%+v %v", list, err)
	}

	_ = s.AppendLog(ctx, JobLog{JobID: "1", Pool: "p", Level: "info", Message: "a"})
	_ = s.AppendLog(ctx, JobLog{JobID: "1", Pool: "p", Level: "warn", Message: "b"})
	_ = s.AppendLog(ctx, JobLog{JobID: "1", Pool: "p", Level: "error", Message: "c"})
	all, _ := s.ListLogs(ctx, "1", 0)
	if len(all) != 3 {
		t.Fatal(len(all))
	}
	last, _ := s.ListLogs(ctx, "1", 2)
	if len(last) != 2 || last[0].Message != "b" || last[1].Message != "c" {
		t.Fatalf("%+v", last)
	}

	n, err := s.Count(ctx, ListQuery{Pool: "p", Statuses: []Status{StatusPending}})
	if err != nil || n != 2 {
		t.Fatalf("count=%d err=%v", n, err)
	}
	page, err := s.List(ctx, ListQuery{Pool: "p", Statuses: []Status{StatusPending}, Limit: 1, Offset: 1})
	if err != nil || len(page) != 1 || page[0].ID != "1" {
		t.Fatalf("%+v %v", page, err)
	}
	if err := s.DeleteLogs(ctx, "1"); err != nil {
		t.Fatal(err)
	}
	if logs, _ := s.ListLogs(ctx, "1", 0); len(logs) != 0 {
		t.Fatalf("logs=%d", len(logs))
	}
	if err := s.Delete(ctx, "1"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(ctx, "1"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	deleted, err := s.DeleteByStatus(ctx, "p", StatusPending)
	if err != nil || deleted != 1 {
		t.Fatalf("deleted=%d err=%v", deleted, err)
	}
}

func TestCloneJobIndependent(t *testing.T) {
	st := time.Now()
	j := &Job{
		ID: "c", Payload: []byte("hi"), Result: []byte("r"),
		Meta: map[string]string{"a": "1"}, StartedAt: &st,
	}
	cp := cloneJob(j)
	cp.Payload[0] = 'H'
	cp.Meta["a"] = "2"
	if string(j.Payload) != "hi" || j.Meta["a"] != "1" {
		t.Fatal("mutation leaked")
	}
}
