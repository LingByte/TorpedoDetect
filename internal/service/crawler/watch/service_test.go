// Copyright (c) 2026 lingbyte. All rights reserved.

package watch

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/LingByte/TorpedoDetect/internal/models"
	"github.com/LingByte/TorpedoDetect/internal/service/crawler"
	"github.com/LingByte/TorpedoDetect/internal/service/crawler/workpool"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func testDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:watch-"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&models.Watch{}, &models.ScanRun{}); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestInflightAndFailOrphaned(t *testing.T) {
	db := testDB(t)
	svc := New(Options{DB: db, MaxWorkers: 1})
	ctx := context.Background()

	w := &models.Watch{Keyword: "k", Pages: 1, IntervalSec: 60, Status: models.WatchStatusActive}
	if err := db.Create(w).Error; err != nil {
		t.Fatal(err)
	}

	svc.mu.Lock()
	svc.inflight[w.ID] = struct{}{}
	svc.mu.Unlock()
	_, err := svc.StartWatchScan(ctx, w.ID)
	if !errors.Is(err, ErrInflight) {
		t.Fatalf("want ErrInflight, got %v", err)
	}

	run := &models.ScanRun{WatchID: w.ID, Keyword: "k", Status: models.ScanStatusRunning}
	if err := db.Create(run).Error; err != nil {
		t.Fatal(err)
	}
	svc.FailOrphanedScans(ctx, "restart")
	var got models.ScanRun
	if err := db.First(&got, run.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.Status != models.ScanStatusFailed {
		t.Fatalf("status=%s", got.Status)
	}
}

func TestIsWatchJob(t *testing.T) {
	job := &workpool.Job{Meta: map[string]string{"task": "watch", "watch_id": "1", "run_id": "2"}}
	if !IsWatchJob(job) {
		t.Fatal()
	}
	if IsWatchJob(&workpool.Job{Meta: map[string]string{"task": "search"}}) {
		t.Fatal()
	}
}

func TestBindCrawlerNilSafe(t *testing.T) {
	svc := New(Options{})
	svc.BindCrawler(nil)
	var c *crawler.Service
	svc.BindCrawler(c)
	_ = time.Second
}
