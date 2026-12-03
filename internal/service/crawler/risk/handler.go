// Copyright (c) 2026 lingbyte. All rights reserved.

package risk

import (
	"context"
	"time"
)

// Incident is the input to Apply (session cool + optional persist).
type Incident struct {
	SessionID string
	JobID     string
	Hint      string
	ErrType   string // optional explicit type from adapter
	Err       error
	Platform  string
}

// Handler cools sessions when fetch results carry a RiskHint or error.
type Handler struct {
	Cooler Cooler
	Policy Policy
	Store  Store
	// Now overrides time.Now in tests.
	Now func() time.Time
}

// NewHandler builds a Handler with DefaultPolicy.
func NewHandler(cooler Cooler) Handler {
	return Handler{Cooler: cooler, Policy: DefaultPolicy()}
}

// WithStore returns a copy with persistence enabled.
func (h Handler) WithStore(store Store) Handler {
	h.Store = store
	return h
}

// Apply optionally cools the session and appends a typed risk event.
// Cool only when a cool-bucket Hint is present (risk|auth|rate).
// Timeout/browser/etc. still persist ErrType without cooling when Store is set.
func (h Handler) Apply(ctx context.Context, in Incident) error {
	if in.SessionID == "" {
		return nil
	}
	hint := in.Hint
	if hint == HintNone && in.Err != nil {
		hint = Classify(in.Err)
	}
	errType := ResolveErrType(in.ErrType, in.Err, hint)
	if hint == HintNone && errType == ErrTypeNone && in.Err == nil {
		return nil
	}

	now := time.Now()
	if h.Now != nil {
		now = h.Now()
	}
	var coolFor time.Duration
	until := now
	if hint != HintNone && h.Cooler != nil {
		coolFor = h.Policy.Duration(hint)
		until = now.Add(coolFor)
		h.Cooler.Cool(in.SessionID, until)
	}

	if h.Store != nil {
		ev := Event{
			SessionID:   in.SessionID,
			JobID:       in.JobID,
			Hint:        hint,
			ErrType:     errType,
			CoolUntil:   until,
			CoolFor:     coolFor,
			Platform:    in.Platform,
			TriggeredAt: now,
		}
		if in.Err != nil {
			ev.Error = in.Err.Error()
		}
		_ = h.Store.Append(ctx, ev)
	}
	return nil
}
