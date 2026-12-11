// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package workpool

import (
	"time"

	"go.uber.org/zap"
)

// Config 创建池的配置。除 Name / Handlers 外均可省略（有默认值）。
type Config struct {
	// Name 池标识，写入作业行，便于多池共用一张表。
	Name string

	// Workers 并发 worker 数；默认 4。
	Workers int

	// QueueSize 内存就绪队列容量；默认 Workers*64。
	QueueSize int

	// Overflow 队列满策略：reject（默认）或 block。
	// reject：作业进 spill，有空位后自动 admit；默认 Submit 仍返回 nil。
	// block：阻塞到有空位或 ctx 取消。
	Overflow OverflowPolicy

	// StrictBackpressure 为 true 时，Reject 满队令 Submit 返回 ErrQueueFull
	// （作业仍已落库+spill）。默认 false：满队不算提交失败。
	StrictBackpressure bool

	// StrictSubmit 为 true 时，未 Start 禁止 Submit（ErrNotStarted）。
	// 默认 false：未 Start 也可落库并进入内存队列，Start 后立即被消费。
	StrictSubmit bool

	// Store 作业与日志持久化；nil → MemoryStore。
	Store Store

	// Logger zap 日志；nil → nop。
	Logger *zap.Logger

	// Handlers Kind → Handler；也可事后 [Pool.Register]。
	Handlers map[string]Handler

	// DefaultMaxAttempts 提交未指定时的最大尝试次数；默认 3。
	DefaultMaxAttempts int

	// RetryBase / RetryMax 指数退避基数与上限；默认 2s / 5m。
	RetryBase time.Duration
	RetryMax  time.Duration

	// ShutdownTimeout Stop 等待在跑任务结束的上限；默认 30s。
	ShutdownTimeout time.Duration

	// PersistLogs 是否把 JobContext.Log 写入 Store；默认 true。
	PersistLogs *bool

	// OnEvent 可选池级事件钩子。
	OnEvent EventHandler

	// ResumeOnStart Start 时是否从 Store 恢复未完成作业；默认 true。
	ResumeOnStart *bool

	// Clock 可注入时钟（测试）；nil → time.Now。
	Clock func() time.Time
}

func (c Config) withDefaults() Config {
	if c.Name == "" {
		c.Name = "default"
	}
	if c.Workers <= 0 {
		c.Workers = 4
	}
	if c.QueueSize <= 0 {
		c.QueueSize = c.Workers * 64
	}
	if c.Overflow == "" {
		c.Overflow = OverflowReject
	}
	if c.DefaultMaxAttempts <= 0 {
		c.DefaultMaxAttempts = 3
	}
	if c.RetryBase <= 0 {
		c.RetryBase = 2 * time.Second
	}
	if c.RetryMax <= 0 {
		c.RetryMax = 5 * time.Minute
	}
	if c.ShutdownTimeout <= 0 {
		c.ShutdownTimeout = 30 * time.Second
	}
	if c.Logger == nil {
		c.Logger = zap.NewNop()
	}
	if c.Store == nil {
		c.Store = NewMemoryStore()
	}
	if c.Handlers == nil {
		c.Handlers = map[string]Handler{}
	}
	if c.PersistLogs == nil {
		t := true
		c.PersistLogs = &t
	}
	if c.ResumeOnStart == nil {
		t := true
		c.ResumeOnStart = &t
	}
	if c.Clock == nil {
		c.Clock = time.Now
	}
	return c
}

// backoff 第 attempt 次失败后的等待（attempt 从 1 起）。
func (c Config) backoff(attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	d := c.RetryBase
	for i := 1; i < attempt; i++ {
		d *= 2
		if d >= c.RetryMax {
			return c.RetryMax
		}
	}
	if d > c.RetryMax {
		return c.RetryMax
	}
	return d
}
