// Copyright (c) 2026 lingbyte. All rights reserved.

package goofish

import (
	radarGoofish "github.com/LingByte/TorpedoDetect/internal/radar/goofish"
	"github.com/LingByte/TorpedoDetect/internal/service/crawler/crawl"
	"github.com/LingByte/TorpedoDetect/internal/service/crawler/risk"
	"gorm.io/gorm"
)

// Stack is a ready-to-wire goofish crawl plane: sessions + fetch + parse + risk.
type Stack struct {
	Sessions *PoolSessions
	Fetcher  Fetcher
	Parser   Parser
	Risk     risk.Handler
}

// NewStack builds adapters over any RadarPool.
func NewStack(pool RadarPool) *Stack {
	return NewStackWithStore(pool, nil)
}

// NewStackWithStore same as NewStack but persists risk events when store != nil.
func NewStackWithStore(pool RadarPool, store risk.Store) *Stack {
	sessions := NewPoolSessions(pool)
	h := risk.NewHandler(sessions).WithStore(store)
	return &Stack{
		Sessions: sessions,
		Fetcher:  Fetcher{Bridge: Bridge{Factory: sessions.Factory()}},
		Parser:   Parser{},
		Risk:     h,
	}
}

// NewStackFromPool wires a concrete *radarGoofish.Pool.
func NewStackFromPool(pool *radarGoofish.Pool) *Stack {
	return NewStackFromPoolDB(pool, nil)
}

// NewStackFromPoolDB wires pool + optional DB for crawler_risk_events.
func NewStackFromPoolDB(pool *radarGoofish.Pool, db *gorm.DB) *Stack {
	var rp RadarPool
	if pool != nil {
		rp = radarPoolAdapter{pool: pool}
	}
	return NewStackWithStore(rp, risk.NewDBStore(db))
}

// CrawlDeps returns fields suitable for crawl.Deps / crawler wiring.
func (s *Stack) CrawlDeps() crawl.Deps {
	if s == nil {
		return crawl.Deps{}
	}
	return crawl.Deps{
		Sessions: s.Sessions,
		Fetcher:  s.Fetcher,
		Parser:   s.Parser,
		Risk:     crawl.RiskBridge{Inner: s.Risk},
	}
}
