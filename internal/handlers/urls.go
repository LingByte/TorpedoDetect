// Copyright (c) 2026 lingbyte. All rights reserved.

package handlers

import (
	"time"

	"github.com/LingByte/TorpedoDetect/internal/configs"
	"github.com/LingByte/TorpedoDetect/pkg/apidocs/humax"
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
	startTime time.Time
}

// New creates a new Handlers instance.
func New(cfg *configs.Config, info AppInfo, db *gorm.DB) *Handlers {
	return &Handlers{
		cfg:       cfg,
		info:      info,
		db:        db,
		startTime: time.Now(),
	}
}

// Register registers system routes via humax.Group (Gin + OpenAPI docs).
func (h *Handlers) Register(engine *gin.Engine, api huma.API) {
	r := humax.NewGroup(api, engine, "")
	r.GET("/health", h.Health)
	r.GET("/live", h.Liveness)
	r.GET("/ready", h.Readiness)
	r.GET("/api/v1/version", h.Version)
}
