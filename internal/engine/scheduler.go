// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package engine

import (
	"context"
	"time"

	"go.uber.org/zap"
)

// StartScheduler runs a background loop: due MerchantFollow Scout、due Watch、待详情 enrich。
// 有就绪 Session 时才会真正采到货；无会话则入队失败/等待，不阻塞进程。
func (ap *AgentPools) StartScheduler(parent context.Context) {
	if ap == nil {
		return
	}
	interval := 60 * time.Second
	scoutLimit := 3
	watchLimit := 2
	enrichLimit := 10
	if ap.cfg != nil {
		if !ap.cfg.Radar.SchedulerEnabled {
			if ap.log != nil {
				ap.log.Info("radar scheduler disabled")
			}
			return
		}
		if d, err := time.ParseDuration(ap.cfg.Radar.SchedulerInterval); err == nil && d > 0 {
			interval = d
		}
		if ap.cfg.Radar.SchedulerScoutLimit > 0 {
			scoutLimit = ap.cfg.Radar.SchedulerScoutLimit
		}
		if ap.cfg.Radar.SchedulerWatchLimit > 0 {
			watchLimit = ap.cfg.Radar.SchedulerWatchLimit
		}
		if ap.cfg.Radar.SchedulerEnrichLimit > 0 {
			enrichLimit = ap.cfg.Radar.SchedulerEnrichLimit
		}
	}

	ap.mu.Lock()
	if ap.schedCancel != nil {
		ap.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(parent)
	ap.schedCancel = cancel
	ap.mu.Unlock()

	if ap.log != nil {
		ap.log.Info("radar scheduler started",
			zap.Duration("interval", interval),
			zap.Int("scoutLimit", scoutLimit),
			zap.Int("watchLimit", watchLimit),
			zap.Int("enrichLimit", enrichLimit))
	}

	go func() {
		// 稍等池就绪后再第一轮
		timer := time.NewTimer(5 * time.Second)
		defer timer.Stop()
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
				ap.runSchedulerTick(ctx, scoutLimit, watchLimit, enrichLimit)
			case <-ticker.C:
				ap.runSchedulerTick(ctx, scoutLimit, watchLimit, enrichLimit)
			}
		}
	}()
}

func (ap *AgentPools) stopScheduler() {
	if ap == nil {
		return
	}
	ap.mu.Lock()
	cancel := ap.schedCancel
	ap.schedCancel = nil
	ap.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (ap *AgentPools) runSchedulerTick(ctx context.Context, scoutLimit, watchLimit, enrichLimit int) {
	if ap == nil {
		return
	}
	tracks, err := ap.EnqueueDueTracks(ctx, 2)
	if err != nil && ap.log != nil {
		ap.log.Warn("scheduler track", zap.Error(err))
	}
	scouts, err := ap.EnqueueDueScouts(ctx, scoutLimit)
	if err != nil && ap.log != nil {
		ap.log.Warn("scheduler scout", zap.Error(err))
	}
	watches, err := ap.EnqueueDueWatches(ctx, watchLimit)
	if err != nil && ap.log != nil {
		ap.log.Warn("scheduler watch", zap.Error(err))
	}
	enrichID := ""
	if enrichLimit > 0 {
		if id, err := ap.EnqueueEnrichPending(ctx, enrichLimit); err != nil {
			if ap.log != nil {
				ap.log.Debug("scheduler enrich skip", zap.Error(err))
			}
		} else {
			enrichID = id
		}
	}
	if ap.log != nil && (tracks > 0 || scouts > 0 || watches > 0 || enrichID != "") {
		ap.log.Info("scheduler tick",
			zap.Int("tracks", tracks),
			zap.Int("scouts", scouts),
			zap.Int("watches", watches),
			zap.String("enrichJob", enrichID))
	}
}
