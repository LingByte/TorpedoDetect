// Copyright (c) 2026 lingbyte. All rights reserved.

package radar

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/LingByte/TorpedoDetect/internal/constants"
	"github.com/LingByte/TorpedoDetect/internal/models"
	"github.com/LingByte/TorpedoDetect/pkg/common/eventbus"
	"github.com/LingByte/TorpedoDetect/pkg/common/logger"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

const defaultBandStep = 100.0

// ServiceOptions configures the scan worker pool.
type ServiceOptions struct {
	Workers   int // concurrent scan workers (default 1; single browser profile)
	QueueSize int // buffered job queue (default 32)
}

// Service orchestrates watch scanning and market reports.
type Service struct {
	db        *gorm.DB
	collector Collector
	events    eventbus.Bus
	pool      *WorkerPool

	mu       sync.Mutex
	inflight map[uint]struct{} // watchID queued or running
}

// NewService creates a radar service. collector must be non-nil (Goofish).
// Call Start() after construction so the worker pool accepts jobs.
func NewService(db *gorm.DB, collector Collector, events eventbus.Bus, opts ...ServiceOptions) *Service {
	opt := ServiceOptions{}
	if len(opts) > 0 {
		opt = opts[0]
	}
	s := &Service{
		db:        db,
		collector: collector,
		events:    events,
		inflight:  make(map[uint]struct{}),
	}
	s.pool = newWorkerPool(PoolOptions{
		Workers:   opt.Workers,
		QueueSize: opt.QueueSize,
	}, s.executeJob)
	return s
}

// Start launches the scan worker pool.
func (s *Service) Start() {
	if s == nil || s.pool == nil {
		return
	}
	s.pool.Start()
}

// Stop drains the scan queue and waits for workers (bounded by ctx).
func (s *Service) Stop(ctx context.Context) error {
	if s == nil || s.pool == nil {
		return nil
	}
	return s.pool.Stop(ctx)
}

// PoolStats returns worker/queue diagnostics for logging or health.
func (s *Service) PoolStats() (workers, queued, capacity int) {
	if s == nil || s.pool == nil {
		return 0, 0, 0
	}
	return s.pool.Workers(), s.pool.Len(), s.pool.Cap()
}

func (s *Service) publish(ctx context.Context, name string, payload map[string]any) {
	if s == nil || s.events == nil {
		return
	}
	_ = s.events.Publish(ctx, eventbus.New(name, payload))
}

// CollectorName returns the active collector backend.
func (s *Service) CollectorName() string {
	if s.collector == nil {
		return "none"
	}
	return s.collector.Name()
}

// StartWatchScan enqueues a scan job onto the worker pool and returns pending ScanRun.
func (s *Service) StartWatchScan(ctx context.Context, watchID uint) (*models.ScanRun, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}
	if s.pool == nil {
		return nil, fmt.Errorf("scan worker pool not configured")
	}
	watch, err := models.Watch{}.FindByID(s.db.WithContext(ctx), watchID)
	if err != nil {
		return nil, err
	}

	s.mu.Lock()
	if _, ok := s.inflight[watchID]; ok {
		s.mu.Unlock()
		return nil, fmt.Errorf("该关注正在扫描中，请稍候")
	}
	s.inflight[watchID] = struct{}{}
	s.mu.Unlock()

	now := time.Now()
	run := &models.ScanRun{
		WatchID:   watch.ID,
		Keyword:   watch.Keyword,
		Status:    models.ScanStatusPending,
		StartedAt: &now,
	}
	if err := s.db.WithContext(ctx).Create(run).Error; err != nil {
		s.clearInflight(watchID)
		return nil, err
	}

	if err := s.pool.Submit(scanJob{runID: run.ID, watchID: watch.ID}); err != nil {
		finished := time.Now()
		run.Status = models.ScanStatusFailed
		run.ErrorMessage = err.Error()
		run.FinishedAt = &finished
		_ = s.db.WithContext(ctx).Save(run).Error
		s.clearInflight(watchID)
		return nil, err
	}

	if logger.Lg != nil {
		logger.Lg.Info("radar scan enqueued",
			zap.Uint("runId", run.ID),
			zap.Uint("watchId", watch.ID),
			zap.Int("queueLen", s.pool.Len()),
			zap.Int("queueCap", s.pool.Cap()),
		)
	}
	return run, nil
}

// executeJob is the pool handler: clear inflight after the watch job finishes.
func (s *Service) executeJob(ctx context.Context, job scanJob) {
	defer s.clearInflight(job.watchID)
	s.runWatchJob(ctx, job.runID)
}

func (s *Service) clearInflight(watchID uint) {
	s.mu.Lock()
	delete(s.inflight, watchID)
	s.mu.Unlock()
}

// RunWatch is a sync alias kept for callers that must wait; prefer StartWatchScan.
func (s *Service) RunWatch(ctx context.Context, watchID uint) (*models.ScanRun, error) {
	run, err := s.StartWatchScan(ctx, watchID)
	if err != nil {
		return nil, err
	}
	// Wait until terminal status (used by tests / rare sync paths).
	deadline := time.Now().Add(12 * time.Minute)
	for time.Now().Before(deadline) {
		var cur models.ScanRun
		if err := s.db.WithContext(ctx).First(&cur, run.ID).Error; err != nil {
			return run, err
		}
		switch cur.Status {
		case models.ScanStatusSuccess, models.ScanStatusFailed:
			return &cur, nil
		}
		select {
		case <-ctx.Done():
			return &cur, ctx.Err()
		case <-time.After(800 * time.Millisecond):
		}
	}
	return run, fmt.Errorf("scan timeout waiting for completion")
}

func (s *Service) runWatchJob(ctx context.Context, runID uint) {
	var run models.ScanRun
	if err := s.db.WithContext(ctx).First(&run, runID).Error; err != nil {
		logger.Lg.Warn("scan job missing run", zap.Uint("runId", runID), zap.Error(err))
		return
	}
	watch, err := models.Watch{}.FindByID(s.db.WithContext(ctx), run.WatchID)
	if err != nil {
		s.failRun(ctx, &run, nil, err)
		return
	}

	now := time.Now()
	run.Status = models.ScanStatusRunning
	run.StartedAt = &now
	_ = s.db.WithContext(ctx).Save(&run).Error
	s.publish(ctx, constants.EventRadarScanStarted, map[string]any{
		"runId": run.ID, "watchId": watch.ID, "keyword": watch.Keyword,
	})

	// Phase 1: search list only (fast).
	items, err := s.collector.Search(ctx, SearchQuery{
		Keyword:  watch.Keyword,
		Pages:    watch.Pages,
		MinPrice: watch.MinPrice,
		MaxPrice: watch.MaxPrice,
	})
	if err != nil {
		s.failRun(ctx, &run, watch, err)
		return
	}

	created, updated := s.persistItems(ctx, watch.Keyword, &run, items)
	run.Status = models.ScanStatusEnriching
	run.Fetched = len(items)
	run.CreatedCount = created
	run.UpdatedCount = updated
	_ = s.db.WithContext(ctx).Save(&run).Error
	s.publish(ctx, constants.EventRadarScanListReady, map[string]any{
		"runId": run.ID, "watchId": watch.ID, "fetched": len(items),
	})
	s.publish(ctx, constants.EventRadarScanEnriching, map[string]any{
		"runId": run.ID, "watchId": watch.ID, "count": len(items),
	})

	// Phase 2: detail enrich (slow, separate API calls).
	enrichCtx, enrichCancel := context.WithTimeout(ctx, 8*time.Minute)
	defer enrichCancel()
	if err := s.collector.EnrichDetails(enrichCtx, items); err != nil {
		logger.Lg.Warn("detail enrich phase failed (list already saved)",
			zap.Uint("runId", run.ID), zap.Error(err))
		// List data is still useful — mark success with note rather than hard-fail.
		finished := time.Now()
		run.Status = models.ScanStatusSuccess
		run.ErrorMessage = "列表已入库；详情补全未完成：" + err.Error()
		run.FinishedAt = &finished
		_ = s.db.WithContext(ctx).Save(&run).Error
		s.bumpWatchSchedule(ctx, watch, finished)
		s.publish(ctx, constants.EventRadarScanFinished, map[string]any{
			"runId": run.ID, "watchId": watch.ID, "created": created, "updated": updated, "enrichPartial": true,
		})
		return
	}
	_, _ = s.persistItems(ctx, watch.Keyword, &run, items)

	finished := time.Now()
	run.Status = models.ScanStatusSuccess
	run.ErrorMessage = ""
	run.FinishedAt = &finished
	_ = s.db.WithContext(ctx).Save(&run).Error
	s.bumpWatchSchedule(ctx, watch, finished)
	s.publish(ctx, constants.EventRadarScanFinished, map[string]any{
		"runId": run.ID, "watchId": watch.ID, "created": created, "updated": updated,
	})
}

func (s *Service) persistItems(ctx context.Context, keyword string, run *models.ScanRun, items []CollectedItem) (created, updated int) {
	for _, it := range items {
		imageURLs := ""
		if len(it.ImageURLs) > 0 {
			if b, err := json.Marshal(it.ImageURLs); err == nil {
				imageURLs = string(b)
			}
		}
		listing := &models.Listing{
			ItemID:          it.ItemID,
			Title:           it.Title,
			Description:     it.Description,
			Price:           it.Price,
			OriginalPrice:   it.OriginalPrice,
			WantCount:       it.WantCount,
			BrowseCount:     it.BrowseCount,
			CollectCount:    it.CollectCount,
			Location:        it.Location,
			SellerNick:      it.SellerNick,
			SellerID:        it.SellerID,
			ImageURL:        it.ImageURL,
			ImageURLs:       imageURLs,
			ItemURL:         it.ItemURL,
			Category:        it.Category,
			ConditionLabel:  it.Condition,
			Keyword:         keyword,
			PublishedAt:     it.PublishedAt,
			DetailFetchedAt: it.DetailFetchedAt,
		}
		saved, isNew, err := models.Listing{}.UpsertByItemID(s.db.WithContext(ctx), listing)
		if err != nil {
			logger.Lg.Warn("upsert listing failed", zap.String("itemId", it.ItemID), zap.Error(err))
			continue
		}
		if isNew {
			created++
		} else {
			updated++
		}
		_ = s.db.WithContext(ctx).Create(&models.ListingSnapshot{
			ListingID: saved.ID,
			ItemID:    saved.ItemID,
			Price:     saved.Price,
			WantCount: saved.WantCount,
			Heat:      saved.Heat,
			ScanRunID: run.ID,
		}).Error
	}
	return created, updated
}

func (s *Service) bumpWatchSchedule(ctx context.Context, watch *models.Watch, at time.Time) {
	if watch == nil {
		return
	}
	interval := watch.IntervalSec
	if interval < 60 {
		interval = 60
	}
	next := at.Add(time.Duration(interval) * time.Second)
	watch.LastScannedAt = &at
	watch.NextScanAt = &next
	_ = s.db.WithContext(ctx).Save(watch).Error
}

func (s *Service) failRun(ctx context.Context, run *models.ScanRun, watch *models.Watch, cause error) {
	finished := time.Now()
	run.Status = models.ScanStatusFailed
	run.ErrorMessage = cause.Error()
	run.FinishedAt = &finished
	_ = s.db.WithContext(ctx).Save(run).Error
	if watch != nil {
		interval := watch.IntervalSec
		if interval < 60 {
			interval = 60
		}
		next := finished.Add(time.Duration(interval) * time.Second)
		watch.NextScanAt = &next
		_ = s.db.WithContext(ctx).Save(watch).Error
	}
	s.publish(ctx, constants.EventRadarScanFailed, map[string]any{
		"runId": run.ID, "error": cause.Error(),
	})
}

// ReportForKeyword builds a market report from stored listings.
func (s *Service) ReportForKeyword(ctx context.Context, keyword string, limit int) (MarketReport, error) {
	return s.buildReport(ctx, keyword, limit, 15)
}

// ScanDueWatches enqueues up to limit due watches (async).
func (s *Service) ScanDueWatches(ctx context.Context, limit int) (int, error) {
	if s.db == nil {
		return 0, fmt.Errorf("database not configured")
	}
	if limit <= 0 {
		limit = 5
	}
	watches, err := models.Watch{}.DueWatches(s.db.WithContext(ctx), time.Now(), limit)
	if err != nil {
		return 0, err
	}
	ok := 0
	for _, w := range watches {
		if _, err := s.StartWatchScan(ctx, w.ID); err != nil {
			logger.Lg.Warn("due watch enqueue failed", zap.Uint("watchId", w.ID), zap.Error(err))
			continue
		}
		ok++
	}
	return ok, nil
}

// GetScanRun loads a scan run by id.
func (s *Service) GetScanRun(ctx context.Context, id uint) (*models.ScanRun, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}
	var run models.ScanRun
	if err := s.db.WithContext(ctx).First(&run, id).Error; err != nil {
		return nil, err
	}
	return &run, nil
}
