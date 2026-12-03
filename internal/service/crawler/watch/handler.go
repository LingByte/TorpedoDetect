// Copyright (c) 2026 lingbyte. All rights reserved.

package watch

import (
	"context"
	"fmt"
	"time"

	"github.com/LingByte/TorpedoDetect/internal/constants"
	"github.com/LingByte/TorpedoDetect/internal/models"
	"github.com/LingByte/TorpedoDetect/internal/radar/collect"
	"github.com/LingByte/TorpedoDetect/internal/radar/goofish"
	"github.com/LingByte/TorpedoDetect/internal/service/crawler/radarstore"
	"github.com/LingByte/TorpedoDetect/internal/service/crawler/workpool"
	"github.com/LingByte/TorpedoDetect/pkg/common/eventbus"
	"github.com/LingByte/TorpedoDetect/pkg/common/logger"
	"go.uber.org/zap"
)

func (s *Service) runWatchJob(ctx context.Context, job *workpool.Job, log workpool.TaskLogger) error {
	runID := radarstore.MetaRunID(job)
	watchID := radarstore.MetaWatchIDUint(job)
	defer s.clearInflight(watchID)

	ctx, cancel := context.WithTimeout(ctx, 12*time.Minute)
	defer cancel()

	defer func() {
		if r := recover(); r != nil {
			var run models.ScanRun
			if s.db != nil && s.db.WithContext(ctx).First(&run, runID).Error == nil {
				s.failRun(ctx, &run, nil, fmt.Errorf("%w: panic: %v", goofish.ErrBrowser, r))
			}
		}
	}()

	if log != nil {
		log.Info(fmt.Sprintf("watch scan start run=%d watch=%d", runID, watchID))
	}

	var run models.ScanRun
	if err := s.db.WithContext(ctx).First(&run, runID).Error; err != nil {
		if logger.Lg != nil {
			logger.Lg.Warn("scan job missing run", zap.Uint("runId", runID), zap.Error(err))
		}
		return err
	}
	watch, err := models.Watch{}.FindByID(s.db.WithContext(ctx), run.WatchID)
	if err != nil {
		s.failRun(ctx, &run, nil, err)
		return err
	}

	if s.sessions == nil {
		s.failRun(ctx, &run, watch, goofish.ErrNotLoggedIn)
		return goofish.ErrNotLoggedIn
	}
	lease, err := s.sessions.Acquire(ctx)
	if err != nil {
		s.failRun(ctx, &run, watch, err)
		return err
	}
	defer lease.Release()

	col := goofish.NewCollector(lease.Session)
	col.MaxEnrich = s.maxEnrich

	now := time.Now()
	run.Status = models.ScanStatusRunning
	run.StartedAt = &now
	_ = s.db.WithContext(ctx).Save(&run).Error
	s.publish(ctx, constants.EventRadarScanStarted, map[string]any{
		"runId": run.ID, "watchId": watch.ID, "keyword": watch.Keyword, "sessionId": lease.ID,
	})

	items, err := col.Search(ctx, collect.Query{
		Keyword:  watch.Keyword,
		Pages:    watch.Pages,
		MinPrice: watch.MinPrice,
		MaxPrice: watch.MaxPrice,
	})
	if err != nil {
		s.failRun(ctx, &run, watch, err)
		return err
	}

	created, updated := 0, 0
	if s.store != nil {
		created, updated = s.store.PersistItems(ctx, watch.Keyword, run.ID, items, false)
		s.store.ReconcileDelist(ctx, watch.ID, run.ID, now, items)
	}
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

	enrichCtx, enrichCancel := context.WithTimeout(ctx, 8*time.Minute)
	defer enrichCancel()
	enriched := 0
	err = col.EnrichDetails(enrichCtx, items, func(it collect.Item, index, total int, ok bool) {
		if !ok {
			return
		}
		enriched++
		if s.store != nil {
			_, _ = s.store.PersistItems(ctx, watch.Keyword, run.ID, []collect.Item{it}, true)
		}
		if logger.Lg != nil {
			logger.Lg.Info("watch detail persisted",
				zap.Uint("runId", run.ID),
				zap.String("itemId", it.ItemID),
				zap.Int("index", index+1),
				zap.Int("total", total),
				zap.Int("descLen", len([]rune(it.Description))),
				zap.Int("want", it.WantCount),
			)
		}
	})
	finished := time.Now()
	partial := err != nil || (len(items) > 0 && enriched == 0)
	if partial {
		run.Status = models.ScanStatusPartial
		if err != nil {
			run.ErrorMessage = fmt.Sprintf("列表已入库；详情补全未完成（已写入 %d 条）：%s", enriched, goofish.UserMessage(err))
		} else {
			run.ErrorMessage = "列表已入库；详情接口未写入任何正文（可能风控或 tab 超时）"
		}
		if logger.Lg != nil {
			logger.Lg.Warn("detail enrich partial",
				zap.Uint("runId", run.ID), zap.Error(err), zap.Int("enriched", enriched))
		}
	} else {
		run.Status = models.ScanStatusSuccess
		run.ErrorMessage = ""
	}
	run.FinishedAt = &finished
	_ = s.db.WithContext(ctx).Save(&run).Error
	s.bumpWatchSchedule(ctx, watch, finished)
	s.publish(ctx, constants.EventRadarScanFinished, map[string]any{
		"runId": run.ID, "watchId": watch.ID, "created": created, "updated": updated,
		"enriched": enriched, "partial": partial,
	})
	if log != nil {
		log.Info(fmt.Sprintf("watch scan done status=%s enriched=%d", run.Status, enriched))
	}
	// Partial enrich is a completed job from workpool's view.
	return nil
}

func (s *Service) failRun(ctx context.Context, run *models.ScanRun, watch *models.Watch, cause error) {
	finished := time.Now()
	userMsg := goofish.UserMessage(cause)
	run.Status = models.ScanStatusFailed
	run.ErrorMessage = userMsg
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
		"runId": run.ID, "error": userMsg, "cause": cause.Error(),
	})
}

func (s *Service) publish(ctx context.Context, name string, payload map[string]any) {
	if s == nil || s.events == nil {
		return
	}
	_ = s.events.Publish(ctx, eventbus.New(name, payload))
}
