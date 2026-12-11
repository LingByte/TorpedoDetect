// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package engine

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/LingByte/TorpedoDetect/internal/configs"
	"github.com/LingByte/TorpedoDetect/internal/media"
	"github.com/LingByte/TorpedoDetect/pkg/workpool"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// AgentPools holds the three goofish-facing workpools.
// HTTP handlers only Submit；禁止在请求路径里直接调浏览器采集。
type AgentPools struct {
	cfg     *configs.Config
	db      *gorm.DB
	log     *zap.Logger
	acquire AcquireFunc
	mirror  *media.Mirror

	Listing  *workpool.Pool
	Detail   *workpool.Pool
	Merchant *workpool.Pool

	mu          sync.Mutex
	schedCancel context.CancelFunc
}

// NewAgentPools builds (but does not Start) the three pools sharing one Store.
func NewAgentPools(cfg *configs.Config, db *gorm.DB, store workpool.Store, log *zap.Logger) (*AgentPools, error) {
	if store == nil {
		return nil, fmt.Errorf("workpool store required")
	}
	if log == nil {
		log = zap.NewNop()
	}
	ap := &AgentPools{cfg: cfg, db: db, log: log, acquire: AcquireReadySession}
	if cfg != nil && cfg.Storage.MirrorImages {
		if st, err := media.OpenStore(cfg.Storage); err != nil {
			log.Warn("object store init failed; image mirror off", zap.Error(err))
		} else if st != nil {
			ap.mirror = media.NewMirror(st, true, cfg.Storage.MaxFileSize)
			log.Info("image mirror enabled",
				zap.String("driver", cfg.Storage.Driver),
				zap.String("bucket", cfg.Storage.Root))
		}
	}

	listWorkers := 1
	detailWorkers := 1
	merchantWorkers := 1
	qsize := 32
	if cfg != nil {
		if cfg.Radar.ListWorkers > 0 {
			listWorkers = cfg.Radar.ListWorkers
		}
		if cfg.Radar.DetailWorkers > 0 {
			detailWorkers = cfg.Radar.DetailWorkers
		}
		if cfg.Radar.MerchantWorkers > 0 {
			merchantWorkers = cfg.Radar.MerchantWorkers
		}
		if cfg.Radar.ScanQueueSize > 0 {
			qsize = cfg.Radar.ScanQueueSize
		}
	}

	var err error
	ap.Listing, err = workpool.New(workpool.Config{
		Name:      PoolListing,
		Workers:   listWorkers,
		QueueSize: qsize,
		Store:     store,
		Logger:    log.Named(PoolListing),
		Handlers: map[string]workpool.Handler{
			KindListingSearch: ap.handleListingSearch,
			KindListingSeller: ap.handleListingSeller,
		},
		RetryBase: 5 * time.Second,
		RetryMax:  10 * time.Minute,
	})
	if err != nil {
		return nil, err
	}
	ap.Detail, err = workpool.New(workpool.Config{
		Name:      PoolDetail,
		Workers:   detailWorkers,
		QueueSize: qsize,
		Store:     store,
		Logger:    log.Named(PoolDetail),
		Handlers: map[string]workpool.Handler{
			KindListingEnrich: ap.handleListingEnrich,
		},
		RetryBase: 8 * time.Second,
		RetryMax:  15 * time.Minute,
	})
	if err != nil {
		return nil, err
	}
	ap.Merchant, err = workpool.New(workpool.Config{
		Name:               PoolMerchant,
		Workers:            merchantWorkers,
		QueueSize:          qsize,
		Store:              store,
		Logger:             log.Named(PoolMerchant),
		DefaultMaxAttempts: 5,
		Handlers: map[string]workpool.Handler{
			KindMerchantFetch: ap.handleMerchantFetch,
		},
		RetryBase: 5 * time.Second,
		RetryMax:  10 * time.Minute,
	})
	if err != nil {
		return nil, err
	}
	return ap, nil
}

// SetMirror injects an image mirror (tests may disable).
func (ap *AgentPools) SetMirror(m *media.Mirror) {
	if ap == nil {
		return
	}
	ap.mu.Lock()
	ap.mirror = m
	ap.mu.Unlock()
}

// SetAcquire injects a session lease factory (tests use a fake Collector).
func (ap *AgentPools) SetAcquire(fn AcquireFunc) {
	if ap == nil {
		return
	}
	ap.mu.Lock()
	defer ap.mu.Unlock()
	if fn == nil {
		ap.acquire = AcquireReadySession
		return
	}
	ap.acquire = fn
}

func (ap *AgentPools) lease(ctx context.Context) (*Lease, error) {
	ap.mu.Lock()
	fn := ap.acquire
	ap.mu.Unlock()
	if fn == nil {
		fn = AcquireReadySession
	}
	if ctx == nil {
		ctx = context.Background()
	}
	return fn(ctx, ap.db, ap.cfg)
}

// Start resumes all three pools.
func (ap *AgentPools) Start(ctx context.Context) error {
	if ap == nil {
		return nil
	}
	if n, err := ReclaimOrphanBusySessions(ap.db); err == nil && n > 0 && ap.log != nil {
		ap.log.Info("reclaimed orphan busy sessions", zap.Int64("count", n))
	}
	for _, p := range []*workpool.Pool{ap.Listing, ap.Detail, ap.Merchant} {
		if p == nil {
			continue
		}
		if err := p.Start(ctx); err != nil && err != workpool.ErrAlreadyStarted {
			return err
		}
	}
	ap.StartScheduler(ctx)
	return nil
}

// Stop shuts down all pools.
func (ap *AgentPools) Stop(ctx context.Context) error {
	if ap == nil {
		return nil
	}
	ap.stopScheduler()
	var first error
	for _, p := range []*workpool.Pool{ap.Listing, ap.Detail, ap.Merchant} {
		if p == nil {
			continue
		}
		if err := p.Stop(ctx); err != nil && first == nil {
			first = err
		}
	}
	return first
}

// SubmitListingSearch cold-start / rival / watch search (non-blocking).
func (ap *AgentPools) SubmitListingSearch(ctx context.Context, payload ListingSearchPayload) (string, error) {
	return ap.Listing.Submit(ctx, workpool.SubmitRequest{
		Kind:    KindListingSearch,
		Payload: payload,
		Meta:    map[string]string{"keyword": payload.Keyword},
	})
}

// SubmitListingSeller scout seller on-sale list (non-blocking).
func (ap *AgentPools) SubmitListingSeller(ctx context.Context, payload ListingSellerPayload) (string, error) {
	return ap.Listing.Submit(ctx, workpool.SubmitRequest{
		Kind:    KindListingSeller,
		Payload: payload,
		Meta:    map[string]string{"sellerId": payload.SellerID},
	})
}

// SubmitEnrich detail enrich batch (non-blocking).
func (ap *AgentPools) SubmitEnrich(ctx context.Context, payload EnrichPayload) (string, error) {
	return ap.Detail.Submit(ctx, workpool.SubmitRequest{
		Kind:    KindListingEnrich,
		Payload: payload,
	})
}

// SubmitMerchantFetch fetch seller profile (non-blocking).
func (ap *AgentPools) SubmitMerchantFetch(ctx context.Context, payload MerchantFetchPayload) (string, error) {
	return ap.Merchant.Submit(ctx, workpool.SubmitRequest{
		Kind:    KindMerchantFetch,
		Payload: payload,
		Meta:    map[string]string{"sellerId": payload.SellerID},
	})
}
