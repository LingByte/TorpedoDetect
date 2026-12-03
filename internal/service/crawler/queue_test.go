// Copyright (c) 2026 lingbyte. All rights reserved.

package crawler

import (
	"testing"

	"github.com/LingByte/TorpedoDetect/internal/service/crawler/workpool"
)

func TestJobQueueFullAndClose(t *testing.T) {
	q := NewJobQueue(0)
	if q.Cap() != 1 {
		t.Fatalf("cap=%d", q.Cap())
	}
	if err := q.Enqueue(nil); err == nil {
		t.Fatal("nil")
	}
	if err := q.Enqueue(&workpool.Job{ID: "a"}); err != nil {
		t.Fatal(err)
	}
	if q.Len() != 1 {
		t.Fatal()
	}
	if err := q.Enqueue(&workpool.Job{ID: "b"}); err != ErrQueueFull {
		t.Fatalf("%v", err)
	}
	q.Close()
	q.Close()
	if err := q.Enqueue(&workpool.Job{ID: "c"}); err != ErrQueueClosed {
		t.Fatalf("%v", err)
	}
	job := <-q.Chan()
	if job.ID != "a" {
		t.Fatal(job.ID)
	}
}
