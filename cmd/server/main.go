// Copyright (c) 2026 lingbyte. All rights reserved.

package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/LingByte/TorpedoDetect/internal/configs"
	"github.com/LingByte/TorpedoDetect/internal/constants"
	"github.com/LingByte/TorpedoDetect/internal/handlers"
	"github.com/LingByte/TorpedoDetect/internal/handlers/webui"
	localmw "github.com/LingByte/TorpedoDetect/internal/middlewares"
	"github.com/LingByte/TorpedoDetect/pkg/apidocs"
	"github.com/LingByte/TorpedoDetect/pkg/bootstrap"
	pkgcache "github.com/LingByte/TorpedoDetect/pkg/cache"
	"github.com/LingByte/TorpedoDetect/pkg/common/i18n"
	i18ngin "github.com/LingByte/TorpedoDetect/pkg/common/i18n/gin"
	"github.com/LingByte/TorpedoDetect/pkg/common/logger"
	"github.com/LingByte/TorpedoDetect/pkg/common/middleware"
	"github.com/LingByte/TorpedoDetect/pkg/common/response"
	respgin "github.com/LingByte/TorpedoDetect/pkg/common/response/gin"
	webembed "github.com/LingByte/TorpedoDetect/web"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// Build metadata (injected via ldflags).
var (
	Version   = "dev"
	BuildTime = "unknown"
	GitCommit = "none"
)

func main() {
	info := &handlers.AppInfo{
		Name:      "TorpedoDetect",
		Version:   Version,
		BuildTime: BuildTime,
		GitCommit: GitCommit,
	}

	cfg, err := configs.Load("configs/config.yaml")
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to load config: %v\n", err)
		os.Exit(1)
	}

	logger.InitTimezone(constants.TimezoneShanghai)
	if err := logger.Init(&logger.LogConfig{
		Level:           cfg.Logging.Level,
		Filename:        cfg.Logging.Filename,
		MaxSize:         cfg.Logging.MaxSize,
		MaxAge:          cfg.Logging.MaxAge,
		MaxBackups:      cfg.Logging.MaxBackups,
		Daily:           cfg.Logging.Daily,
		SensitiveFields: cfg.Logging.SensitiveFields,
	}, cfg.App.Environment); err != nil {
		fmt.Fprintf(os.Stderr, "failed to init logger: %v\n", err)
		os.Exit(1)
	}

	supportedLocales := make([]i18n.Locale, len(cfg.I18n.SupportedLocales))
	for i, loc := range cfg.I18n.SupportedLocales {
		supportedLocales[i] = i18n.Locale(loc)
	}
	i18nManager := i18n.NewManager(&i18n.Config{
		DefaultLocale:    i18n.Locale(cfg.I18n.DefaultLocale),
		SupportedLocales: supportedLocales,
		FallbackLocale:   i18n.Locale(cfg.I18n.FallbackLocale),
		TranslationsPath: cfg.I18n.TranslationsPath,
	})
	respgin.Resolver = response.ResolverFunc(func(key string, args ...any) string {
		return i18nManager.T(i18nManager.GetDefaultLocale(), key, args...)
	})

	appOpts := []bootstrap.Option{
		bootstrap.WithProfile(cfg.App.Environment),
		bootstrap.WithBannerText(info.Name),
		bootstrap.WithShutdownTimeout(15 * time.Second),
	}

	var db *gorm.DB
	if cfg.Database.DSN != "" {
		db, err = configs.InitDB(cfg.Database)
		if err != nil {
			logger.Lg.Error("failed to init database", zap.Error(err))
			os.Exit(1)
		}
		logger.Lg.Info("database connected (no domain models migrated — backend redesign)")
	}

	if err = pkgcache.Init(cfg.Cache.Driver, cfg.Cache.DefaultTTL, cfg.Cache.CleanupInterval); err != nil {
		logger.Lg.Error("failed to init cache", zap.Error(err))
		os.Exit(1)
	}

	recoveryTimeout, _ := time.ParseDuration(cfg.CircuitBreaker.RecoveryTimeout)
	middleware.InitTimeoutCircuitManager(
		middleware.TimeoutConfig{
			DefaultTimeout:   30 * time.Second,
			FallbackResponse: map[string]any{"error": "service_unavailable", "message": "service temporarily unavailable"},
		},
		middleware.CircuitBreakerConfig{
			FailureThreshold:      cfg.CircuitBreaker.FailureThreshold,
			SuccessThreshold:      3,
			OpenTimeout:           recoveryTimeout,
			MaxConcurrentRequests: cfg.CircuitBreaker.MinRequests,
		},
		true,
		cfg.CircuitBreaker.Enabled,
	)

	app := bootstrap.New(info.Name, appOpts...)
	app.Register("http-server", &httpServerComponent{
		info:        info,
		cfg:         cfg,
		db:          db,
		i18nManager: i18nManager,
	})
	app.Register("cache", &cacheComponent{})

	if err := app.Run(); err != nil {
		logger.Lg.Error("application failed to start", zap.Error(err))
		os.Exit(1)
	}
}

type httpServerComponent struct {
	info        *handlers.AppInfo
	cfg         *configs.Config
	db          *gorm.DB
	server      *http.Server
	i18nManager *i18n.Manager
}

type cacheComponent struct{}

func (c *cacheComponent) Start(ctx context.Context) error { return nil }
func (c *cacheComponent) Stop(ctx context.Context) error  { return pkgcache.Close() }
func (c *cacheComponent) IsRunning() bool                 { return true }

func (c *httpServerComponent) Start(ctx context.Context) error {
	if c.cfg.App.Environment == "prod" {
		gin.SetMode(gin.ReleaseMode)
	}

	r := gin.New()
	r.Use(middleware.RequestIDMiddleware())
	r.Use(middleware.LoggerMiddleware(logger.Lg))
	r.Use(middleware.PanicRecovery())
	r.Use(middleware.CORS())
	r.Use(i18ngin.Middleware(c.i18nManager))
	r.Use(localmw.RateLimit(c.cfg.RateLimit))
	r.Use(middleware.CircuitBreakerMiddleware())

	docsEnabled := c.cfg.Docs.Enabled
	api := apidocs.Mount(r, apidocs.Options{
		Title:       c.info.Name + " API",
		Version:     c.info.Version,
		Description: "TorpedoDetect API (backend redesign shell)",
		DocsPath:    c.cfg.Docs.Path,
		DarkMode:    c.cfg.Docs.DarkMode,
		EnabledFunc: func() bool { return docsEnabled },
	})

	h := handlers.New(c.cfg, *c.info, c.db)
	h.Register(r, api)

	if dist, err := webembed.DistFS(); err != nil {
		logger.Lg.Warn("web embed unavailable", zap.Error(err))
	} else if indexHTML, err := webembed.IndexHTML(); err != nil {
		logger.Lg.Warn("web index unavailable", zap.Error(err))
	} else {
		webui.Mount(r, dist, indexHTML)
		logger.Lg.Info("embedded web UI mounted")
	}

	c.server = &http.Server{
		Addr:         fmt.Sprintf(":%d", c.cfg.Server.Port),
		Handler:      r,
		ReadTimeout:  c.cfg.Server.ReadTimeout,
		WriteTimeout: c.cfg.Server.WriteTimeout,
		IdleTimeout:  c.cfg.Server.IdleTimeout,
	}

	go func() {
		logger.Lg.Info("HTTP server started",
			zap.String("addr", c.server.Addr),
			zap.String("version", c.info.Version))
		if err := c.server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Lg.Error("HTTP server error", zap.Error(err))
		}
	}()
	return nil
}

func (c *httpServerComponent) Stop(ctx context.Context) error {
	logger.Lg.Info("shutting down HTTP server...")
	return c.server.Shutdown(ctx)
}

func (c *httpServerComponent) IsRunning() bool { return c.server != nil }
