// Copyright (c) 2026 lingbyte. All rights reserved.

package goofish

import (
	"context"
	"sync"
	"time"

	radarGoofish "github.com/LingByte/TorpedoDetect/internal/radar/goofish"
)

type stubLease struct {
	id      uint
	session *radarGoofish.Session
	onRel   func()
}

func (s *stubLease) ID() uint                       { return s.id }
func (s *stubLease) Session() *radarGoofish.Session { return s.session }
func (s *stubLease) Release() {
	if s.onRel != nil {
		s.onRel()
	}
}

type stubRadarPool struct {
	mu      sync.Mutex
	nextID  uint
	risk    map[uint]time.Duration
	enabled int
	avail   int
	fail    error
	leases  int
}

func newStubRadarPool() *stubRadarPool {
	return &stubRadarPool{
		nextID:  1,
		risk:    map[uint]time.Duration{},
		enabled: 2,
		avail:   1,
	}
}

func (s *stubRadarPool) Acquire(context.Context) (BrowserLease, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fail != nil {
		return nil, s.fail
	}
	id := s.nextID
	s.nextID++
	s.leases++
	return &stubLease{
		id:      id,
		session: &radarGoofish.Session{},
		onRel: func() {
			s.mu.Lock()
			s.leases--
			s.mu.Unlock()
		},
	}, nil
}

func (s *stubRadarPool) CountEnabled() int   { return s.enabled }
func (s *stubRadarPool) CountAvailable() int { return s.avail }
func (s *stubRadarPool) MarkSlotRisk(id uint, d time.Duration, _, _ string) {
	s.mu.Lock()
	s.risk[id] = d
	s.mu.Unlock()
}
