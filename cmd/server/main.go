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
	"github.com/LingByte/TorpedoDetect/internal/listeners"
	localmw "github.com/LingByte/TorpedoDetect/internal/middlewares"
	"github.com/LingByte/TorpedoDetect/internal/models"
	"github.com/LingByte/TorpedoDetect/internal/notify"
	"github.com/LingByte/TorpedoDetect/internal/radar"
	"github.com/LingByte/TorpedoDetect/internal/radar/goofish"
	"github.com/LingByte/TorpedoDetect/internal/service/crawler"
	cgf "github.com/LingByte/TorpedoDetect/internal/service/crawler/goofish"
	"github.com/LingByte/TorpedoDetect/internal/service/crawler/radarstore"
	"github.com/LingByte/TorpedoDetect/internal/service/crawler/watch"
	"github.com/LingByte/TorpedoDetect/pkg/apidocs"
	"github.com/LingByte/TorpedoDetect/pkg/bootstrap"
	pkgcache "github.com/LingByte/TorpedoDetect/pkg/cache"
	"github.com/LingByte/TorpedoDetect/pkg/common/eventbus"
	"github.com/LingByte/TorpedoDetect/pkg/common/i18n"
	i18ngin "github.com/LingByte/TorpedoDetect/pkg/common/i18n/gin"
	"github.com/LingByte/TorpedoDetect/pkg/common/logger"
	"github.com/LingByte/TorpedoDetect/pkg/common/middleware"
	"github.com/LingByte/TorpedoDetect/pkg/common/response"
	respgin "github.com/LingByte/TorpedoDetect/pkg/common/response/gin"
	pkgfallback "github.com/LingByte/TorpedoDetect/pkg/fallback"
	pkgretry "github.com/LingByte/TorpedoDetect/pkg/retry"
	pkgstorage "github.com/LingByte/TorpedoDetect/pkg/storage"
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

	// Load configuration
	cfg, err := configs.Load("configs/config.yaml")
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to load config: %v\n", err)
		os.Exit(1)
	}

	// Initialize timezone
	logger.InitTimezone(constants.TimezoneShanghai)

	// Initialize logger (zap + lumberjack rotation + sensitive field masking)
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

	// Initialize i18n (multi-language translation)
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
	// Wire i18n resolver into the response package for automatic message translation
	respgin.Resolver = response.ResolverFunc(func(key string, args ...any) string {
		return i18nManager.T(i18nManager.GetDefaultLocale(), key, args...)
	})

	// Create bootstrap application
	appOpts := []bootstrap.Option{
		bootstrap.WithProfile(cfg.App.Environment),
		bootstrap.WithBannerText(info.Name),
		bootstrap.WithShutdownTimeout(15 * time.Second),
	}

	// Database initialization + migration
	var db *gorm.DB
	if cfg.Database.DSN != "" {
		db, err = configs.InitDB(cfg.Database)
		if err != nil {
			logger.Lg.Error("failed to init database", zap.Error(err))
			os.Exit(1)
		}
		migrateModels := []any{
			&models.Watch{},
			&models.Listing{},
			&models.ListingSnapshot{},
			&models.ScanRun{},
			&models.RadarSession{},
			&models.Merchant{},
			&models.MerchantEvent{},
		}
		// Need tables before session pool boots.
		if err := db.AutoMigrate(migrateModels...); err != nil {
			logger.Lg.Error("auto-migrate failed", zap.Error(err))
			os.Exit(1)
		}
		if n, err := models.BackfillMerchantsFromListings(db); err != nil {
			logger.Lg.Warn("merchant backfill failed", zap.Error(err))
		} else if n > 0 {
			logger.Lg.Info("merchant backfill from listings", zap.Int("touched", n))
		}
		if n, err := models.ReconcileNickMerchants(db); err != nil {
			logger.Lg.Warn("merchant nick reconcile failed", zap.Error(err))
		} else if n > 0 {
			logger.Lg.Info("merchant nick→id merged", zap.Int("merged", n))
		}
		if cfg.App.Environment == "dev" || cfg.App.Environment == "test" {
			appOpts = append(appOpts, bootstrap.WithAutoMigrate(db, migrateModels...))
		}
	}

	callInterval, _ := time.ParseDuration(cfg.Radar.CallInterval)
	detailInterval, _ := time.ParseDuration(cfg.Radar.DetailInterval)
	var sessionPool *goofish.Pool
	if db != nil {
		sessionPool, err = radar.BuildSessionPool(db, radar.SessionPoolOptions{
			ProfileDir:     cfg.Radar.ProfileDir,
			Headless:       cfg.Radar.Headless,
			CallInterval:   callInterval,
			DetailInterval: detailInterval,
		})
		if err != nil {
			logger.Lg.Error("failed to init goofish session pool (headless chrome required)", zap.Error(err))
			os.Exit(1)
		}
	}
	// Initialize object storage (local or Qiniu Kodo)
	if err = pkgstorage.InitOptions(pkgstorage.Options{
		Driver:        cfg.Storage.Driver,
		Root:          cfg.Storage.Root,
		Region:        cfg.Storage.Region,
		Endpoint:      cfg.Storage.Endpoint,
		AccessKey:     cfg.Storage.AccessKey,
		SecretKey:     cfg.Storage.SecretKey,
		PublicURLBase: cfg.Storage.PublicURLBase,
		MaxFileSize:   cfg.Storage.MaxFileSize,
		Private:       cfg.Storage.Private,
	}); err != nil {
		logger.Lg.Error("failed to init storage", zap.Error(err))
		os.Exit(1)
	}
	logger.Lg.Info("object storage ready",
		zap.String("driver", cfg.Storage.Driver),
		zap.String("root", cfg.Storage.Root),
		zap.Bool("private", cfg.Storage.Private),
		zap.Bool("mirrorImages", cfg.Storage.MirrorImages),
	)

	// Initialize cache (pkg/cache, default memory backend)
	if err = pkgcache.Init(cfg.Cache.Driver, cfg.Cache.DefaultTTL, cfg.Cache.CleanupInterval); err != nil {
		logger.Lg.Error("failed to init cache", zap.Error(err))
		os.Exit(1)
	}

	// Initialize retry strategy (pkg/retry)
	pkgretry.Init(cfg.Retry.MaxAttempts, cfg.Retry.InitialDelay, cfg.Retry.MaxDelay, cfg.Retry.Factor, cfg.Retry.Jitter)

	// Initialize fallback/degradation strategy (pkg/fallback)
	pkgfallback.Init(cfg.Fallback.Enabled, cfg.Fallback.DefaultMessage, cfg.Fallback.StatusCode)

	// Initialize timeout + circuit breaker manager (ling-base/middleware)
	recoveryTimeout, _ := time.ParseDuration(cfg.CircuitBreaker.RecoveryTimeout)
	middleware.InitTimeoutCircuitManager(
		middleware.TimeoutConfig{
			DefaultTimeout: 30 * time.Second,
			EndpointTimeouts: map[string]time.Duration{
				"/api/v1/radar/watches/":          5 * time.Minute,  // scan + detail enrich under /watches/:id/scan
				"/api/v1/radar/sessions":          45 * time.Second, // login QR / session ops
				"/api/v1/radar/session":           20 * time.Second, // legacy alias
				"/api/v1/radar/debug/detail":      2 * time.Minute,  // live detail probe
				"/api/v1/radar/opportunity/brief": 90 * time.Second, // AI opportunity brief
			},
			FallbackResponse: map[string]interface{}{"error": "service_unavailable", "message": "service temporarily unavailable"},
		},
		middleware.CircuitBreakerConfig{
			FailureThreshold:      cfg.CircuitBreaker.FailureThreshold,
			SuccessThreshold:      3,
			OpenTimeout:           recoveryTimeout,
			MaxConcurrentRequests: cfg.CircuitBreaker.MinRequests,
		},
		true,                       // enableTimeout
		cfg.CircuitBreaker.Enabled, // enableCircuitBreaker
	)

	app := bootstrap.New(info.Name, appOpts...)
	radarSvc := radar.NewService(db) // reports / AI only

	listingStore := radarstore.New(radarstore.Options{
		DB:           db,
		Events:       app.Events(),
		MirrorImages: cfg.Storage.MirrorImages,
		DelistMisses: cfg.Radar.DelistMisses,
	})
	workers := cfg.Radar.ScanWorkers
	if workers < 1 {
		workers = 1
	}
	if sessionPool != nil {
		if n := sessionPool.CountEnabled(); n > 0 && workers > n {
			workers = n
		}
	}
	stack := cgf.NewStackFromPoolDB(sessionPool, db)
	crawlDeps := stack.CrawlDeps()
	crawlDeps.Store = listingStore

	scanSvc := watch.New(watch.Options{
		DB:         db,
		Sessions:   sessionPool,
		Events:     app.Events(),
		Store:      listingStore,
		CrawlDeps:  crawlDeps,
		MaxEnrich:  cfg.Radar.MaxEnrich,
		MaxWorkers: cfg.Radar.ScanWorkers,
	})
	crawlSvc := crawler.New(crawler.Options{
		Workers:   workers,
		QueueSize: cfg.Radar.ScanQueueSize,
	}, crawler.Deps{
		DB:       db,
		Sessions: stack.Sessions,
		Fetcher:  stack.Fetcher,
		Parser:   stack.Parser,
		Risk:     crawlDeps.Risk,
		Store:    listingStore,
		Handler:  scanSvc.Handler(),
	})
	scanSvc.BindCrawler(crawlSvc)

	notifyTimeout, _ := time.ParseDuration(cfg.Notify.Timeout)
	webhook := notify.NewWebhook(notify.WebhookConfig{
		Enabled: cfg.Notify.Enabled,
		URL:     cfg.Notify.WebhookURL,
		Timeout: notifyTimeout,
		Events:  cfg.Notify.Events,
	})
	app.AddInitHook(constants.HookRegisterListeners, func(ctx context.Context) error {
		listeners.Register(app.Events(), webhook)
		return nil
	})

	// Register HTTP server as a lifecycle component
	app.Register("http-server", &httpServerComponent{
		info:        info,
		cfg:         cfg,
		db:          db,
		radar:       radarSvc,
		scans:       scanSvc,
		sessions:    sessionPool,
		events:      app.Events(),
		i18nManager: i18nManager,
	})
	// Register cache as a lifecycle component (graceful shutdown)
	app.Register("cache", &cacheComponent{})
	app.Register("crawler-workpool", &crawlerComponent{crawl: crawlSvc, scans: scanSvc})
	app.Register("watch-scheduler", &watchSchedulerComponent{scans: scanSvc, every: 30 * time.Second})
	if sessionPool != nil {
		app.Register("goofish-session-pool", &goofishPoolComponent{pool: sessionPool})
	}

	// Start (blocks until a shutdown signal is received)
	if err := app.Run(); err != nil {
		logger.Lg.Error("application failed to start", zap.Error(err))
		os.Exit(1)
	}
}

// HTTP server lifecycle component

type httpServerComponent struct {
	info        *handlers.AppInfo
	cfg         *configs.Config
	db          *gorm.DB
	radar       *radar.Service
	scans       *watch.Service
	sessions    *goofish.Pool
	events      eventbus.Bus
	server      *http.Server
	i18nManager *i18n.Manager
}

type goofishPoolComponent struct {
	pool *goofish.Pool
}

func (c *goofishPoolComponent) Start(ctx context.Context) error { return nil }
func (c *goofishPoolComponent) Stop(ctx context.Context) error {
	if c.pool == nil {
		return nil
	}
	return c.pool.Close()
}
func (c *goofishPoolComponent) IsRunning() bool { return c.pool != nil }

type crawlerComponent struct {
	crawl   *crawler.Service
	scans   *watch.Service
	running bool
}

func (c *crawlerComponent) Start(ctx context.Context) error {
	if c.crawl == nil {
		return nil
	}
	if c.scans != nil {
		c.scans.FailOrphanedScans(ctx, "服务重启：扫描任务中断")
	}
	if err := c.crawl.Start(ctx); err != nil {
		return err
	}
	if c.scans != nil {
		c.scans.SyncWorkers()
	}
	c.running = true
	h := c.crawl.Health()
	logger.Lg.Info("crawler workpool ready",
		zap.Int("workers", h.Workers),
		zap.Int("queued", h.QueueLen),
		zap.Int("capacity", h.QueueCap),
	)
	return nil
}

func (c *crawlerComponent) Stop(ctx context.Context) error {
	if c.crawl == nil {
		return nil
	}
	if c.scans != nil {
		c.scans.FailOrphanedScans(ctx, "服务关闭：扫描未完成")
	}
	err := c.crawl.Stop()
	c.running = false
	return err
}

func (c *crawlerComponent) IsRunning() bool { return c.running }

type watchSchedulerComponent struct {
	scans  *watch.Service
	every  time.Duration
	stopCh chan struct{}
	doneCh chan struct{}
}

// cacheComponent wraps the cache as a bootstrap lifecycle component.
type cacheComponent struct{}

func (c *cacheComponent) Start(ctx context.Context) error { return nil }
func (c *cacheComponent) Stop(ctx context.Context) error {
	return pkgcache.Close()
}
func (c *cacheComponent) IsRunning() bool { return true }

func (c *httpServerComponent) Start(ctx context.Context) error {
	// Use Release mode in production
	if c.cfg.App.Environment == "prod" {
		gin.SetMode(gin.ReleaseMode)
	}

	r := gin.New()

	// Global middleware (ling-base/middleware)
	// Order matters: RequestID → Logger → PanicRecovery → CORS
	r.Use(middleware.RequestIDMiddleware())
	r.Use(middleware.LoggerMiddleware(logger.Lg))
	r.Use(middleware.PanicRecovery())
	r.Use(middleware.CORS())
	// i18n middleware (detects language from Accept-Language / query param / cookie)
	r.Use(i18ngin.Middleware(c.i18nManager))
	r.Use(localmw.RateLimit(c.cfg.RateLimit))
	r.Use(middleware.CircuitBreakerMiddleware())
	// Mount apidocs first to get huma.API (for registering routes with OpenAPI docs)
	docsEnabled := c.cfg.Docs.Enabled
	api := apidocs.Mount(r, apidocs.Options{
		Title:       c.info.Name + " API",
		Version:     c.info.Version,
		Description: "TorpedoDetect RESTful API documentation",
		DocsPath:    c.cfg.Docs.Path,
		DarkMode:    c.cfg.Docs.DarkMode,
		EnabledFunc: func() bool { return docsEnabled },
	})

	// Create handlers and register routes (humax.Group: Gin + OpenAPI docs)
	h := handlers.New(c.cfg, *c.info, c.db, c.radar, c.scans, c.sessions, c.events)
	h.Register(r, api)

	// Embedded SPA (built from web/ via vite). Must register after API routes.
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

func (c *httpServerComponent) IsRunning() bool {
	return c.server != nil
}

func (c *watchSchedulerComponent) Start(ctx context.Context) error {
	if c.scans == nil {
		return nil
	}
	if c.every <= 0 {
		c.every = 30 * time.Second
	}
	c.stopCh = make(chan struct{})
	c.doneCh = make(chan struct{})
	go func() {
		defer close(c.doneCh)
		ticker := time.NewTicker(c.every)
		defer ticker.Stop()
		for {
			select {
			case <-c.stopCh:
				return
			case <-ticker.C:
				n, err := c.scans.ScanDueWatches(context.Background(), 3)
				if err != nil {
					logger.Lg.Warn("watch due scan failed", zap.Error(err))
					continue
				}
				if n > 0 {
					logger.Lg.Info("watch due scans enqueued", zap.Int("count", n))
				}
			}
		}
	}()
	logger.Lg.Info("watch scheduler started", zap.Duration("every", c.every))
	return nil
}

func (c *watchSchedulerComponent) Stop(ctx context.Context) error {
	if c.stopCh == nil {
		return nil
	}
	close(c.stopCh)
	select {
	case <-c.doneCh:
	case <-ctx.Done():
	}
	return nil
}

func (c *watchSchedulerComponent) IsRunning() bool {
	return c.stopCh != nil
}
