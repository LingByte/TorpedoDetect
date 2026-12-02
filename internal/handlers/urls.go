// Copyright (c) 2026 lingbyte. All rights reserved.

package handlers

import (
	"time"

	"github.com/LingByte/TorpedoDetect/internal/configs"
	"github.com/LingByte/TorpedoDetect/internal/radar"
	"github.com/LingByte/TorpedoDetect/internal/radar/goofish"
	"github.com/LingByte/TorpedoDetect/pkg/apidocs/humax"
	"github.com/LingByte/TorpedoDetect/pkg/common/jwtutil"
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
	JWTAuth *jwtutil.Auth
}

// Handlers is the HTTP handler collection.
// Storage/cache/lock/retry are accessed via pkg/ package-level singletons.
type Handlers struct {
	cfg       *configs.Config
	info      AppInfo
	db        *gorm.DB
	radar     *radar.Service
	goofish   *goofish.Session
	startTime time.Time
	jwtAuth   *jwtutil.Auth
}

// New creates a new Handlers instance.
func New(cfg *configs.Config, info AppInfo, db *gorm.DB, radarSvc *radar.Service, gf *goofish.Session) *Handlers {
	return &Handlers{
		cfg:       cfg,
		info:      info,
		db:        db,
		radar:     radarSvc,
		goofish:   gf,
		startTime: time.Now(),
		jwtAuth:   info.JWTAuth,
	}
}

// Register registers all routes via humax.Group (Gin + OpenAPI docs).
func (h *Handlers) Register(engine *gin.Engine, api huma.API) {
	r := humax.NewGroup(api, engine, "")
	h.registerRoutes(r)
}

// registerRoutes registers all route groups.
func (h *Handlers) registerRoutes(r *humax.Group) {
	h.registerSystemRoutes(r)
	h.registerAuthRoutes(r)
	h.registerUserRoutes(r)
	h.registerFileRoutes(r)
	h.registerRadarRoutes(r)
}

// registerRadarRoutes registers Xianyu radar endpoints.
func (h *Handlers) registerRadarRoutes(r *humax.Group) {
	radarGroup := r.Group("/api/v1/radar")
	{
		radarGroup.GET("/status", h.RadarStatus)
		radarGroup.GET("/report", h.MarketReport)
		radarGroup.GET("/session", h.GetGoofishSession)
		radarGroup.POST("/session/login", h.LoginGoofishSession)
		radarGroup.DELETE("/session", h.ClearGoofishSession)

		radarGroup.GET("/watches", h.ListWatches)
		radarGroup.POST("/watches", h.CreateWatch)
		radarGroup.GET("/watches/:id", h.GetWatch)
		radarGroup.PUT("/watches/:id", h.UpdateWatch)
		radarGroup.DELETE("/watches/:id", h.DeleteWatch)
		radarGroup.POST("/watches/:id/scan", h.ScanWatch)

		radarGroup.GET("/listings", h.ListListings)
		radarGroup.GET("/listings/:id", h.GetListing)

		radarGroup.GET("/scans", h.ListScans)
	}
}

// registerSystemRoutes registers public system endpoints (health, version).
func (h *Handlers) registerSystemRoutes(r *humax.Group) {
	r.GET("/health", h.Health)
	r.GET("/live", h.Liveness)
	r.GET("/ready", h.Readiness)
	r.GET("/api/v1/version", h.Version)
}

// registerAuthRoutes registers public auth endpoints (login, refresh).
func (h *Handlers) registerAuthRoutes(r *humax.Group) {
	auth := r.Group("/api/v1/auth")
	{
		auth.POST("/login", h.Login)
		auth.POST("/refresh", h.Refresh)
	}
}

// registerUserRoutes registers user registration (public) + user CRUD endpoints.
func (h *Handlers) registerUserRoutes(r *humax.Group) {
	// Public registration
	r.POST("/api/v1/register", h.RegisterUser)

	// User CRUD
	users := r.Group("/api/v1/users")
	{
		users.GET("", h.ListUsers)
		users.GET("/:id", h.GetUser)
		users.POST("", h.CreateUser)
		users.PUT("/:id", h.UpdateUser)
		users.PUT("/:id/password", h.ChangePassword)
		users.DELETE("/:id", h.DeleteUser)
	}
}

// registerFileRoutes registers file upload/download/delete endpoints.
func (h *Handlers) registerFileRoutes(r *humax.Group) {
	files := r.Group("/api/v1/files")
	{
		files.POST("/upload", h.UploadFile)
		files.GET("/:key", h.DownloadFile)
		files.DELETE("/:key", h.DeleteFile)
	}
}
