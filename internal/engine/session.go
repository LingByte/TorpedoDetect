// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package engine

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/LingByte/TorpedoDetect/internal/configs"
	"github.com/LingByte/TorpedoDetect/internal/models"
	"github.com/LingByte/TorpedoDetect/pkg/goofish"
	"github.com/LingByte/TorpedoDetect/pkg/goofish/browser"
	gfsession "github.com/LingByte/TorpedoDetect/pkg/goofish/session"
	"gorm.io/gorm"
)

// ErrNoLeaseableSession means pool has no ready/busy session worth waiting for (e.g. all need_login).
var ErrNoLeaseableSession = errors.New("no leaseable session")

// Lease holds a rented Session + goofish.Collector (browser or test fake).
type Lease struct {
	Row       *models.Session
	Sess      *gfsession.Session // nil when using injected fake collector
	Collector goofish.Collector
}

// AcquireFunc opens a session lease; tests inject a fake.
type AcquireFunc func(ctx context.Context, db *gorm.DB, cfg *configs.Config) (*Lease, error)

const defaultSessionWait = 4 * time.Minute

// AcquireReadySession waits for a Ready Session (single browser) then opens goofish.
// Cold-start 会同时投很多 merchant.fetch；若 enrich 正占着唯一会话，这里排队等待而不是立刻失败进死信。
func AcquireReadySession(ctx context.Context, db *gorm.DB, cfg *configs.Config) (*Lease, error) {
	if db == nil {
		return nil, fmt.Errorf("database not configured")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	deadline := time.Now().Add(defaultSessionWait)
	var last error
	for {
		lease, err := tryClaimReadySession(db, cfg)
		if err == nil {
			return lease, nil
		}
		last = err
		if !sessionPoolWorthWaiting(db) {
			return nil, fmt.Errorf("%w: %v", ErrNoLeaseableSession, err)
		}
		remain := time.Until(deadline)
		if remain <= 0 {
			return nil, fmt.Errorf("no ready session after wait: %w", last)
		}
		wait := 500 * time.Millisecond
		if wait > remain {
			wait = remain
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
}

func sessionPoolWorthWaiting(db *gorm.DB) bool {
	var n int64
	_ = db.Model(&models.Session{}).
		Where("enabled = ? AND status IN ?", true, []models.SessionStatus{
			models.SessionStatusReady,
			models.SessionStatusBusy,
		}).Count(&n).Error
	return n > 0
}

func tryClaimReadySession(db *gorm.DB, cfg *configs.Config) (*Lease, error) {
	var row models.Session
	err := db.Where("enabled = ? AND status = ?", true, models.SessionStatusReady).
		Order("priority DESC, last_used_at ASC").
		First(&row).Error
	if err != nil {
		return nil, err
	}

	now := time.Now()
	// CAS：避免 enrich / merchant 双开同一 Profile
	res := db.Model(&models.Session{}).
		Where("id = ? AND status = ? AND enabled = ?", row.ID, models.SessionStatusReady, true).
		Updates(map[string]any{
			"status":       models.SessionStatusBusy,
			"last_used_at": now,
			"use_count":    gorm.Expr("use_count + 1"),
		})
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	row.Status = models.SessionStatusBusy
	row.LastUsedAt = &now
	row.UseCount++

	headless := true
	if cfg != nil {
		headless = cfg.Radar.Headless
	}
	if row.HeadlessOverride != nil {
		headless = *row.HeadlessOverride
	}
	sess, err := gfsession.New(gfsession.Config{
		ProfileDir: row.ProfileDir,
		Headless:   headless,
	})
	if err != nil {
		_ = db.Model(&row).Update("status", models.SessionStatusReady).Error
		return nil, err
	}

	col := browser.New(sess)
	if cfg != nil && cfg.Radar.MaxEnrich > 0 {
		col.MaxEnrich = cfg.Radar.MaxEnrich
	}
	return &Lease{Row: &row, Sess: sess, Collector: col}, nil
}

// ReclaimOrphanBusySessions turns leftover busy → ready after process restart.
func ReclaimOrphanBusySessions(db *gorm.DB) (int64, error) {
	if db == nil {
		return 0, nil
	}
	res := db.Model(&models.Session{}).
		Where("enabled = ? AND status = ?", true, models.SessionStatusBusy).
		Update("status", models.SessionStatusReady)
	return res.RowsAffected, res.Error
}

// MarkNeedLogin records login expiry so Release will not flip back to ready.
func (l *Lease) MarkNeedLogin(db *gorm.DB) {
	if l == nil || l.Row == nil || db == nil {
		return
	}
	l.Row.Status = models.SessionStatusNeedLogin
	l.Row.LoggedIn = false
	_ = db.Model(l.Row).Updates(map[string]any{
		"status":    models.SessionStatusNeedLogin,
		"logged_in": false,
	}).Error
}

// Release returns the session to the pool (ready only if still busy).
func (l *Lease) Release(db *gorm.DB) {
	if l == nil {
		return
	}
	if l.Sess != nil {
		_ = l.Sess.Close()
		l.Sess = nil
		l.Collector = nil
	}
	if db != nil && l.Row != nil {
		if l.Row.Status == models.SessionStatusBusy {
			l.Row.MarkReady()
			_ = db.Model(l.Row).Update("status", l.Row.Status).Error
		}
	}
}

// finishScan marks scan run terminal state.
func finishScan(db *gorm.DB, run *models.ScanRun, status string, errMsg string) {
	now := time.Now()
	run.Status = status
	run.FinishedAt = &now
	run.ErrorMessage = errMsg
	_ = db.Save(run).Error
}
