// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package workpool

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestWaitQueuePriorityOrder(t *testing.T) {
	q := newWaitQueue(10)
	ctx := context.Background()
	_ = q.Push(ctx, "low", 1, OverflowReject)
	_ = q.Push(ctx, "high", 10, OverflowReject)
	_ = q.Push(ctx, "mid", 5, OverflowReject)

	snap := q.Snapshot()
	if len(snap) != 3 || snap[0].ID != "high" || snap[1].ID != "mid" || snap[2].ID != "low" {
		t.Fatalf("%+v", snap)
	}
	if snap[0].Ahead != 0 || snap[2].Ahead != 2 {
		t.Fatalf("ahead %+v", snap)
	}
}

func TestWaitQueueRejectSpillAndAdmit(t *testing.T) {
	q := newWaitQueue(1)
	ctx := context.Background()
	if err := q.Push(ctx, "a", 0, OverflowReject); err != nil {
		t.Fatal(err)
	}
	err := q.Push(ctx, "b", 0, OverflowReject)
	if !errors.Is(err, ErrQueueFull) {
		t.Fatalf("err=%v", err)
	}
	if q.SpillLen() != 1 {
		t.Fatalf("spill=%d", q.SpillLen())
	}
	inQ, _, ahead, waiting, admitAhead, _ := q.Position("b")
	if inQ || !waiting || ahead != 1 || admitAhead != 0 {
		t.Fatalf("inQ=%v waiting=%v ahead=%d admitAhead=%d", inQ, waiting, ahead, admitAhead)
	}

	id, ok := q.Pop(ctx)
	if !ok || id != "a" {
		t.Fatalf("pop=%s ok=%v", id, ok)
	}
	// Pop 会 admit spill
	if q.Len() != 1 {
		t.Fatalf("len after admit=%d", q.Len())
	}
	inQ, idx, ahead, waiting, _, _ := q.Position("b")
	if !inQ || idx != 0 || ahead != 0 || waiting {
		t.Fatalf("inQ=%v idx=%d ahead=%d waiting=%v", inQ, idx, ahead, waiting)
	}
}

func TestWaitQueueBlock(t *testing.T) {
	q := newWaitQueue(1)
	ctx := context.Background()
	_ = q.Push(ctx, "a", 0, OverflowReject)

	done := make(chan error, 1)
	go func() {
		cctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		done <- q.Push(cctx, "b", 0, OverflowBlock)
	}()

	time.Sleep(30 * time.Millisecond)
	id, ok := q.Pop(ctx)
	if !ok || id != "a" {
		t.Fatalf("pop=%s", id)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("block push timeout")
	}
}

func TestWaitQueueBlockCancel(t *testing.T) {
	q := newWaitQueue(1)
	_ = q.Push(context.Background(), "a", 0, OverflowReject)
	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() { errCh <- q.Push(ctx, "b", 0, OverflowBlock) }()
	time.Sleep(20 * time.Millisecond)
	cancel()
	select {
	case err := <-errCh:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("err=%v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("timeout")
	}
}

func TestWaitQueueRemove(t *testing.T) {
	q := newWaitQueue(2)
	ctx := context.Background()
	_ = q.Push(ctx, "a", 0, OverflowReject)
	_ = q.Push(ctx, "b", 0, OverflowReject)
	if !q.Remove("a") {
		t.Fatal("remove a")
	}
	snap := q.Snapshot()
	if len(snap) != 1 || snap[0].ID != "b" {
		t.Fatalf("%+v", snap)
	}
}
