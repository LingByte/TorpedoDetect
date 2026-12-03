// Copyright (c) 2026 lingbyte. All rights reserved.

package handlers

import (
	"time"

	"github.com/LingByte/TorpedoDetect/internal/configs"
	localmw "github.com/LingByte/TorpedoDetect/internal/middlewares"
	"github.com/LingByte/TorpedoDetect/internal/radar"
	"github.com/LingByte/TorpedoDetect/internal/radar/goofish"
	"github.com/LingByte/TorpedoDetect/internal/service/crawler/watch"
	"github.com/LingByte/TorpedoDetect/pkg/apidocs/humax"
	"github.com/LingByte/TorpedoDetect/pkg/common/eventbus"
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

// Handlers is the HTTP handler collection.
type Handlers struct {
	cfg       *configs.Config
	info      AppInfo
	db        *gorm.DB
	radar     *radar.Service // reports / AI brief
	scans     *watch.Service // watch scan orchestration
	sessions  *goofish.Pool
	events    eventbus.Bus
	startTime time.Time
}

// New creates a new Handlers instance.
func New(cfg *configs.Config, info AppInfo, db *gorm.DB, radarSvc *radar.Service, scans *watch.Service, sessions *goofish.Pool, events eventbus.Bus) *Handlers {
	return &Handlers{
		cfg:       cfg,
		info:      info,
		db:        db,
		radar:     radarSvc,
		scans:     scans,
		sessions:  sessions,
		events:    events,
		startTime: time.Now(),
	}
}

// Register registers all routes via humax.Group (Gin + OpenAPI docs).
func (h *Handlers) Register(engine *gin.Engine, api huma.API) {
	r := humax.NewGroup(api, engine, "")
	h.registerRoutes(r)
}

func (h *Handlers) registerRoutes(r *humax.Group) {
	h.registerSystemRoutes(r)
	h.registerFileRoutes(r)
	h.registerRadarRoutes(r)
}

func (h *Handlers) registerRadarRoutes(r *humax.Group) {
	radarGroup := r.Group("/api/v1/radar")
	// When apiToken is set, protect the whole radar API surface (reads + writes).
	if h.cfg != nil && h.cfg.Server.APIToken != "" {
		radarGroup.Use(localmw.APIToken(h.cfg.Server.APIToken))
	}
	{
		radarGroup.GET("/status", h.RadarStatus)
		radarGroup.GET("/report", h.MarketReport)
		radarGroup.POST("/opportunity/brief", h.OpportunityBrief)

		radarGroup.GET("/sessions", h.ListSessions)
		radarGroup.GET("/sessions/:id", h.GetSession)
		radarGroup.POST("/sessions", h.CreateSession)
		radarGroup.POST("/sessions/:id/login", h.LoginSession)
		radarGroup.POST("/sessions/:id/resume", h.ResumeSession)
		radarGroup.PUT("/sessions/:id", h.UpdateSession)
		radarGroup.DELETE("/sessions/:id", h.DeleteSession)
		if h.cfg == nil || h.cfg.Radar.DebugDetail {
			radarGroup.GET("/debug/detail", h.ProbeGoofishDetail)
		}

		radarGroup.POST("/watches", h.CreateWatch)
		radarGroup.PUT("/watches/:id", h.UpdateWatch)
		radarGroup.DELETE("/watches/:id", h.DeleteWatch)
		radarGroup.POST("/watches/:id/scan", h.ScanWatch)
		radarGroup.GET("/watches", h.ListWatches)
		radarGroup.GET("/watches/:id", h.GetWatch)

		radarGroup.GET("/listings", h.ListListings)
		radarGroup.GET("/listings/:id", h.GetListing)

		radarGroup.GET("/merchants", h.ListMerchants)
		radarGroup.GET("/merchants/:sellerId", h.GetMerchant)
		radarGroup.GET("/merchants/:sellerId/listings", h.ListMerchantListings)

		radarGroup.GET("/scans", h.ListScans)
		radarGroup.GET("/scans/:id", h.GetScanRun)

		radarGroup.GET("/session", h.GetGoofishSession)
		radarGroup.POST("/session/login", h.LoginGoofishSession)
		radarGroup.DELETE("/session", h.ClearGoofishSession)
	}
}

func (h *Handlers) registerSystemRoutes(r *humax.Group) {
	r.GET("/health", h.Health)
	r.GET("/live", h.Liveness)
	r.GET("/ready", h.Readiness)
	r.GET("/api/v1/version", h.Version)
}

func (h *Handlers) registerFileRoutes(r *humax.Group) {
	files := r.Group("/api/v1/files")
	{
		files.POST("/upload", h.UploadFile)
		files.GET("/:key", h.DownloadFile)
		files.DELETE("/:key", h.DeleteFile)
	}
}
