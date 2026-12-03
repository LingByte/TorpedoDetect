// Copyright (c) 2026 lingbyte. All rights reserved.

package scheduler

import (
	"errors"
	"time"
)

var (
	ErrNotFound      = errors.New("crawler/scheduler: schedule not found")
	ErrInvalidSpec   = errors.New("crawler/scheduler: invalid spec")
	ErrNotStarted    = errors.New("crawler/scheduler: not started")
	ErrAlreadyExists = errors.New("crawler/scheduler: already exists")
	ErrExhausted     = errors.New("crawler/scheduler: max runs exhausted")
	ErrDisabled      = errors.New("crawler/scheduler: schedule disabled")
)

// Kind selects how NextRun is computed.
type Kind string

const (
	// KindCron fires on a cron / @hourly / @every expression (Expr).
	KindCron Kind = "cron"
	// KindInterval fires every Every duration.
	KindInterval Kind = "interval"
	// KindAt fires once at At (then disables).
	KindAt Kind = "at"
	// KindOnce fires as soon as possible once (then disables).
	KindOnce Kind = "once"
)

// MissPolicy controls overdue schedules after restart / downtime.
type MissPolicy string

const (
	// MissSkip jumps to the next future slot (default).
	MissSkip MissPolicy = "skip"
	// MissCatchUp fires once immediately, then reschedules from now.
	MissCatchUp MissPolicy = "catch_up"
)

// Spec is the API input for adding/updating a schedule.
type Spec struct {
	ID         string
	Name       string
	Kind       Kind
	Expr       string        // cron text when KindCron
	Every      time.Duration // when KindInterval
	At         time.Time     // when KindAt
	Target     string
	Priority   int
	Meta       map[string]string
	Enabled    bool
	Miss       MissPolicy
	MaxRuns    int // 0 = unlimited; once/at force 1 if 0
	RunNow     bool // if true, also enqueue immediately on Add (in addition to schedule)
}

// Entry is a runtime + persisted view of a schedule.
type Entry struct {
	Spec
	RunCount  int
	LastRunAt time.Time
	NextRunAt time.Time
	LastError string
}
