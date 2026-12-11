// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package cache

import (
	"context"
	"sync"
	"time"
)

// Memory 是进程内 map + TTL 缓存（无容量淘汰，仅过期清理）。
type Memory[K comparable, V any] struct {
	mu     sync.RWMutex
	items  map[K]memEntry[V]
	opts   Options
	closed bool
	stopGC chan struct{}
	wg     sync.WaitGroup
}

type memEntry[V any] struct {
	value     V
	expiresAt time.Time
}

type memoryConfig struct {
	Options
	cleanupInterval time.Duration
}

// MemoryOption 配置 [NewMemory]。
type MemoryOption func(*memoryConfig)

// WithMemoryPrefix 设置 key 前缀（写入 Options.Prefix）。
func WithMemoryPrefix(prefix string) MemoryOption {
	return func(c *memoryConfig) { c.Prefix = prefix }
}

// WithMemoryDefaultTTL 设置 Set(ttl=0) 时的默认 TTL。
func WithMemoryDefaultTTL(ttl time.Duration) MemoryOption {
	return func(c *memoryConfig) { c.DefaultTTL = ttl }
}

// WithMemoryCleanupInterval 过期条目后台清理间隔；0 关闭。
func WithMemoryCleanupInterval(d time.Duration) MemoryOption {
	return func(c *memoryConfig) { c.cleanupInterval = d }
}

// NewMemory 创建内存缓存。
func NewMemory[K comparable, V any](opts ...MemoryOption) *Memory[K, V] {
	cfg := memoryConfig{cleanupInterval: time.Minute}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	c := &Memory[K, V]{
		items:  make(map[K]memEntry[V]),
		opts:   cfg.Options,
		stopGC: make(chan struct{}),
	}
	if cfg.cleanupInterval > 0 {
		c.wg.Add(1)
		go c.cleanupLoop(cfg.cleanupInterval)
	}
	return c
}

func (c *Memory[K, V]) Get(ctx context.Context, key K) (V, error) {
	if err := ctx.Err(); err != nil {
		var zero V
		return zero, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		var zero V
		return zero, ErrClosed
	}
	ent, ok := c.items[key]
	if !ok {
		var zero V
		return zero, ErrNotFound
	}
	if memExpired(ent) {
		delete(c.items, key)
		var zero V
		return zero, ErrNotFound
	}
	return ent.value, nil
}

func (c *Memory[K, V]) Set(ctx context.Context, key K, value V, ttl time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	ttl = c.opts.ResolveTTL(ttl)
	var expiresAt time.Time
	if ttl > 0 {
		expiresAt = time.Now().Add(ttl)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return ErrClosed
	}
	c.items[key] = memEntry[V]{value: value, expiresAt: expiresAt}
	return nil
}

func (c *Memory[K, V]) Delete(ctx context.Context, key K) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return ErrClosed
	}
	delete(c.items, key)
	return nil
}

func (c *Memory[K, V]) Exists(ctx context.Context, key K) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return false, ErrClosed
	}
	ent, ok := c.items[key]
	if !ok {
		return false, nil
	}
	if memExpired(ent) {
		delete(c.items, key)
		return false, nil
	}
	return true, nil
}

func (c *Memory[K, V]) Clear(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return ErrClosed
	}
	c.items = make(map[K]memEntry[V])
	return nil
}

func (c *Memory[K, V]) Close() error {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil
	}
	c.closed = true
	close(c.stopGC)
	c.items = nil
	c.mu.Unlock()
	c.wg.Wait()
	return nil
}

// Len 当前条目数（含可能已过期尚未清理的）。
func (c *Memory[K, V]) Len() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.items)
}

func (c *Memory[K, V]) cleanupLoop(interval time.Duration) {
	defer c.wg.Done()
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-c.stopGC:
			return
		case <-t.C:
			c.purge()
		}
	}
}

func (c *Memory[K, V]) purge() {
	now := time.Now()
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return
	}
	for k, ent := range c.items {
		if !ent.expiresAt.IsZero() && !ent.expiresAt.After(now) {
			delete(c.items, k)
		}
	}
}

func memExpired[V any](ent memEntry[V]) bool {
	return !ent.expiresAt.IsZero() && !ent.expiresAt.After(time.Now())
}

var _ Cache[string, []byte] = (*Memory[string, []byte])(nil)
