// Copyright (c) 2026 lingbyte. All rights reserved.

package configs

import (
	"bufio"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

// Config holds all application configuration.
type Config struct {
	Server         ServerConfig         `yaml:"server"`
	Database       DatabaseConfig       `yaml:"database"`
	Redis          RedisConfig          `yaml:"redis"`
	Logging        LoggingConfig        `yaml:"logging"`
	RateLimit      RateLimitConfig      `yaml:"rateLimit"`
	CircuitBreaker CircuitBreakerConfig `yaml:"circuitBreaker"`
	Docs           DocsConfig           `yaml:"docs"`
	JWT            JWTConfig            `yaml:"jwt"`
	I18n           I18nConfig           `yaml:"i18n"`
	Storage        StorageConfig        `yaml:"storage"`
	Cache          CacheConfig          `yaml:"cache"`
	Retry          RetryConfig          `yaml:"retry"`
	Fallback       FallbackConfig       `yaml:"fallback"`
	Radar          RadarConfig          `yaml:"radar"`
	Notify         NotifyConfig         `yaml:"notify"`
	AI             AIConfig             `yaml:"ai"`
	App            AppConfig            `yaml:"app"`
}

// RadarConfig configures Xianyu/Goofish radar collection.
// Goofish 采集一律投递三个独立协程池（listing / detail / merchant），HTTP 不阻塞等待。
// 默认各池 1 worker，降低风控触发概率。
type RadarConfig struct {
	ProfileDir     string `yaml:"profileDir"`     // default/legacy browser profile (migrated into session pool)
	Headless       bool   `yaml:"headless"`       // headless browser for scans
	CallInterval   string `yaml:"callInterval"`   // min gap between search mtop calls
	DetailInterval string `yaml:"detailInterval"` // min gap between detail enrich calls (longer = safer)
	ScanWorkers    int    `yaml:"scanWorkers"`    // legacy; prefer ListWorkers
	ScanQueueSize  int    `yaml:"scanQueueSize"`  // hard queue capacity per pool
	MaxEnrich      int    `yaml:"maxEnrich"`      // max listings to detail-enrich per scan
	DebugDetail    bool   `yaml:"debugDetail"`    // enable GET /debug/detail (default true in dev)
	DelistMisses   int    `yaml:"delistMisses"`   // consecutive keyword misses before delisted event

	// 三池并发（建议保持 1，吃操作 / 易风控）
	ListWorkers     int `yaml:"listWorkers"`     // 商品列表池 workers，默认 1
	DetailWorkers   int `yaml:"detailWorkers"`   // 商品详情池 workers，默认 1
	MerchantWorkers int `yaml:"merchantWorkers"` // 商家信息池 workers，默认 1

	// 冷启动后自动订阅阈值（商家画像）
	AutoFollowMinItems int `yaml:"autoFollowMinItems"` // 在售数下限，默认 5
	AutoFollowMinSold  int `yaml:"autoFollowMinSold"`  // 已售下限，默认 0

	// 后台稳态调度：到期 Scout / Watch / 待详情 enrich
	SchedulerEnabled     bool   `yaml:"schedulerEnabled"`     // 默认 true
	SchedulerInterval    string `yaml:"schedulerInterval"`    // 轮询间隔，默认 60s
	SchedulerScoutLimit  int    `yaml:"schedulerScoutLimit"`  // 每轮最多入队 Scout 数
	SchedulerWatchLimit  int    `yaml:"schedulerWatchLimit"`  // 每轮最多入队盯盘数
	SchedulerEnrichLimit int    `yaml:"schedulerEnrichLimit"` // 每轮待详情 enrich 上限
}

// NotifyConfig pushes merchant activity to an external webhook.
type NotifyConfig struct {
	Enabled    bool     `yaml:"enabled"`
	WebhookURL string   `yaml:"webhookURL"`
	Timeout    string   `yaml:"timeout"` // e.g. 5s
	Events     []string `yaml:"events"`  // empty = all (new_listing, price_drop, delisted)
}

// AIConfig is chat settings for OpportunityBrief / LexiconTerm 抽取。
// Provider: openai（Chat Completions）| anthropic（Messages，含 MiniMax Anthropic 兼容端）。
type AIConfig struct {
	Enabled  bool   `yaml:"enabled"`
	Provider string `yaml:"provider"` // openai | anthropic
	BaseURL  string `yaml:"baseURL"`  // e.g. https://api.openai.com/v1 或 https://api.minimaxi.com/anthropic
	APIKey   string `yaml:"apiKey"`
	Model    string `yaml:"model"`
	Timeout  string `yaml:"timeout"` // e.g. 45s
}

type ServerConfig struct {
	Port         int           `yaml:"port"`
	ReadTimeout  time.Duration `yaml:"readTimeout"`
	WriteTimeout time.Duration `yaml:"writeTimeout"`
	IdleTimeout  time.Duration `yaml:"idleTimeout"`
	APIToken     string        `yaml:"apiToken"` // empty = auth off; Bearer token for radar write/debug
}

type DatabaseConfig struct {
	Driver          string        `yaml:"driver"` // mysql, postgres, sqlite
	DSN             string        `yaml:"dsn"`
	MaxOpenConns    int           `yaml:"maxOpenConns"`
	MaxIdleConns    int           `yaml:"maxIdleConns"`
	ConnMaxLifetime time.Duration `yaml:"connMaxLifetime"`
}

type RedisConfig struct {
	Addr     string `yaml:"addr"`
	Password string `yaml:"password"`
	DB       int    `yaml:"db"`
}

type LoggingConfig struct {
	Level           string `yaml:"level"`
	Filename        string `yaml:"filename"`
	MaxSize         int    `yaml:"maxSize"`
	MaxAge          int    `yaml:"maxAge"`
	MaxBackups      int    `yaml:"maxBackups"`
	Daily           bool   `yaml:"daily"`
	SensitiveFields string `yaml:"sensitiveFields"`
}

type RateLimitConfig struct {
	Enabled bool `yaml:"enabled"`
	RPS     int  `yaml:"rps"`
	Burst   int  `yaml:"burst"`
}

type CircuitBreakerConfig struct {
	Enabled          bool   `yaml:"enabled"`
	FailureThreshold int    `yaml:"failureThreshold"`
	MinRequests      int    `yaml:"minRequests"`
	RecoveryTimeout  string `yaml:"recoveryTimeout"`
}

type DocsConfig struct {
	Enabled    bool   `yaml:"enabled"`
	Path       string `yaml:"path"`
	Theme      string `yaml:"theme"` // scalar, swagger, redoc, stoplight
	DarkMode   bool   `yaml:"darkMode"`
	CDNMode    string `yaml:"cdnMode"`    // public, selfhosted, custom
	CDNBaseURL string `yaml:"cdnBaseUrl"` // base URL for selfhosted mode
}

type JWTConfig struct {
	Enabled    bool   `yaml:"enabled"`
	Secret     string `yaml:"secret"`
	Issuer     string `yaml:"issuer"`
	AccessTTL  string `yaml:"accessTTL"`
	RefreshTTL string `yaml:"refreshTTL"`
}

type I18nConfig struct {
	Enabled          bool     `yaml:"enabled"`
	DefaultLocale    string   `yaml:"defaultLocale"`    // e.g. zh-CN
	SupportedLocales []string `yaml:"supportedLocales"` // supported language list
	FallbackLocale   string   `yaml:"fallbackLocale"`   // fallback language
	TranslationsPath string   `yaml:"translationsPath"` // translation files directory
}

type AppConfig struct {
	Name        string `yaml:"name"`
	Environment string `yaml:"environment"` // dev, test, prod (maps to constants.ENV_DEV / ENV_PROD)
}

// StorageConfig holds object storage configuration (pkg/stores).
// Default backend is local filesystem; switch driver for cloud vendors.
// Prefer env for secrets (do not commit keys).
type StorageConfig struct {
	Driver        string `yaml:"driver"`        // local | kodo | qiniu | s3 | oss | cos | minio | tos | obs | ks3 | …
	Root          string `yaml:"root"`          // local: root directory; cloud: bucket name
	Region        string `yaml:"region"`        // cloud storage region (qiniu: huanan/huabei/…)
	Endpoint      string `yaml:"endpoint"`      // custom endpoint (MinIO / S3-compatible)
	AccessKey     string `yaml:"accessKey"`     // cloud storage AccessKey
	SecretKey     string `yaml:"secretKey"`     // cloud storage SecretKey
	PublicURLBase string `yaml:"publicUrlBase"` // CDN domain, e.g. https://soul.lingecho.com
	MaxFileSize   int64  `yaml:"maxFileSize"`   // max file size in bytes (0 = unlimited)
	Private       bool   `yaml:"private"`       // private bucket → signed download URLs
	MirrorImages  bool   `yaml:"mirrorImages"`  // re-host listing images into object storage
}

// CacheConfig holds cache configuration for pkg/cache.
// Default backend is memory (in-process, zero external dependencies).
type CacheConfig struct {
	Driver          string `yaml:"driver"`          // memory | redis | bigcache | freecache | ristretto
	DefaultTTL      string `yaml:"defaultTTL"`      // default TTL (e.g. 10m, 1h)
	CleanupInterval string `yaml:"cleanupInterval"` // memory: GC interval
	// Redis-specific (empty = reuse top-level redis config)
	RedisAddr     string `yaml:"redisAddr"`
	RedisPassword string `yaml:"redisPassword"`
	RedisDB       int    `yaml:"redisDB"`
}

// RetryConfig holds retry strategy configuration (ling-base/common/retry).
type RetryConfig struct {
	MaxAttempts  int    `yaml:"maxAttempts"`  // max attempts (including the first)
	InitialDelay string `yaml:"initialDelay"` // initial backoff delay
	MaxDelay     string `yaml:"maxDelay"`     // backoff cap
	Factor       string `yaml:"factor"`       // backoff multiplier (e.g. 2.0)
	Jitter       bool   `yaml:"jitter"`       // enable jitter
}

// FallbackConfig holds degradation/fallback configuration.
// When the circuit breaker is open or a remote call fails,
// a fallback response is returned instead of a 5xx error.
type FallbackConfig struct {
	Enabled        bool   `yaml:"enabled"`        // enable fallback
	DefaultMessage string `yaml:"defaultMessage"` // default fallback message
	StatusCode     int    `yaml:"statusCode"`     // default fallback HTTP status code (0 = 503)
}

// Default returns the default configuration.
func Default() *Config {
	return &Config{
		Server: ServerConfig{
			Port:         7070,
			ReadTimeout:  15 * time.Second,
			WriteTimeout: 15 * time.Second,
			IdleTimeout:  60 * time.Second,
		},
		Database: DatabaseConfig{
			Driver:          "sqlite",
			DSN:             "",
			MaxOpenConns:    25,
			MaxIdleConns:    10,
			ConnMaxLifetime: 5 * time.Minute,
		},
		Redis: RedisConfig{
			Addr: "localhost:6379",
			DB:   0,
		},
		Logging: LoggingConfig{
			Level:      "info",
			Filename:   "logs/app.log",
			MaxSize:    100,
			MaxAge:     30,
			MaxBackups: 10,
			Daily:      true,
		},
		RateLimit: RateLimitConfig{
			Enabled: false,
			RPS:     100,
			Burst:   200,
		},
		CircuitBreaker: CircuitBreakerConfig{
			Enabled:          false,
			FailureThreshold: 5,
			MinRequests:      10,
			RecoveryTimeout:  "30s",
		},
		Docs: DocsConfig{
			Enabled:  true,
			Path:     "/docs",
			Theme:    "scalar",
			DarkMode: false,
			CDNMode:  "public",
		},
		JWT: JWTConfig{
			Enabled:    false,
			Secret:     "change-me-in-prod-32bytes!",
			Issuer:     "TorpedoDetect",
			AccessTTL:  "15m",
			RefreshTTL: "168h",
		},
		I18n: I18nConfig{
			Enabled:          true,
			DefaultLocale:    "zh-CN",
			SupportedLocales: []string{"en", "zh-CN"},
			FallbackLocale:   "en",
			TranslationsPath: "i18n/translations",
		},
		Storage: StorageConfig{
			Driver:       "local",
			Root:         "uploads",
			MaxFileSize:  10 * 1024 * 1024, // 10 MB
			Private:      false,
			MirrorImages: true,
		},
		Cache: CacheConfig{
			Driver:          "memory",
			DefaultTTL:      "10m",
			CleanupInterval: "1m",
		},
		Retry: RetryConfig{
			MaxAttempts:  3,
			InitialDelay: "100ms",
			MaxDelay:     "10s",
			Factor:       "2.0",
			Jitter:       true,
		},
		Fallback: FallbackConfig{
			Enabled:        true,
			DefaultMessage: "service temporarily unavailable",
			StatusCode:     503,
		},
		Radar: RadarConfig{
			ProfileDir:         "data/goofish-profile",
			Headless:           true,
			CallInterval:       "800ms",
			DetailInterval:     "8s",
			ScanWorkers:        2,
			ScanQueueSize:      32,
			MaxEnrich:          20,
			DebugDetail:        true,
			DelistMisses:       2,
			ListWorkers:        1,
			DetailWorkers:      1,
			MerchantWorkers:    1,
			AutoFollowMinItems:   5,
			AutoFollowMinSold:    0,
			SchedulerEnabled:     true,
			SchedulerInterval:    "60s",
			SchedulerScoutLimit:  3,
			SchedulerWatchLimit:  2,
			SchedulerEnrichLimit: 10,
		},
		Notify: NotifyConfig{
			Enabled:    false,
			WebhookURL: "",
			Timeout:    "5s",
			Events:     nil,
		},
		AI: AIConfig{
			Enabled:  false,
			Provider: "openai",
			BaseURL:  "https://api.openai.com/v1",
			APIKey:   "",
			Model:    "gpt-4o-mini",
			Timeout:  "45s",
		},
		App: AppConfig{
			Name:        "TorpedoDetect",
			Environment: "dev",
		},
	}
}

// firstEnv returns the first non-empty environment variable among keys.
func firstEnv(keys ...string) string {
	for _, k := range keys {
		if v := os.Getenv(k); v != "" {
			return v
		}
	}
	return ""
}

// loadProjectDotEnv loads a root .env into the process env (does not override existing).
func loadProjectDotEnv() {
	for _, p := range []string{".env", "configs/.env.local"} {
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		_ = loadDotEnv(data)
		return
	}
}

// Load loads configuration from a file.
// If the file does not exist, default config is used.
// Supports both YAML (.yaml/.yml) and .env formats.
// Environment variables override corresponding fields (env has highest priority).
// Env var format: APP_<SECTION>_<FIELD>, e.g. APP_SERVER_PORT, APP_DATABASE_DSN.
func Load(path string) (*Config, error) {
	cfg := Default()
	loadProjectDotEnv()

	data, err := os.ReadFile(path)
	if err != nil {
		// Config file not found; use defaults + env overrides
		applyEnvOverrides(cfg)
		return cfg, nil
	}

	if strings.HasSuffix(path, ".env") || strings.HasSuffix(path, ".env.prod") {
		// .env format: parse KEY=VALUE and set as env vars, then apply env overrides
		if err := loadDotEnv(data); err != nil {
			return nil, fmt.Errorf("failed to parse .env config: %w", err)
		}
		applyEnvOverrides(cfg)
	} else {
		// YAML format
		if err := yaml.Unmarshal(data, cfg); err != nil {
			return nil, fmt.Errorf("failed to parse YAML config: %w", err)
		}
		applyEnvOverrides(cfg)
	}

	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("config validation failed: %w", err)
	}

	return cfg, nil
}

// Validate checks configuration completeness and validity.
// Called at the end of Load() to catch config errors at startup.
func (c *Config) Validate() error {
	var errs []string

	// Server
	if c.Server.Port < 1 || c.Server.Port > 65535 {
		errs = append(errs, "server.port must be between 1 and 65535")
	}
	if c.Server.ReadTimeout < 0 {
		errs = append(errs, "server.readTimeout must not be negative")
	}
	if c.Server.WriteTimeout < 0 {
		errs = append(errs, "server.writeTimeout must not be negative")
	}

	// Database (DSN is required in production)
	if c.App.Environment == "prod" && c.Database.DSN == "" {
		errs = append(errs, "database.dsn must not be empty in production")
	}

	// JWT
	if c.JWT.Enabled {
		if c.JWT.Secret == "" {
			errs = append(errs, "jwt.secret must not be empty when jwt.enabled is true")
		}
		if len(c.JWT.Secret) > 0 && len(c.JWT.Secret) < 16 {
			errs = append(errs, "jwt.secret must be at least 16 characters (security requirement)")
		}
		if c.JWT.AccessTTL == "" {
			errs = append(errs, "jwt.accessTTL must not be empty when jwt.enabled is true")
		}
	}

	// RateLimit
	if c.RateLimit.Enabled {
		if c.RateLimit.RPS <= 0 {
			errs = append(errs, "rateLimit.rps must be > 0 when rateLimit.enabled is true")
		}
	}

	// CircuitBreaker
	if c.CircuitBreaker.Enabled {
		if c.CircuitBreaker.FailureThreshold <= 0 {
			errs = append(errs, "circuitBreaker.failureThreshold must be > 0 when enabled")
		}
	}
	// I18n
	if c.I18n.Enabled {
		if c.I18n.DefaultLocale == "" {
			errs = append(errs, "i18n.defaultLocale must not be empty when i18n.enabled is true")
		}
	}

	if len(errs) > 0 {
		return fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return nil
}

// loadDotEnv parses .env file content (KEY=VALUE format)
// and sets key-value pairs as environment variables (does not override existing ones).
func loadDotEnv(data []byte) error {
	scanner := bufio.NewScanner(strings.NewReader(string(data)))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		// Skip empty lines and comments
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		// Parse KEY=VALUE
		idx := strings.Index(line, "=")
		if idx <= 0 {
			continue
		}
		key := strings.TrimSpace(line[:idx])
		val := strings.TrimSpace(line[idx+1:])
		// Strip quotes
		if len(val) >= 2 && ((val[0] == '"' && val[len(val)-1] == '"') ||
			(val[0] == '\'' && val[len(val)-1] == '\'')) {
			val = val[1 : len(val)-1]
		}
		// Do not override existing env vars
		if _, exists := os.LookupEnv(key); !exists {
			os.Setenv(key, val)
		}
	}
	return scanner.Err()
}

// applyEnvOverrides applies APP_-prefixed environment variables to the config.
// Supported: APP_APP_ENVIRONMENT / APP_APP_NAME / APP_SERVER_PORT /
// APP_DATABASE_DRIVER / APP_DATABASE_DSN / APP_REDIS_ADDR /
// APP_REDIS_PASSWORD / APP_JWT_SECRET / APP_JWT_ENABLED /
// APP_DOCS_ENABLED / APP_RATELIMIT_ENABLED / APP_RATELIMIT_RPS
func applyEnvOverrides(cfg *Config) {
	// App
	if v := os.Getenv("APP_APP_NAME"); v != "" {
		cfg.App.Name = v
	}
	if v := os.Getenv("APP_APP_ENVIRONMENT"); v != "" {
		cfg.App.Environment = v
	}
	// Server
	if v := os.Getenv("APP_SERVER_PORT"); v != "" {
		if port, err := strconv.Atoi(v); err == nil {
			cfg.Server.Port = port
		}
	}
	// Database
	if v := os.Getenv("APP_DATABASE_DRIVER"); v != "" {
		cfg.Database.Driver = v
	}
	if v := os.Getenv("APP_DATABASE_DSN"); v != "" {
		cfg.Database.DSN = v
	}
	// Redis
	if v := os.Getenv("APP_REDIS_ADDR"); v != "" {
		cfg.Redis.Addr = v
	}
	if v := os.Getenv("APP_REDIS_PASSWORD"); v != "" {
		cfg.Redis.Password = v
	}
	// JWT
	if v := os.Getenv("APP_JWT_SECRET"); v != "" {
		cfg.JWT.Secret = v
	}
	if v := os.Getenv("APP_JWT_ENABLED"); v != "" {
		cfg.JWT.Enabled = strings.EqualFold(v, "true") || v == "1"
	}
	// Docs
	if v := os.Getenv("APP_DOCS_ENABLED"); v != "" {
		cfg.Docs.Enabled = strings.EqualFold(v, "true") || v == "1"
	}
	// RateLimit
	if v := os.Getenv("APP_RATELIMIT_ENABLED"); v != "" {
		cfg.RateLimit.Enabled = strings.EqualFold(v, "true") || v == "1"
	}
	if v := os.Getenv("APP_RATELIMIT_RPS"); v != "" {
		if rps, err := strconv.Atoi(v); err == nil {
			cfg.RateLimit.RPS = rps
		}
	}
	// I18n
	if v := os.Getenv("APP_I18N_ENABLED"); v != "" {
		cfg.I18n.Enabled = strings.EqualFold(v, "true") || v == "1"
	}
	if v := os.Getenv("APP_I18N_DEFAULT_LOCALE"); v != "" {
		cfg.I18n.DefaultLocale = v
	}
	if v := os.Getenv("APP_I18N_FALLBACK_LOCALE"); v != "" {
		cfg.I18n.FallbackLocale = v
	}
	if v := os.Getenv("APP_I18N_TRANSLATIONS_PATH"); v != "" {
		cfg.I18n.TranslationsPath = v
	}
	// Storage (APP_STORAGE_* and Qiniu-style STORAGE_KIND / QINIU_*)
	if v := firstEnv("APP_STORAGE_DRIVER", "STORAGE_KIND", "STORAGE_DRIVER"); v != "" {
		switch strings.ToLower(v) {
		case "qiniu", "kodo":
			cfg.Storage.Driver = "kodo"
		default:
			cfg.Storage.Driver = v
		}
	}
	if v := firstEnv("APP_STORAGE_ROOT", "QINIU_BUCKET", "STORAGE_BUCKET"); v != "" {
		cfg.Storage.Root = v
	}
	if v := firstEnv("APP_STORAGE_REGION", "QINIU_REGION", "STORAGE_REGION"); v != "" {
		cfg.Storage.Region = v
	}
	if v := firstEnv("APP_STORAGE_ENDPOINT", "STORAGE_ENDPOINT"); v != "" {
		cfg.Storage.Endpoint = v
	}
	if v := firstEnv("APP_STORAGE_ACCESS_KEY", "QINIU_ACCESS_KEY", "STORAGE_ACCESS_KEY"); v != "" {
		cfg.Storage.AccessKey = v
	}
	if v := firstEnv("APP_STORAGE_SECRET_KEY", "QINIU_SECRET_KEY", "STORAGE_SECRET_KEY"); v != "" {
		cfg.Storage.SecretKey = v
	}
	if v := firstEnv("APP_STORAGE_PUBLIC_URL_BASE", "QINIU_DOMAIN", "STORAGE_DOMAIN"); v != "" {
		cfg.Storage.PublicURLBase = v
	}
	if v := firstEnv("APP_STORAGE_PRIVATE", "QINIU_PRIVATE", "STORAGE_PRIVATE"); v != "" {
		cfg.Storage.Private = strings.EqualFold(v, "true") || v == "1"
	}
	if v := firstEnv("APP_STORAGE_MIRROR_IMAGES", "STORAGE_MIRROR_IMAGES"); v != "" {
		cfg.Storage.MirrorImages = strings.EqualFold(v, "true") || v == "1"
	}
	// Cache
	if v := os.Getenv("APP_CACHE_DRIVER"); v != "" {
		cfg.Cache.Driver = v
	}
	if v := os.Getenv("APP_CACHE_DEFAULT_TTL"); v != "" {
		cfg.Cache.DefaultTTL = v
	}
	// Retry
	if v := os.Getenv("APP_RETRY_MAX_ATTEMPTS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			cfg.Retry.MaxAttempts = n
		}
	}
	if v := os.Getenv("APP_RETRY_INITIAL_DELAY"); v != "" {
		cfg.Retry.InitialDelay = v
	}
	// Fallback
	if v := os.Getenv("APP_FALLBACK_ENABLED"); v != "" {
		cfg.Fallback.Enabled = strings.EqualFold(v, "true") || v == "1"
	}
	if v := os.Getenv("APP_FALLBACK_MESSAGE"); v != "" {
		cfg.Fallback.DefaultMessage = v
	}
	// AI (openai | anthropic；env 可覆盖 yaml)
	if v := os.Getenv("APP_AI_ENABLED"); v != "" {
		cfg.AI.Enabled = strings.EqualFold(v, "true") || v == "1"
	}
	if v := os.Getenv("APP_AI_PROVIDER"); v != "" {
		cfg.AI.Provider = v
	}
	if v := os.Getenv("APP_AI_BASE_URL"); v != "" {
		cfg.AI.BaseURL = v
	}
	if v := os.Getenv("APP_AI_API_KEY"); v != "" {
		cfg.AI.APIKey = v
	}
	if v := os.Getenv("APP_AI_MODEL"); v != "" {
		cfg.AI.Model = v
	}
	if v := os.Getenv("APP_AI_TIMEOUT"); v != "" {
		cfg.AI.Timeout = v
	}
	// Notify webhook
	if v := firstEnv("APP_NOTIFY_ENABLED", "NOTIFY_ENABLED"); v != "" {
		cfg.Notify.Enabled = strings.EqualFold(v, "true") || v == "1"
	}
	if v := firstEnv("APP_NOTIFY_WEBHOOK_URL", "NOTIFY_WEBHOOK_URL"); v != "" {
		cfg.Notify.WebhookURL = v
		cfg.Notify.Enabled = true
	}
	if v := firstEnv("APP_NOTIFY_TIMEOUT", "NOTIFY_TIMEOUT"); v != "" {
		cfg.Notify.Timeout = v
	}
}

// InitDB creates a database connection based on the configuration.
func InitDB(cfg DatabaseConfig) (*gorm.DB, error) {
	var dialector gorm.Dialector
	switch cfg.Driver {
	case "mysql":
		dialector = mysql.Open(cfg.DSN)
	case "postgres":
		dialector = postgres.Open(cfg.DSN)
	case "sqlite":
		// Ensure parent dir exists (e.g. data/app.db → mkdir data/).
		if dir := filepath.Dir(cfg.DSN); dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return nil, fmt.Errorf("create sqlite dir %s: %w", dir, err)
			}
		}
		dialector = sqlite.Open(cfg.DSN)
	default:
		return nil, fmt.Errorf("unsupported database driver: %s", cfg.Driver)
	}

	db, err := gorm.Open(dialector, &gorm.Config{
		// opportunity_briefs 空表等「没记录」是正常路径，不要刷屏
		Logger: gormlogger.New(log.New(os.Stdout, "\r\n", log.LstdFlags), gormlogger.Config{
			SlowThreshold:             200 * time.Millisecond,
			LogLevel:                  gormlogger.Warn,
			IgnoreRecordNotFoundError: true,
			Colorful:                  false,
		}),
	})
	if err != nil {
		return nil, fmt.Errorf("failed to connect to database: %w", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	sqlDB.SetMaxOpenConns(cfg.MaxOpenConns)
	sqlDB.SetMaxIdleConns(cfg.MaxIdleConns)
	sqlDB.SetConnMaxLifetime(cfg.ConnMaxLifetime)

	return db, nil
}
