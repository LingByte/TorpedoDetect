// Copyright (c) 2026 lingbyte. All rights reserved.

package handlers

import (
	"context"
	"sync"
	"time"

	"github.com/LingByte/TorpedoDetect/internal/configs"
	"github.com/LingByte/TorpedoDetect/internal/engine"
	"github.com/LingByte/TorpedoDetect/internal/media"
	"github.com/LingByte/TorpedoDetect/pkg/apidocs/humax"
	"github.com/LingByte/TorpedoDetect/pkg/common/logger"
	"github.com/LingByte/TorpedoDetect/pkg/stores"
	"github.com/LingByte/TorpedoDetect/pkg/workpool"
	"github.com/danielgtaylor/huma/v2"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// AppInfo holds application metadata.
type AppInfo struct {
	Name      string
	Version   string
	BuildTime string
	GitCommit string
}

// Handlers is the HTTP handler collection (thin shell for backend redesign).
type Handlers struct {
	cfg       *configs.Config
	info      AppInfo
	db        *gorm.DB
	jobs      workpool.Store
	pools     *engine.AgentPools
	media     stores.Store
	startTime time.Time

	loginMu  sync.Mutex
	logins   map[uint]*sessionLoginJob
	healthMu sync.Mutex
	healths  map[uint]*sessionHealthJob
}

// New creates a new Handlers instance and starts the three agent workpools.
func New(cfg *configs.Config, info AppInfo, db *gorm.DB) *Handlers {
	h := &Handlers{
		cfg:       cfg,
		info:      info,
		db:        db,
		startTime: time.Now(),
		logins:    map[uint]*sessionLoginJob{},
		healths:   map[uint]*sessionHealthJob{},
	}
	if cfg != nil {
		if st, err := media.OpenStore(cfg.Storage); err != nil {
			if logger.Lg != nil {
				logger.Lg.Warn("object store unavailable", zap.Error(err))
			}
		} else {
			h.media = st
		}
	}
	if db != nil {
		if store, err := workpool.NewGormStore(db); err == nil {
			h.jobs = store
			log := logger.Lg
			if log == nil {
				log = zap.NewNop()
			}
			pools, err := engine.NewAgentPools(cfg, db, store, log)
			if err != nil {
				log.Error("agent pools init failed", zap.Error(err))
			} else {
				h.pools = pools
				if err := h.pools.Start(context.Background()); err != nil {
					log.Error("agent pools start failed", zap.Error(err))
				} else {
					log.Info("agent pools started",
						zap.String("listing", engine.PoolListing),
						zap.String("detail", engine.PoolDetail),
						zap.String("merchant", engine.PoolMerchant))
				}
			}
		}
	}
	return h
}

// StopPools shuts down listing/detail/merchant workpools.
func (h *Handlers) StopPools(ctx context.Context) error {
	if h.pools == nil {
		return nil
	}
	return h.pools.Stop(ctx)
}

// Register registers system + Session + Job + market routes via humax.Group.
func (h *Handlers) Register(engineGin *gin.Engine, api huma.API) {
	r := humax.NewGroup(api, engineGin, "")
	r.GET("/health", h.Health)
	r.GET("/live", h.Liveness)
	r.GET("/ready", h.Readiness)
	r.GET("/api/v1/version", h.Version)

	s := humax.NewGroup(api, engineGin, "/api/v1/sessions")
	s.GET("", h.ListSessions)
	s.POST("", h.CreateSession)
	s.GET("/:id", h.GetSession)
	s.PATCH("/:id", h.UpdateSession)
	s.DELETE("/:id", h.DeleteSession)
	s.POST("/:id/login/qr", h.StartSessionQRLogin)
	s.GET("/:id/login/qr", h.GetSessionQRLogin)
	s.POST("/:id/login/qr/cancel", h.CancelSessionQRLogin)
	s.POST("/:id/health", h.StartSessionHealth)
	s.GET("/:id/health", h.GetSessionHealth)

	j := humax.NewGroup(api, engineGin, "/api/v1/jobs")
	j.GET("", h.ListJobs)
	j.POST("", h.CreateJob)
	j.DELETE("/by-status", h.DeleteJobsByStatus)
	j.GET("/:id", h.GetJob)
	j.PATCH("/:id", h.UpdateJob)
	j.DELETE("/:id", h.DeleteJob)
	j.GET("/:id/logs", h.ListJobLogs)
	j.DELETE("/:id/logs", h.DeleteJobLogs)

	// follows 必须先于 /merchants/:id 注册，避免 "follows" 被当成 id。
	m := humax.NewGroup(api, engineGin, "/api/v1/merchants/follows")
	m.GET("", h.ListMerchantFollows)
	m.POST("", h.CreateMerchantFollow)
	m.POST("/batch-delete", h.BatchDeleteMerchantFollows)
	m.GET("/:id", h.GetMerchantFollow)
	m.PATCH("/:id", h.UpdateMerchantFollow)
	m.DELETE("/:id", h.DeleteMerchantFollow)
	m.POST("/:id/scout", h.ScoutMerchantFollow)

	merchants := humax.NewGroup(api, engineGin, "/api/v1/merchants")
	merchants.GET("", h.ListMerchants)
	merchants.POST("", h.CreateMerchant)
	merchants.POST("/batch-delete", h.BatchDeleteMerchants)
	merchants.GET("/:id", h.GetMerchant)
	merchants.PATCH("/:id", h.UpdateMerchant)
	merchants.DELETE("/:id", h.DeleteMerchant)
	merchants.POST("/:id/fetch", h.FetchMerchantJob)

	tr := humax.NewGroup(api, engineGin, "/api/v1/tracks")
	tr.GET("", h.ListTracks)
	tr.POST("", h.CreateTrack)
	tr.GET("/:id", h.GetTrack)
	tr.PATCH("/:id", h.UpdateTrack)
	tr.DELETE("/:id", h.DeleteTrack)
	tr.POST("/:id/start", h.StartTrack)
	tr.POST("/:id/brief", h.GenerateTrackBrief)

	mk := humax.NewGroup(api, engineGin, "/api/v1/market")
	mk.GET("/listings", h.ListListings)
	mk.POST("/listings", h.CreateListing)
	mk.POST("/listings/batch-delete", h.BatchDeleteListings)
	mk.GET("/listings/:id", h.GetListing)
	mk.PATCH("/listings/:id", h.UpdateListing)
	mk.DELETE("/listings/:id", h.DeleteListing)
	mk.GET("/lexicon", h.ListLexicon)
	mk.POST("/lexicon", h.CreateLexiconTerm)
	mk.POST("/lexicon/batch-delete", h.BatchDeleteLexiconTerms)
	mk.GET("/lexicon/:id", h.GetLexiconTerm)
	mk.PATCH("/lexicon/:id", h.UpdateLexiconTerm)
	mk.DELETE("/lexicon/:id", h.DeleteLexiconTerm)
	mk.GET("/report", h.GetMarketReport)
	mk.GET("/brief", h.GetLatestBrief)
	mk.GET("/briefs", h.ListBriefs)
	mk.POST("/brief", h.GenerateBrief)
	mk.DELETE("/briefs/:id", h.DeleteBrief)
	mk.POST("/cold-start", h.ColdStart)
	mk.POST("/enrich", h.RunEnrich)
	mk.POST("/mirror-backfill", h.MirrorBackfill)
	mk.POST("/rival", h.RunRival)
	mk.GET("/expand", h.ListExpandCandidates)
	mk.POST("/expand/queue", h.QueueExpand)
	mk.POST("/expand/confirm", h.ConfirmExpand)
	mk.POST("/expand/reject", h.RejectExpand)
	mk.GET("/scans", h.ListScanRuns)
	mk.GET("/scans/:id", h.GetScanRun)
	mk.DELETE("/scans/:id", h.DeleteScanRun)
	mk.GET("/pools", h.ListAgentPools)

	w := humax.NewGroup(api, engineGin, "/api/v1/watches")
	w.GET("", h.ListWatches)
	w.POST("", h.CreateWatch)
	w.POST("/promote", h.PromoteWatchFromTerm)
	w.POST("/batch-delete", h.BatchDeleteWatches)
	w.GET("/:id", h.GetWatch)
	w.PATCH("/:id", h.UpdateWatch)
	w.DELETE("/:id", h.DeleteWatch)
	w.POST("/:id/scan", h.ScanWatch)
}
