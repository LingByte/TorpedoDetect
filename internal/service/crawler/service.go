// Copyright (c) 2026 lingbyte. All rights reserved.

package crawler

import (
	"context"
	"errors"
	"sync"

	crawmodels "github.com/LingByte/TorpedoDetect/internal/service/crawler/models"
	"github.com/LingByte/TorpedoDetect/internal/service/crawler/scheduler"
	"github.com/LingByte/TorpedoDetect/internal/service/crawler/workpool"
	"gorm.io/gorm"
)

// Deps are optional pluggable adapters. Nil fields get no-op defaults.
type Deps struct {
	DB       *gorm.DB
	Sessions SessionPool
	Proxies  ProxyPool
	Fetcher  Fetcher
	Parser   Parser
	Risk     RiskHandler
	Store    Store
	Deduper  Deduper
	Notifier Notifier
	Handler  workpool.TaskHandler
}

// Service is the crawl control-plane facade over workpool + scheduler.
type Service struct {
	opts     Options
	db       *gorm.DB
	sessions SessionPool
	proxies  ProxyPool
	sched    *scheduler.Engine
	work     *workpool.WorkPool

	mu      sync.Mutex
	running bool
	cancel  context.CancelFunc
}

// New constructs a crawl service. Does not start workers until Start.
func New(opts Options, deps Deps) *Service {
	opts = opts.withDefaults()

	sessions := deps.Sessions
	if sessions == nil {
		sessions = NewMemorySessionPool()
	}
	proxies := deps.Proxies
	if proxies == nil {
		proxies = NoopProxyPool{}
	}

	if deps.DB != nil {
		_ = crawmodels.AutoMigrate(deps.DB)
	}

	handler := deps.Handler
	if handler == nil {
		handler = NewCrawlHandler(CrawlDeps{
			Sessions: sessions,
			Proxies:  proxies,
			Fetcher:  deps.Fetcher,
			Parser:   deps.Parser,
			Risk:     deps.Risk,
			Store:    deps.Store,
			Deduper:  deps.Deduper,
			Notifier: deps.Notifier,
		})
	}

	work := workpool.NewWorkPool(workpool.WorkPoolOptions{
		Workers:      opts.Workers,
		QueueSize:    opts.QueueSize,
		OverflowSize: opts.OverflowSize,
		Admit:        opts.Admit,
		PoolQueue:    opts.Workers,
	}, deps.DB, handler)

	return &Service{
		opts:     opts,
		db:       deps.DB,
		sessions: sessions,
		proxies:  proxies,
		sched:    scheduler.New(deps.DB),
		work:     work,
	}
}

// Start launches the work pool and schedule engine.
func (s *Service) Start(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running {
		return nil
	}
	runCtx, cancel := context.WithCancel(ctx)
	s.cancel = cancel
	if err := s.work.Start(runCtx); err != nil {
		cancel()
		s.cancel = nil
		return err
	}
	if err := s.sched.Start(runCtx, func(ctx context.Context, job workpool.Job) error {
		// Honor scheduler ctx so AdmitBlock unblocks on Stop.
		_, err := s.work.Submit(ctx, job)
		return err
	}); err != nil {
		cancel()
		_ = s.work.Stop(nil)
		s.cancel = nil
		return err
	}
	s.running = true
	return nil
}

// Stop drains scheduler → work pool.
func (s *Service) Stop() error {
	s.mu.Lock()
	if !s.running {
		s.mu.Unlock()
		return nil
	}
	s.running = false
	cancel := s.cancel
	s.cancel = nil
	s.mu.Unlock()

	_ = s.sched.Stop()
	if cancel != nil {
		cancel()
	}
	return s.work.Stop(nil)
}

func (s *Service) Enqueue(job workpool.Job) error {
	_, err := s.work.Submit(context.Background(), job)
	return err
}

func (s *Service) EnqueueContext(ctx context.Context, job workpool.Job) (string, error) {
	return s.work.Submit(ctx, job)
}

func (s *Service) GetJob(ctx context.Context, id string) (*workpool.JobView, error) {
	return s.work.Get(ctx, id)
}

func (s *Service) JobPosition(ctx context.Context, id string) (int, error) {
	return s.work.Position(ctx, id)
}

func (s *Service) JobLogs(ctx context.Context, id string, limit int) ([]workpool.TaskLog, error) {
	return s.work.Logs(ctx, id, limit)
}

func (s *Service) PauseJob(ctx context.Context, id string) error  { return s.work.Pause(ctx, id) }
func (s *Service) ResumeJob(ctx context.Context, id string) error { return s.work.Resume(ctx, id) }
func (s *Service) CancelJob(ctx context.Context, id string) error { return s.work.Cancel(ctx, id) }

func (s *Service) PauseAll()  { s.work.PauseAll() }
func (s *Service) ResumeAll() { s.work.ResumeAll() }

// Schedule returns the timed-task engine.
func (s *Service) Schedule() *scheduler.Engine { return s.sched }

func (s *Service) Health() HealthSnapshot {
	s.mu.Lock()
	running := s.running
	s.mu.Unlock()
	st := s.work.Stats()
	return HealthSnapshot{
		Running:         running,
		Paused:          st.PausedAll,
		QueueLen:        st.ReadyLen,
		QueueCap:        st.ReadyCap,
		OverflowLen:     st.OverflowLen,
		OverflowCap:     st.OverflowCap,
		Workers:         st.Pool.Size,
		WorkersAlive:    st.Pool.Alive,
		WorkersRunning:  st.Pool.Running,
		WorkersWaiting:  st.Pool.Waiting,
		SessionsEnabled: s.sessions.CountEnabled(),
		SessionsAvail:   s.sessions.CountAvailable(),
		ProxiesEnabled:  s.proxies.CountEnabled(),
		AdmitPolicy:     string(st.Admit),
	}
}

func (s *Service) EnsureWorkers(n int) { s.work.EnsureWorkers(n) }
func (s *Service) ResizeWorkers(n int) { s.work.Resize(n) }

func (s *Service) Work() *workpool.WorkPool { return s.work }
func (s *Service) DB() *gorm.DB             { return s.db }
func (s *Service) Sessions() SessionPool    { return s.sessions }

var ErrNotRunning = errors.New("crawler: service not running")
