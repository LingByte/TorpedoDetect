// Copyright (c) 2026 lingbyte. All rights reserved.

package risk

import (
	"context"
	"time"
)

// Event is one risk incident ready for persistence / audit.
type Event struct {
	SessionID   string
	JobID       string
	Hint        string
	ErrType     string
	Error       string
	CoolUntil   time.Time
	CoolFor     time.Duration
	Platform    string
	TriggeredAt time.Time
}

// Store persists risk events. Optional on Handler.
type Store interface {
	Append(ctx context.Context, ev Event) error
}

// MemoryStore keeps events in process memory (tests / no-DB).
type MemoryStore struct {
	Events []Event
}

// Append implements Store.
func (m *MemoryStore) Append(_ context.Context, ev Event) error {
	if m == nil {
		return nil
	}
	m.Events = append(m.Events, ev)
	return nil
}
