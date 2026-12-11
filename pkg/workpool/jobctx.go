// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package workpool

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"go.uber.org/zap"
)

type jobContext struct {
	context.Context
	pool   *Pool
	job    Job
	result json.RawMessage
}

func (c *jobContext) Job() Job { return c.job }

func (c *jobContext) Attempt() int { return c.job.Attempts }

func (c *jobContext) SetResult(v any) error {
	if v == nil {
		c.result = nil
		return nil
	}
	switch x := v.(type) {
	case json.RawMessage:
		c.result = append(json.RawMessage(nil), x...)
		return nil
	case []byte:
		c.result = append(json.RawMessage(nil), x...)
		return nil
	default:
		b, err := json.Marshal(v)
		if err != nil {
			return err
		}
		c.result = b
		return nil
	}
}

func (c *jobContext) Infof(format string, args ...any) {
	c.Log("info", fmt.Sprintf(format, args...))
}

func (c *jobContext) Warnf(format string, args ...any) {
	c.Log("warn", fmt.Sprintf(format, args...))
}

func (c *jobContext) Errorf(format string, args ...any) {
	c.Log("error", fmt.Sprintf(format, args...))
}

func (c *jobContext) Log(level, msg string, fields ...zapField) {
	if level == "" {
		level = "info"
	}
	fieldMap := map[string]any{}
	zaps := make([]zap.Field, 0, len(fields)+2)
	zaps = append(zaps, zap.String("jobId", c.job.ID), zap.String("kind", c.job.Kind))
	for _, f := range fields {
		fieldMap[f.Key] = f.Value
		zaps = append(zaps, zap.Any(f.Key, f.Value))
	}

	switch level {
	case "debug":
		c.pool.cfg.Logger.Debug(msg, zaps...)
	case "warn":
		c.pool.cfg.Logger.Warn(msg, zaps...)
	case "error":
		c.pool.cfg.Logger.Error(msg, zaps...)
	default:
		c.pool.cfg.Logger.Info(msg, zaps...)
	}

	if c.pool.cfg.PersistLogs == nil || !*c.pool.cfg.PersistLogs {
		return
	}
	fieldsJSON := ""
	if len(fieldMap) > 0 {
		b, _ := json.Marshal(fieldMap)
		fieldsJSON = string(b)
	}
	_ = c.pool.cfg.Store.AppendLog(c, JobLog{
		JobID:     c.job.ID,
		Pool:      c.pool.cfg.Name,
		Level:     level,
		Message:   msg,
		Fields:    fieldsJSON,
		CreatedAt: c.pool.cfg.Clock(),
	})
}

// waitUntil 等到 scheduled 或 ctx 取消。
func waitUntil(ctx context.Context, clock func() time.Time, when time.Time) error {
	now := clock()
	if !when.After(now) {
		return nil
	}
	timer := time.NewTimer(when.Sub(now))
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
