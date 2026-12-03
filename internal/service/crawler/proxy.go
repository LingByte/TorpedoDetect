// Copyright (c) 2026 lingbyte. All rights reserved.

package crawler

import (
	"errors"
	"sync"
)

var ErrNoProxy = errors.New("crawler: no available proxy")

// ProxyPool leases egress proxies to workers.
type ProxyPool interface {
	Acquire() (*Proxy, error)
	Release(p *Proxy)
	CountEnabled() int
}

// NoopProxyPool always returns a direct (empty) proxy.
type NoopProxyPool struct{}

func (NoopProxyPool) Acquire() (*Proxy, error) { return &Proxy{ID: "direct", Enabled: true}, nil }
func (NoopProxyPool) Release(*Proxy)           {}
func (NoopProxyPool) CountEnabled() int        { return 1 }

// MemoryProxyPool is a simple round-robin memory pool.
type MemoryProxyPool struct {
	mu      sync.Mutex
	proxies []*Proxy
	next    int
	busy    map[string]bool
}

// NewMemoryProxyPool creates a pool from proxies.
func NewMemoryProxyPool(proxies ...Proxy) *MemoryProxyPool {
	p := &MemoryProxyPool{busy: make(map[string]bool)}
	for i := range proxies {
		cp := proxies[i]
		if cp.ID == "" {
			continue
		}
		p.proxies = append(p.proxies, &cp)
	}
	return p
}

// Acquire leases the next enabled free proxy.
func (p *MemoryProxyPool) Acquire() (*Proxy, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.proxies) == 0 {
		return nil, ErrNoProxy
	}
	n := len(p.proxies)
	for i := 0; i < n; i++ {
		idx := (p.next + i) % n
		px := p.proxies[idx]
		if !px.Enabled || p.busy[px.ID] {
			continue
		}
		p.next = (idx + 1) % n
		p.busy[px.ID] = true
		cp := *px
		return &cp, nil
	}
	return nil, ErrNoProxy
}

// Release returns a leased proxy.
func (p *MemoryProxyPool) Release(px *Proxy) {
	if px == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.busy, px.ID)
}

// CountEnabled returns enabled proxy count.
func (p *MemoryProxyPool) CountEnabled() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	n := 0
	for _, px := range p.proxies {
		if px.Enabled {
			n++
		}
	}
	return n
}
