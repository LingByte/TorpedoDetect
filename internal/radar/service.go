// Copyright (c) 2026 lingbyte. All rights reserved.

package radar

import (
	"context"
	"fmt"
	"time"

	"github.com/LingByte/TorpedoDetect/internal/models"
	"github.com/LingByte/TorpedoDetect/pkg/common"
	"github.com/LingByte/TorpedoDetect/pkg/common/logger"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

const (
	EventScanStarted   = "radar.scan.started"
	EventScanFinished  = "radar.scan.finished"
	EventScanFailed    = "radar.scan.failed"
	defaultBandStep    = 100.0
)

// Service orchestrates watch scanning and market reports.
type Service struct {
	db        *gorm.DB
	collector Collector
}

// NewService creates a radar service. collector must be non-nil (Goofish).
func NewService(db *gorm.DB, collector Collector) *Service {
	return &Service{db: db, collector: collector}
}

// CollectorName returns the active collector backend.
func (s *Service) CollectorName() string {
	if s.collector == nil {
		return "none"
	}
	return s.collector.Name()
}

// RunWatch executes one scan for a watch and persists results.
func (s *Service) RunWatch(ctx context.Context, watchID uint) (*models.ScanRun, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}
	watch, err := models.Watch{}.FindByID(s.db.WithContext(ctx), watchID)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	run := &models.ScanRun{
		WatchID:   watch.ID,
		Keyword:   watch.Keyword,
		Status:    models.ScanStatusRunning,
		StartedAt: &now,
	}
	if err := s.db.WithContext(ctx).Create(run).Error; err != nil {
		return nil, err
	}
	common.Sig().Emit(EventScanStarted, s, run.ID, watch.ID, watch.Keyword)

	items, err := s.collector.Search(ctx, SearchQuery{
		Keyword:  watch.Keyword,
		Pages:    watch.Pages,
		MinPrice: watch.MinPrice,
		MaxPrice: watch.MaxPrice,
	})
	if err != nil {
		s.failRun(ctx, run, watch, err)
		return run, err
	}

	created, updated := 0, 0
	for _, it := range items {
		listing := &models.Listing{
			ItemID:       it.ItemID,
			Title:        it.Title,
			Price:        it.Price,
			WantCount:    it.WantCount,
			BrowseCount:  it.BrowseCount,
			CollectCount: it.CollectCount,
			Location:     it.Location,
			SellerNick:   it.SellerNick,
			SellerID:     it.SellerID,
			ImageURL:     it.ImageURL,
			ItemURL:      it.ItemURL,
			Category:     it.Category,
			Keyword:      watch.Keyword,
			PublishedAt:  it.PublishedAt,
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

	finished := time.Now()
	run.Status = models.ScanStatusSuccess
	run.Fetched = len(items)
	run.CreatedCount = created
	run.UpdatedCount = updated
	run.FinishedAt = &finished
	if err := s.db.WithContext(ctx).Save(run).Error; err != nil {
		return run, err
	}

	interval := watch.IntervalSec
	if interval < 60 {
		interval = 60
	}
	next := finished.Add(time.Duration(interval) * time.Second)
	watch.LastScannedAt = &finished
	watch.NextScanAt = &next
	_ = s.db.WithContext(ctx).Save(watch).Error

	common.Sig().Emit(EventScanFinished, s, run.ID, watch.ID, created, updated)
	return run, nil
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
	common.Sig().Emit(EventScanFailed, s, run.ID, cause.Error())
}

// ReportForKeyword builds a market report from stored listings.
func (s *Service) ReportForKeyword(ctx context.Context, keyword string, limit int) (MarketReport, error) {
	if s.db == nil {
		return MarketReport{Keyword: keyword}, fmt.Errorf("database not configured")
	}
	if limit <= 0 {
		limit = 500
	}
	var listings []models.Listing
	q := s.db.WithContext(ctx).Model(&models.Listing{})
	if keyword != "" {
		like := "%" + keyword + "%"
		q = q.Where("keyword LIKE ? OR title LIKE ?", like, like)
	}
	if err := q.Order("heat DESC").Limit(limit).Find(&listings).Error; err != nil {
		return MarketReport{Keyword: keyword}, err
	}
	return BuildMarketReport(keyword, listings, defaultBandStep, 10), nil
}

// ScanDueWatches runs up to limit due watches.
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
		if _, err := s.RunWatch(ctx, w.ID); err != nil {
			logger.Lg.Warn("due watch scan failed", zap.Uint("watchId", w.ID), zap.Error(err))
			continue
		}
		ok++
	}
	return ok, nil
}
