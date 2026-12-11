// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

// Command workpool-demo 演示协程池：溢出策略、排队位置、日志与等待完成。
//
//	go run ./cmd/workpool-demo
//	go run ./cmd/workpool-demo -overflow=block -workers=2 -jobs=20
//	go run ./cmd/workpool-demo -sqlite -jobs=8
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/LingByte/TorpedoDetect/pkg/workpool"
	"github.com/glebarez/sqlite"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func main() {
	var (
		overflow = flag.String("overflow", "reject", "queue full policy: reject | block")
		workers  = flag.Int("workers", 2, "worker count")
		queue    = flag.Int("queue", 4, "ready queue capacity")
		jobs     = flag.Int("jobs", 12, "number of jobs to submit")
		workMs   = flag.Int("work-ms", 200, "simulated work duration per job (ms)")
		useDB    = flag.Bool("sqlite", false, "persist with sqlite file ./workpool-demo.db")
	)
	flag.Parse()

	zlog, _ := zap.NewDevelopment()
	defer func() { _ = zlog.Sync() }()

	store, err := openStore(*useDB)
	if err != nil {
		fatal(err)
	}

	policy := workpool.OverflowReject
	if strings.EqualFold(*overflow, "block") {
		policy = workpool.OverflowBlock
	}

	pool, err := workpool.New(workpool.Config{
		Name:      "demo",
		Workers:   *workers,
		QueueSize: *queue,
		Overflow:  policy,
		Store:     store,
		Logger:    zlog,
		Handlers: map[string]workpool.Handler{
			"work": func(ctx workpool.JobContext) error {
				n := 0
				_ = json.Unmarshal(ctx.Job().Payload, &n)
				ctx.Infof("start payload=%d attempt=%d ahead_hint_via_meta", n, ctx.Attempt())
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(time.Duration(*workMs) * time.Millisecond):
				}
				ctx.Log("info", "finished", workpool.F("payload", n))
				return ctx.SetResult(map[string]any{"payload": n, "ok": true})
			},
		},
		OnEvent: func(e workpool.Event) {
			if e.Type == workpool.EventQueueFull {
				// 默认 Submit 仍返回 nil；此事件仅表示背压（已进 spill）
				fmt.Printf("  [event] queue_full job=%s (accepted → spill, will auto-admit)\n", e.Job.ID)
			}
		},
		RetryBase: 50 * time.Millisecond,
	})
	if err != nil {
		fatal(err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := pool.Start(ctx); err != nil {
		fatal(err)
	}

	fmt.Printf("workpool-demo overflow=%s workers=%d queue=%d jobs=%d sqlite=%v\n",
		policy, *workers, *queue, *jobs, *useDB)
	fmt.Println("---- submitting ----")

	ids := make([]string, 0, *jobs)
	for i := 0; i < *jobs; i++ {
		prio := (i % 3) * 10
		name := fmt.Sprintf("job-%02d", i)
		id, err := pool.Submit(ctx, workpool.SubmitRequest{
			Kind:     "work",
			Payload:  i,
			Priority: prio,
			ID:       name,
		})
		if err != nil {
			fmt.Printf("submit %s HARD err=%v (id=%s)\n", name, err, id)
		} else {
			fmt.Printf("submit %s accepted priority=%d\n", id, prio)
		}
		if id != "" {
			ids = append(ids, id)
		}
	}

	fmt.Println("---- ready queue (Ahead = jobs in front) ----")
	for _, e := range pool.ListQueued() {
		fmt.Printf("  ready  index=%d ahead=%d id=%s priority=%d\n", e.Index, e.Ahead, e.ID, e.Priority)
	}
	fmt.Println("---- waiting admit (reject overflow spill) ----")
	for _, e := range pool.ListWaitingAdmit() {
		fmt.Printf("  spill  index=%d ahead=%d id=%s priority=%d\n", e.Index, e.Ahead, e.ID, e.Priority)
	}

	fmt.Println("---- per-job Position ----")
	for _, id := range ids {
		pos, err := pool.Position(ctx, id)
		if err != nil {
			fmt.Printf("  %s: %v\n", id, err)
			continue
		}
		fmt.Printf("  %s status=%-10s inQueue=%-5v spill=%-5v ahead=%d queueLen=%d running=%d\n",
			id, pos.Status, pos.InQueue, pos.WaitingAdmit, pos.Ahead, pos.QueueLen, pos.Running)
	}

	fmt.Println("---- waiting for completion (pool.Wait) ----")
	ticker := time.NewTicker(300 * time.Millisecond)
	defer ticker.Stop()

	done := make(chan struct{})
	go func() {
		defer close(done)
		for _, id := range ids {
			job, err := pool.Wait(ctx, id)
			if err != nil {
				fmt.Printf("wait %s: %v\n", id, err)
				continue
			}
			logs, _ := pool.Logs(ctx, id, 5)
			fmt.Printf("done %s status=%s logs=%d\n", id, job.Status, len(logs))
		}
	}()

loop:
	for {
		select {
		case <-done:
			break loop
		case <-ticker.C:
			st := pool.Stats()
			fmt.Printf("stats queue=%d/%d spill=%d running=%d succeeded=%d rejected=%d\n",
				st.QueueLen, st.QueueCap, st.SpillLen, st.Running, st.Succeeded, st.Rejected)
		case <-ctx.Done():
			fmt.Println("interrupted")
			break loop
		}
	}

	_ = pool.Stop(context.Background())
	fmt.Printf("---- finished %+v\n", pool.Stats())
}

func openStore(useSQLite bool) (workpool.Store, error) {
	if !useSQLite {
		return workpool.NewMemoryStore(), nil
	}
	db, err := gorm.Open(sqlite.Open("workpool-demo.db"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		return nil, err
	}
	return workpool.NewGormStore(db)
}

func fatal(err error) {
	fmt.Fprintf(os.Stderr, "fatal: %v\n", err)
	os.Exit(1)
}
