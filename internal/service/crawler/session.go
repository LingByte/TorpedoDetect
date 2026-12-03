// Copyright (c) 2026 lingbyte. All rights reserved.

package crawler

import (
	"errors"
	"sync"
	"time"
)

var ErrNoSession = errors.New("crawler: no available session")

// SessionPool leases crawl identities to workers.
type SessionPool interface {
	Acquire() (*Session, error)
	Release(s *Session)
	Cool(id string, until time.Time)
	CountEnabled() int
	CountAvailable() int
	Snapshot() []Session
}

// MemorySessionPool is a process-local session pool (no persistence).
type MemorySessionPool struct {
	mu       sync.Mutex
	sessions map[string]*sessionSlot
}

type sessionSlot struct {
	session Session
	busy    bool
}

// NewMemorySessionPool builds a pool from initial sessions.
func NewMemorySessionPool(initial ...Session) *MemorySessionPool {
	p := &MemorySessionPool{sessions: make(map[string]*sessionSlot)}
	for _, s := range initial {
		cp := s
		if cp.ID == "" {
			continue
		}
		p.sessions[cp.ID] = &sessionSlot{session: cp}
	}
	return p
}

// Upsert inserts or replaces a session definition.
func (p *MemorySessionPool) Upsert(s Session) {
	p.mu.Lock()
	defer p.mu.Unlock()
	slot, ok := p.sessions[s.ID]
	if !ok {
		p.sessions[s.ID] = &sessionSlot{session: s}
		return
	}
	busy := slot.busy
	slot.session = s
	slot.busy = busy
}

// Acquire leases one available enabled session.
func (p *MemorySessionPool) Acquire() (*Session, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	for _, slot := range p.sessions {
		if !slot.session.Enabled || slot.busy {
			continue
		}
		if !slot.session.CoolUntil.IsZero() && now.Before(slot.session.CoolUntil) {
			continue
		}
		slot.busy = true
		cp := slot.session
		cp.Available = true
		return &cp, nil
	}
	return nil, ErrNoSession
}

// Release returns a leased session.
func (p *MemorySessionPool) Release(s *Session) {
	if s == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if slot, ok := p.sessions[s.ID]; ok {
		slot.busy = false
	}
}

// Cool marks a session unavailable until until.
func (p *MemorySessionPool) Cool(id string, until time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if slot, ok := p.sessions[id]; ok {
		slot.session.CoolUntil = until
		slot.session.Available = false
	}
}

// CountEnabled returns enabled session count.
func (p *MemorySessionPool) CountEnabled() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	n := 0
	for _, slot := range p.sessions {
		if slot.session.Enabled {
			n++
		}
	}
	return n
}

// CountAvailable returns currently leasable sessions.
func (p *MemorySessionPool) CountAvailable() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	n := 0
	for _, slot := range p.sessions {
		if !slot.session.Enabled || slot.busy {
			continue
		}
		if !slot.session.CoolUntil.IsZero() && now.Before(slot.session.CoolUntil) {
			continue
		}
		n++
	}
	return n
}

// Snapshot copies current session views.
func (p *MemorySessionPool) Snapshot() []Session {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	out := make([]Session, 0, len(p.sessions))
	for _, slot := range p.sessions {
		s := slot.session
		s.Available = s.Enabled && !slot.busy && (s.CoolUntil.IsZero() || now.After(s.CoolUntil))
		out = append(out, s)
	}
	return out
}
