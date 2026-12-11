// Copyright (c) 2026 lingbyte. All rights reserved.

package handlers

import (
	"sync"
	"time"

	"github.com/LingByte/TorpedoDetect/internal/configs"
	"github.com/LingByte/TorpedoDetect/pkg/apidocs/humax"
	"github.com/LingByte/TorpedoDetect/pkg/workpool"
	"github.com/danielgtaylor/huma/v2"
	"github.com/gin-gonic/gin"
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
	startTime time.Time

	loginMu  sync.Mutex
	logins   map[uint]*sessionLoginJob
	healthMu sync.Mutex
	healths  map[uint]*sessionHealthJob
}

// New creates a new Handlers instance.
func New(cfg *configs.Config, info AppInfo, db *gorm.DB) *Handlers {
	h := &Handlers{
		cfg:       cfg,
		info:      info,
		db:        db,
		startTime: time.Now(),
		logins:    map[uint]*sessionLoginJob{},
		healths:   map[uint]*sessionHealthJob{},
	}
	if db != nil {
		if store, err := workpool.NewGormStore(db); err == nil {
			h.jobs = store
		}
	}
	return h
}

// Register registers system + Session + Job routes via humax.Group (Gin + OpenAPI docs).
func (h *Handlers) Register(engine *gin.Engine, api huma.API) {
	r := humax.NewGroup(api, engine, "")
	r.GET("/health", h.Health)
	r.GET("/live", h.Liveness)
	r.GET("/ready", h.Readiness)
	r.GET("/api/v1/version", h.Version)

	s := humax.NewGroup(api, engine, "/api/v1/sessions")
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

	j := humax.NewGroup(api, engine, "/api/v1/jobs")
	j.GET("", h.ListJobs)
	j.POST("", h.CreateJob)
	j.DELETE("/by-status", h.DeleteJobsByStatus)
	j.GET("/:id", h.GetJob)
	j.PATCH("/:id", h.UpdateJob)
	j.DELETE("/:id", h.DeleteJob)
	j.GET("/:id/logs", h.ListJobLogs)
	j.DELETE("/:id/logs", h.DeleteJobLogs)
}
