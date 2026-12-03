// Copyright (c) 2026 lingbyte. All rights reserved.

package models

import (
	"errors"
	"time"

	"github.com/LingByte/TorpedoDetect/pkg/common"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

var ErrRiskEventNotFound = errors.New("crawler/models: risk event not found")

// RiskEvent is one persisted risk/cooldown incident for crawler sessions.
type RiskEvent struct {
	common.BaseModel
	EventID     string    `json:"eventId" gorm:"column:event_id;size:64;uniqueIndex;not null"`
	SessionID   string    `json:"sessionId" gorm:"column:session_id;size:64;index;not null"`
	JobID       string    `json:"jobId,omitempty" gorm:"column:job_id;size:64;index"`
	Hint        string    `json:"hint" gorm:"size:32;index"`     // cool bucket: risk|auth|rate
	ErrType     string    `json:"errType" gorm:"column:err_type;size:64;index"` // captcha|risk_control|…
	Error       string    `json:"error,omitempty" gorm:"size:2000"`
	CoolUntil   time.Time `json:"coolUntil" gorm:"index;not null"`
	CoolForMS   int64     `json:"coolForMs" gorm:"column:cool_for_ms;not null"`
	Platform    string    `json:"platform,omitempty" gorm:"size:32;index"`
	TriggeredAt time.Time `json:"triggeredAt" gorm:"index;not null"`
}

func (RiskEvent) TableName() string { return TableRiskEvents }

// Append inserts one risk event.
func (RiskEvent) Append(db *gorm.DB, in *RiskEvent) error {
	if db == nil || in == nil || in.SessionID == "" {
		return ErrRiskEventNotFound
	}
	if in.EventID == "" {
		in.EventID = uuid.NewString()
	}
	if in.TriggeredAt.IsZero() {
		in.TriggeredAt = time.Now()
	}
	if in.CoolUntil.IsZero() {
		in.CoolUntil = in.TriggeredAt
	}
	if in.CoolForMS <= 0 && !in.CoolUntil.IsZero() {
		in.CoolForMS = in.CoolUntil.Sub(in.TriggeredAt).Milliseconds()
		if in.CoolForMS < 0 {
			in.CoolForMS = 0
		}
	}
	return db.Create(in).Error
}

// ListBySessionID returns newest-first events. limit<=0 → 100.
func (RiskEvent) ListBySessionID(db *gorm.DB, sessionID string, limit int) ([]RiskEvent, error) {
	if db == nil || sessionID == "" {
		return nil, nil
	}
	if limit <= 0 {
		limit = 100
	}
	var rows []RiskEvent
	err := db.Where("session_id = ?", sessionID).
		Order("triggered_at DESC, id DESC").
		Limit(limit).
		Find(&rows).Error
	return rows, err
}

// ListRecent returns newest-first across sessions.
func (RiskEvent) ListRecent(db *gorm.DB, limit int) ([]RiskEvent, error) {
	if db == nil {
		return nil, nil
	}
	if limit <= 0 {
		limit = 100
	}
	var rows []RiskEvent
	err := db.Order("triggered_at DESC, id DESC").Limit(limit).Find(&rows).Error
	return rows, err
}
