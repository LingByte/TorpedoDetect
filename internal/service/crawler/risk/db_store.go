// Copyright (c) 2026 lingbyte. All rights reserved.

package risk

import (
	"context"

	crawmodels "github.com/LingByte/TorpedoDetect/internal/service/crawler/models"
	"gorm.io/gorm"
)

// DBStore writes risk events to crawler_risk_events.
type DBStore struct {
	DB *gorm.DB
}

// Append implements Store.
func (s DBStore) Append(_ context.Context, ev Event) error {
	if s.DB == nil {
		return nil
	}
	row := &crawmodels.RiskEvent{
		SessionID:   ev.SessionID,
		JobID:       ev.JobID,
		Hint:        ev.Hint,
		ErrType:     ev.ErrType,
		Error:       ev.Error,
		CoolUntil:   ev.CoolUntil,
		CoolForMS:   ev.CoolFor.Milliseconds(),
		Platform:    ev.Platform,
		TriggeredAt: ev.TriggeredAt,
	}
	return (crawmodels.RiskEvent{}).Append(s.DB, row)
}

// NewDBStore returns a Store or nil when db is nil.
func NewDBStore(db *gorm.DB) Store {
	if db == nil {
		return nil
	}
	return DBStore{DB: db}
}
