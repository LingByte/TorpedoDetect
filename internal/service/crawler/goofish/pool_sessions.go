// Copyright (c) 2026 lingbyte. All rights reserved.

package goofish

import (
	"context"
	"fmt"
	"strconv"
	"sync"
	"time"

	"github.com/LingByte/TorpedoDetect/internal/radar/collect"
	radarGoofish "github.com/LingByte/TorpedoDetect/internal/radar/goofish"
	"github.com/LingByte/TorpedoDetect/internal/service/crawler/crawl"
)

// BrowserLease is one acquired goofish browser session.
type BrowserLease interface {
	ID() uint
	Session() *radarGoofish.Session
	Release()
}

// RadarPool is the subset of radar/goofish.Pool used by the adapter.
type RadarPool interface {
	Acquire(ctx context.Context) (BrowserLease, error)
	CountEnabled() int
	CountAvailable() int
	MarkSlotRisk(id uint, d time.Duration, verifyURL, lastErr string)
}

type poolLease struct {
	lease *radarGoofish.Lease
}

func (p poolLease) ID() uint                       { return p.lease.ID }
func (p poolLease) Session() *radarGoofish.Session { return p.lease.Session }
func (p poolLease) Release()                       { p.lease.Release() }

type radarPoolAdapter struct {
	pool *radarGoofish.Pool
}

func (a radarPoolAdapter) Acquire(ctx context.Context) (BrowserLease, error) {
	l, err := a.pool.Acquire(ctx)
	if err != nil {
		return nil, err
	}
	return poolLease{lease: l}, nil
}
func (a radarPoolAdapter) CountEnabled() int   { return a.pool.CountEnabled() }
func (a radarPoolAdapter) CountAvailable() int { return a.pool.CountAvailable() }
func (a radarPoolAdapter) MarkSlotRisk(id uint, d time.Duration, verifyURL, lastErr string) {
	a.pool.MarkSlotRisk(id, d, verifyURL, lastErr)
}

// PoolSessions adapts radar/goofish.Pool to crawl.SessionPool.
// Acquire holds a browser lease until Release; Fetcher reuses that lease
// (no second Acquire).
type PoolSessions struct {
	Pool RadarPool

	mu     sync.Mutex
	leases map[string]BrowserLease // crawl session id → lease
}

// NewPoolSessions wraps a RadarPool.
func NewPoolSessions(pool RadarPool) *PoolSessions {
	return &PoolSessions{
		Pool:   pool,
		leases: make(map[string]BrowserLease),
	}
}

// Acquire leases one goofish browser session.
func (p *PoolSessions) Acquire() (*crawl.Session, error) {
	if p == nil || p.Pool == nil {
		return nil, ErrNoCollector
	}
	lease, err := p.Pool.Acquire(context.Background())
	if err != nil {
		return nil, err
	}
	id := strconv.FormatUint(uint64(lease.ID()), 10)
	p.mu.Lock()
	p.leases[id] = lease
	p.mu.Unlock()
	return &crawl.Session{
		ID:        id,
		Enabled:   true,
		Available: true,
		Meta: map[string]string{
			"radar_session_id": id,
			"platform":         "goofish",
		},
	}, nil
}

// Release returns the browser lease to the radar pool.
func (p *PoolSessions) Release(s *crawl.Session) {
	if p == nil || s == nil {
		return
	}
	p.mu.Lock()
	lease := p.leases[s.ID]
	delete(p.leases, s.ID)
	p.mu.Unlock()
	if lease != nil {
		lease.Release()
	}
}

// Cool marks the underlying radar slot into risk cooldown.
func (p *PoolSessions) Cool(id string, until time.Time) {
	if p == nil || p.Pool == nil || id == "" {
		return
	}
	uid, err := strconv.ParseUint(id, 10, 64)
	if err != nil {
		return
	}
	d := time.Until(until)
	if d < time.Minute {
		d = 5 * time.Minute
	}
	p.Pool.MarkSlotRisk(uint(uid), d, "", "crawler risk cool")
}

func (p *PoolSessions) CountEnabled() int {
	if p == nil || p.Pool == nil {
		return 0
	}
	return p.Pool.CountEnabled()
}

func (p *PoolSessions) CountAvailable() int {
	if p == nil || p.Pool == nil {
		return 0
	}
	return p.Pool.CountAvailable()
}

// Snapshot returns currently held leases (lightweight view).
func (p *PoolSessions) Snapshot() []crawl.Session {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]crawl.Session, 0, len(p.leases))
	for id := range p.leases {
		out = append(out, crawl.Session{
			ID: id, Enabled: true, Available: false,
			Meta: map[string]string{"platform": "goofish", "busy": "1"},
		})
	}
	return out
}

// Factory returns a CollectorFactory that reuses the Acquire'd lease.
func (p *PoolSessions) Factory() CollectorFactory {
	return func(_ context.Context, sess *crawl.Session) (collect.Collector, func(), error) {
		if p == nil || sess == nil {
			return nil, nil, ErrNoCollector
		}
		p.mu.Lock()
		lease := p.leases[sess.ID]
		p.mu.Unlock()
		if lease == nil || lease.Session() == nil {
			return nil, nil, fmt.Errorf("%w: lease %s not held", ErrNoCollector, sess.ID)
		}
		col := radarGoofish.NewCollector(lease.Session())
		// Release is owned by PoolSessions.Release at end of pipeline.
		return col, func() {}, nil
	}
}
