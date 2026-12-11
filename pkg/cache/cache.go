// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package cache

import (
	"fmt"
	"sync"
	"time"
)

// 进程级单例：Init 选后端，业务只认 Get/Set/Close。
//
// 内置 memory；扩展 Redis 等时在 switch 加 case，或 RegisterDriver。

var (
	globalCache ByteCache
	once        sync.Once
	initErr     error

	driversMu sync.RWMutex
	drivers   = map[string]DriverFactory{}
)

// DriverFactory 构造 ByteCache；ttl/cleanup 已解析（可能为 0）。
type DriverFactory func(defaultTTL, cleanupInterval time.Duration) (ByteCache, error)

// RegisterDriver 注册可插拔后端（如 redis）。memory 已内置。
func RegisterDriver(name string, fn DriverFactory) {
	driversMu.Lock()
	defer driversMu.Unlock()
	drivers[name] = fn
}

// Init 按 driver 初始化全局缓存（幂等）。
// defaultTTL / cleanupInterval 为 duration 字符串（如 "10m"）；空则用后端默认。
func Init(driver, defaultTTL, cleanupInterval string) error {
	once.Do(func() {
		if driver == "" {
			driver = "memory"
		}

		var ttl, cleanup time.Duration
		if defaultTTL != "" {
			d, err := time.ParseDuration(defaultTTL)
			if err != nil {
				initErr = fmt.Errorf("cache: invalid defaultTTL %q: %w", defaultTTL, err)
				return
			}
			ttl = d
		}
		if cleanupInterval != "" {
			d, err := time.ParseDuration(cleanupInterval)
			if err != nil {
				initErr = fmt.Errorf("cache: invalid cleanupInterval %q: %w", cleanupInterval, err)
				return
			}
			cleanup = d
		}

		switch driver {
		case "memory", "local":
			var opts []MemoryOption
			if ttl > 0 {
				opts = append(opts, WithMemoryDefaultTTL(ttl))
			}
			if cleanup > 0 {
				opts = append(opts, WithMemoryCleanupInterval(cleanup))
			} else if cleanupInterval == "0" {
				opts = append(opts, WithMemoryCleanupInterval(0))
			}
			globalCache = NewMemory[string, []byte](opts...)
		default:
			driversMu.RLock()
			fn := drivers[driver]
			driversMu.RUnlock()
			if fn == nil {
				initErr = fmt.Errorf("unsupported cache driver %q (built-in: memory)", driver)
				return
			}
			c, err := fn(ttl, cleanup)
			if err != nil {
				initErr = err
				return
			}
			globalCache = c
		}
	})
	return initErr
}

// Get 返回全局 ByteCache；未 Init 时 panic。
func Get() ByteCache {
	if globalCache == nil {
		panic("cache: not initialized, call cache.Init() first")
	}
	return globalCache
}

// Close 关闭全局缓存。
func Close() error {
	if globalCache == nil {
		return nil
	}
	err := globalCache.Close()
	globalCache = nil
	once = sync.Once{}
	initErr = nil
	return err
}

// Set 注入自定义实现（测试用）；绕过 once。
func Set(c ByteCache) {
	globalCache = c
	initErr = nil
}

// ResetForTest 清空单例，仅测试使用。
func ResetForTest() {
	globalCache = nil
	once = sync.Once{}
	initErr = nil
}
