// Copyright (c) 2026 lingbyte. All rights reserved.

package watch

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/LingByte/TorpedoDetect/internal/models"
	"github.com/LingByte/TorpedoDetect/internal/radar/goofish"
	"github.com/LingByte/TorpedoDetect/internal/service/crawler"
	"github.com/LingByte/TorpedoDetect/internal/service/crawler/crawl"
	"github.com/LingByte/TorpedoDetect/internal/service/crawler/radarstore"
	"github.com/LingByte/TorpedoDetect/internal/service/crawler/workpool"
	"github.com/LingByte/TorpedoDetect/pkg/common/eventbus"
	"github.com/LingByte/TorpedoDetect/pkg/common/logger"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

var (
	// ErrPoolFull is returned when the crawl work queue rejects the job.
	ErrPoolFull = workpool.ErrQueueFull
	// ErrInflight means the same watch already has a scan queued/running.
	ErrInflight = errors.New("该关注正在扫描中，请稍候")
)

// Options configures the watch scan facade.
type Options struct {
	DB         *gorm.DB
	Sessions   *goofish.Pool
	Events     eventbus.Bus
	Crawler    *crawler.Service
	Store      *radarstore.Store
	CrawlDeps  crawl.Deps // fallback for non-watch jobs
	MaxEnrich  int
	MaxWorkers int
}

// Service is the Watch/ScanRun control plane backed by crawler workpool.
type Service struct {
	db         *gorm.DB
	sessions   *goofish.Pool
	events     eventbus.Bus
	crawl      *crawler.Service
	store      *radarstore.Store
	crawlDeps  crawl.Deps
	maxEnrich  int
	maxWorkers int

	mu       sync.Mutex
	inflight map[uint]struct{}
}

// New builds a watch Service. BindCrawler before StartWatchScan (crawler needs Handler first).
func New(opt Options) *Service {
	maxEnrich := opt.MaxEnrich
	if maxEnrich <= 0 {
		maxEnrich = 30
	}
	maxWorkers := opt.MaxWorkers
	if maxWorkers < 1 {
		maxWorkers = 1
	}
	return &Service{
		db:         opt.DB,
		sessions:   opt.Sessions,
		events:     opt.Events,
		crawl:      opt.Crawler,
		store:      opt.Store,
		crawlDeps:  opt.CrawlDeps,
		maxEnrich:  maxEnrich,
		maxWorkers: maxWorkers,
		inflight:   make(map[uint]struct{}),
	}
}

// BindCrawler attaches the crawl control plane (call after crawler.New with this Handler).
func (s *Service) BindCrawler(c *crawler.Service) {
	if s != nil {
		s.crawl = c
	}
}

// Handler returns a workpool.TaskHandler for crawler.Deps.Handler.
func (s *Service) Handler() workpool.TaskHandler {
	return s.Serve
}

// Serve dispatches watch composite jobs or falls back to crawl.Pipeline.
func (s *Service) Serve(ctx context.Context, job *workpool.Job, log workpool.TaskLogger) error {
	if IsWatchJob(job) {
		return s.runWatchJob(ctx, job, log)
	}
	return crawl.Run(ctx, job, log, s.crawlDeps)
}

// StartWatchScan enqueues an async watch scan and returns a pending ScanRun.
func (s *Service) StartWatchScan(ctx context.Context, watchID uint) (*models.ScanRun, error) {
	if s == nil || s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}
	watch, err := models.Watch{}.FindByID(s.db.WithContext(ctx), watchID)
	if err != nil {
		return nil, err
	}

	s.mu.Lock()
	if _, ok := s.inflight[watchID]; ok {
		s.mu.Unlock()
		return nil, ErrInflight
	}
	s.inflight[watchID] = struct{}{}
	s.mu.Unlock()

	if s.crawl == nil {
		s.clearInflight(watchID)
		return nil, fmt.Errorf("crawler service not configured")
	}
	if s.sessions == nil {
		s.clearInflight(watchID)
		return nil, goofish.ErrNotLoggedIn
	}
	if !s.sessions.HasAvailable() {
		lease, err := s.sessions.Acquire(ctx)
		if err != nil {
			s.clearInflight(watchID)
			return nil, err
		}
		lease.Release()
	}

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
	s.bumpWatchSchedule(ctx, watch, now)

	job := workpool.Job{
		ID:     fmt.Sprintf("scan-%d", run.ID),
		Target: watch.Keyword,
	}
	setWatchMeta(&job, watch.ID, run.ID)
	if watch.Pages > 0 {
		job.Meta[crawl.MetaPages] = strconvItoa(watch.Pages)
	}
	if watch.MinPrice != nil {
		job.Meta[radarstore.MetaKeyMinPrice] = formatFloat(*watch.MinPrice)
	}
	if watch.MaxPrice != nil {
		job.Meta[radarstore.MetaKeyMaxPrice] = formatFloat(*watch.MaxPrice)
	}

	if _, err := s.crawl.EnqueueContext(ctx, job); err != nil {
		finished := time.Now()
		run.Status = models.ScanStatusFailed
		run.ErrorMessage = goofish.UserMessage(err)
		if errors.Is(err, workpool.ErrQueueFull) || errors.Is(err, workpool.ErrOverflowFull) {
			run.ErrorMessage = ErrPoolFull.Error()
			err = ErrPoolFull
		}
		run.FinishedAt = &finished
		_ = s.db.WithContext(ctx).Save(run).Error
		s.clearInflight(watchID)
		return nil, err
	}

	if logger.Lg != nil {
		h := s.crawl.Health()
		logger.Lg.Info("watch scan enqueued",
			zap.Uint("runId", run.ID),
			zap.Uint("watchId", watch.ID),
			zap.Int("queueLen", h.QueueLen),
			zap.Int("queueCap", h.QueueCap),
		)
	}
	return run, nil
}

// GetScanRun loads a scan run by id.
func (s *Service) GetScanRun(ctx context.Context, id uint) (*models.ScanRun, error) {
	if s == nil || s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}
	var run models.ScanRun
	if err := s.db.WithContext(ctx).First(&run, id).Error; err != nil {
		return nil, err
	}
	return &run, nil
}

// ScanDueWatches enqueues up to limit due watches.
func (s *Service) ScanDueWatches(ctx context.Context, limit int) (int, error) {
	if s == nil || s.db == nil {
		return 0, fmt.Errorf("database not configured")
	}
	if limit <= 0 {
		limit = 5
	}
	watches, err := models.Watch{}.DueWatches(s.db.WithContext(ctx), time.Now(), limit)
	if err != nil {
		return 0, err
	}
	if s.sessions == nil || !s.sessions.HasAvailable() {
		if logger.Lg != nil {
			logger.Lg.Debug("due scans skipped: no available goofish session")
		}
		return 0, nil
	}
	ok := 0
	for _, w := range watches {
		if _, err := s.StartWatchScan(ctx, w.ID); err != nil {
			if errors.Is(err, ErrInflight) || errors.Is(err, ErrPoolFull) || strings.Contains(err.Error(), "正在扫描中") {
				if logger.Lg != nil {
					logger.Lg.Debug("due watch skipped", zap.Uint("watchId", w.ID), zap.Error(err))
				}
				continue
			}
			if errors.Is(err, goofish.ErrNotLoggedIn) || goofish.IsRiskErr(err) {
				if logger.Lg != nil {
					logger.Lg.Debug("due watch skipped (session)", zap.Uint("watchId", w.ID), zap.Error(err))
				}
				continue
			}
			if logger.Lg != nil {
				logger.Lg.Warn("due watch enqueue failed", zap.Uint("watchId", w.ID), zap.Error(err))
			}
			continue
		}
		ok++
	}
	return ok, nil
}

// SyncWorkers raises crawler workers up to min(maxWorkers, enabled sessions).
func (s *Service) SyncWorkers() {
	if s == nil || s.crawl == nil {
		return
	}
	n := s.maxWorkers
	if s.sessions != nil {
		if en := s.sessions.CountEnabled(); en > 0 && n > en {
			n = en
		}
	}
	s.crawl.EnsureWorkers(n)
}

// HealthSnapshot exposes queue/session diagnostics for /status and /ready.
func (s *Service) HealthSnapshot() map[string]any {
	out := map[string]any{
		"collector": "goofish",
		"workers":   0,
		"queued":    0,
		"queueCap":  0,
	}
	if s != nil && s.crawl != nil {
		h := s.crawl.Health()
		out["workers"] = h.WorkersAlive
		out["queued"] = h.QueueLen
		out["queueCap"] = h.QueueCap
		out["workersRunning"] = h.WorkersRunning
		out["paused"] = h.Paused
		out["running"] = h.Running
	}
	if s != nil && s.sessions != nil {
		out["sessionsEnabled"] = s.sessions.CountEnabled()
		out["sessionsAvailable"] = s.sessions.CountAvailable()
		out["hasAvailable"] = s.sessions.HasAvailable()
	}
	s.mu.Lock()
	out["inflight"] = len(s.inflight)
	s.mu.Unlock()
	return out
}

// FailOrphanedScans marks non-terminal ScanRuns as failed (startup/shutdown).
func (s *Service) FailOrphanedScans(ctx context.Context, reason string) {
	if s == nil || s.db == nil {
		return
	}
	finished := time.Now()
	res := s.db.WithContext(ctx).Model(&models.ScanRun{}).
		Where("status IN ?", []string{
			models.ScanStatusPending,
			models.ScanStatusRunning,
			models.ScanStatusEnriching,
		}).
		Updates(map[string]any{
			"status":        models.ScanStatusFailed,
			"error_message": reason,
			"finished_at":   finished,
		})
	if res.Error != nil && logger.Lg != nil {
		logger.Lg.Warn("fail orphaned scans", zap.Error(res.Error))
	} else if res.RowsAffected > 0 && logger.Lg != nil {
		logger.Lg.Info("orphaned scan runs marked failed", zap.Int64("count", res.RowsAffected))
	}
}

func (s *Service) clearInflight(watchID uint) {
	s.mu.Lock()
	delete(s.inflight, watchID)
	s.mu.Unlock()
}

func (s *Service) bumpWatchSchedule(ctx context.Context, watch *models.Watch, at time.Time) {
	if watch == nil || s.db == nil {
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

func strconvItoa(n int) string {
	return strconv.Itoa(n)
}

func formatFloat(f float64) string {
	return strconv.FormatFloat(f, 'f', -1, 64)
}
