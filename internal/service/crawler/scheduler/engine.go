// Copyright (c) 2026 lingbyte. All rights reserved.

package scheduler

import (
	"context"
	"sync"
	"time"

	crawmodels "github.com/LingByte/TorpedoDetect/internal/service/crawler/models"
	"github.com/LingByte/TorpedoDetect/internal/service/crawler/workpool"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Dispatch enqueues a crawl job when a schedule fires.
type Dispatch func(ctx context.Context, job workpool.Job) error

// Engine manages timed schedules: cron / interval / at / once,
// restart recovery, miss policies, and TriggerNow.
type Engine struct {
	db       *gorm.DB
	dispatch Dispatch
	tick     time.Duration

	mu      sync.Mutex
	entries map[string]*Entry
	firing  map[string]bool // in-flight claim to prevent double dispatch
	started bool
	cancel  context.CancelFunc
	wg      sync.WaitGroup
	fireWG  sync.WaitGroup // in-flight fireOne (tick / TriggerNow / Add)
}

// New builds a scheduler. db may be nil (memory-only).
func New(db *gorm.DB) *Engine {
	return &Engine{
		db:      db,
		tick:    time.Second,
		entries: make(map[string]*Entry),
		firing:  make(map[string]bool),
	}
}

// Start loads persisted schedules, applies miss policy, and begins the ticker.
func (e *Engine) Start(ctx context.Context, dispatch Dispatch) error {
	e.mu.Lock()
	if e.started {
		e.mu.Unlock()
		return nil
	}
	e.dispatch = dispatch
	if err := e.recoverLocked(time.Now()); err != nil {
		e.mu.Unlock()
		return err
	}
	runCtx, cancel := context.WithCancel(ctx)
	e.cancel = cancel
	e.started = true
	e.mu.Unlock()

	e.wg.Add(1)
	go func() {
		defer e.wg.Done()
		e.loop(runCtx)
	}()
	return nil
}

func (e *Engine) recoverLocked(now time.Time) error {
	rows, err := loadAll(e.db)
	if err != nil {
		return err
	}
	for i := range rows {
		ent := rows[i]
		if ent.Enabled {
			e.reconcileLocked(&ent, now, true)
		}
		cp := ent
		e.entries[cp.ID] = &cp
		_ = saveEntry(e.db, &cp)
	}
	return nil
}

// reconcileLocked computes NextRunAt. recovering=true applies MissPolicy for overdue.
func (e *Engine) reconcileLocked(ent *Entry, now time.Time, recovering bool) {
	if exhausted(ent) {
		ent.Enabled = false
		ent.NextRunAt = time.Time{}
		return
	}
	switch ent.Kind {
	case KindOnce:
		ent.NextRunAt = now
		return
	case KindAt:
		if ent.At.After(now) {
			ent.NextRunAt = ent.At
			return
		}
		if recovering && ent.Miss == MissCatchUp && (ent.MaxRuns == 0 || ent.RunCount < ent.MaxRuns) {
			ent.NextRunAt = now
			return
		}
		ent.Enabled = false
		ent.NextRunAt = time.Time{}
		return
	}

	overdue := !ent.NextRunAt.IsZero() && !ent.NextRunAt.After(now)
	if recovering && overdue && ent.Miss == MissCatchUp {
		ent.NextRunAt = now
		return
	}

	base := now
	if !recovering && !ent.NextRunAt.IsZero() && ent.NextRunAt.After(now) {
		return
	}
	next, err := nextAfter(ent.Spec, base)
	if err != nil || next.IsZero() {
		ent.Enabled = false
		ent.NextRunAt = time.Time{}
		ent.LastError = errString(err)
		return
	}
	for !next.After(now) {
		n2, err := nextAfter(ent.Spec, next)
		if err != nil || n2.IsZero() || !n2.After(next) {
			break
		}
		next = n2
	}
	ent.NextRunAt = next
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func (e *Engine) loop(ctx context.Context) {
	t := time.NewTicker(e.tick)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			e.fireDue(ctx, now)
		}
	}
}

func (e *Engine) fireDue(ctx context.Context, now time.Time) {
	e.mu.Lock()
	ids := make([]string, 0)
	for id, ent := range e.entries {
		if ent.Enabled && !ent.NextRunAt.IsZero() && !ent.NextRunAt.After(now) && !e.firing[id] {
			ids = append(ids, id)
		}
	}
	e.mu.Unlock()
	// Parallel so one blocked AdmitBlock dispatch cannot stall other schedules.
	for _, id := range ids {
		e.spawnFire(ctx, id, now, false)
	}
}

func (e *Engine) spawnFire(ctx context.Context, id string, now time.Time, manual bool) {
	e.fireWG.Add(1)
	go func() {
		defer e.fireWG.Done()
		_ = e.fireOne(ctx, id, now, manual)
	}()
}

func (e *Engine) fireOne(ctx context.Context, id string, now time.Time, manual bool) error {
	e.mu.Lock()
	ent, ok := e.entries[id]
	if !ok {
		e.mu.Unlock()
		return ErrNotFound
	}
	if e.firing[id] {
		e.mu.Unlock()
		return nil
	}
	if manual {
		if exhausted(ent) {
			e.mu.Unlock()
			return ErrExhausted
		}
		if !ent.Enabled {
			e.mu.Unlock()
			return ErrDisabled
		}
	} else if !ent.Enabled || exhausted(ent) || ent.NextRunAt.IsZero() || ent.NextRunAt.After(now) {
		e.mu.Unlock()
		return nil
	}
	// Claim before unlock so tick + TriggerNow cannot double-dispatch.
	e.firing[id] = true
	dispatch := e.dispatch
	trigger := "schedule"
	if manual {
		trigger = "manual"
	}
	job := workpool.Job{
		ID:       uuid.NewString(), // stable id for schedule_run ↔ crawler_jobs
		Target:   ent.Target,
		Priority: ent.Priority,
		Meta:     copyMeta(ent.Meta),
	}
	if job.Meta == nil {
		job.Meta = map[string]string{}
	}
	job.Meta["schedule_id"] = ent.ID
	job.Meta["trigger"] = trigger
	scheduleID := ent.ID
	e.mu.Unlock()

	var ferr error
	if dispatch != nil {
		ferr = dispatch(ctx, job)
	}
	_ = appendRun(e.db, scheduleID, job.ID, trigger, now, ferr)

	e.mu.Lock()
	defer e.mu.Unlock()
	delete(e.firing, id)
	ent, ok = e.entries[id]
	if !ok {
		return ferr
	}
	ent.LastRunAt = now
	ent.RunCount++
	if ferr != nil {
		ent.LastError = ferr.Error()
	} else {
		ent.LastError = ""
	}

	oneShot := ent.Kind == KindOnce || ent.Kind == KindAt
	if exhausted(ent) || oneShot {
		ent.Enabled = false
		ent.NextRunAt = time.Time{}
	} else if !manual {
		next, err := nextAfter(ent.Spec, now)
		if err != nil || next.IsZero() {
			ent.Enabled = false
			ent.NextRunAt = time.Time{}
			if err != nil {
				ent.LastError = err.Error()
			}
		} else {
			ent.NextRunAt = next
		}
	} else if ent.Enabled && (ent.NextRunAt.IsZero() || !ent.NextRunAt.After(now)) {
		next, err := nextAfter(ent.Spec, now)
		if err == nil && !next.IsZero() {
			ent.NextRunAt = next
		}
	}
	_ = saveEntry(e.db, ent)
	return ferr
}

func copyMeta(m map[string]string) map[string]string {
	if m == nil {
		return nil
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// Stop cancels the ticker loop.
func (e *Engine) Stop() error {
	e.mu.Lock()
	if !e.started {
		e.mu.Unlock()
		return nil
	}
	e.started = false
	cancel := e.cancel
	e.cancel = nil
	e.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	e.wg.Wait()
	e.fireWG.Wait()
	return nil
}

// Add registers a schedule (enabled by default).
func (e *Engine) Add(spec Spec) (Entry, error) {
	if err := normalizeSpec(&spec); err != nil {
		return Entry{}, err
	}
	if spec.ID == "" {
		spec.ID = uuid.NewString()
	}
	spec.Enabled = true

	now := time.Now()
	ent := Entry{Spec: spec}
	e.reconcileLocked(&ent, now, false)
	if spec.Kind == KindOnce {
		ent.NextRunAt = now
	}

	e.mu.Lock()
	if _, exists := e.entries[spec.ID]; exists {
		e.mu.Unlock()
		return Entry{}, ErrAlreadyExists
	}
	cp := ent
	e.entries[cp.ID] = &cp
	_ = saveEntry(e.db, &cp)
	started := e.started
	runNow := spec.RunNow || spec.Kind == KindOnce
	id := cp.ID
	out := cp
	e.mu.Unlock()

	if runNow && started {
		// Sync fire so Add returns post-run snapshot for once/RunNow.
		_ = e.fireOne(context.Background(), id, now, true)
		e.mu.Lock()
		if cur, ok := e.entries[id]; ok {
			out = *cur
		}
		e.mu.Unlock()
	}
	return out, nil
}

// Remove deletes a schedule.
func (e *Engine) Remove(id string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if _, ok := e.entries[id]; !ok {
		return ErrNotFound
	}
	delete(e.entries, id)
	delete(e.firing, id)
	return deleteEntry(e.db, id)
}

// Enable re-enables a schedule and recomputes NextRunAt.
func (e *Engine) Enable(id string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	ent, ok := e.entries[id]
	if !ok {
		return ErrNotFound
	}
	if exhausted(ent) {
		ent.Enabled = false
		ent.NextRunAt = time.Time{}
		_ = saveEntry(e.db, ent)
		return ErrExhausted
	}
	ent.Enabled = true
	e.reconcileLocked(ent, time.Now(), false)
	_ = saveEntry(e.db, ent)
	return nil
}

// Disable stops future automatic and manual fires until Enable.
func (e *Engine) Disable(id string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	ent, ok := e.entries[id]
	if !ok {
		return ErrNotFound
	}
	ent.Enabled = false
	_ = saveEntry(e.db, ent)
	return nil
}

// TriggerNow enqueues one job immediately (does not wait for NextRunAt).
func (e *Engine) TriggerNow(ctx context.Context, id string) error {
	e.mu.Lock()
	started := e.started
	_, ok := e.entries[id]
	e.mu.Unlock()
	if !started {
		return ErrNotStarted
	}
	if !ok {
		return ErrNotFound
	}
	return e.fireOne(ctx, id, time.Now(), true) // sync so caller sees LastError/RunCount
}

// Get returns a schedule snapshot.
func (e *Engine) Get(id string) (Entry, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	ent, ok := e.entries[id]
	if !ok {
		return Entry{}, ErrNotFound
	}
	cp := *ent
	cp.Meta = copyMeta(ent.Meta)
	return cp, nil
}

// List returns all schedules.
func (e *Engine) List() []Entry {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]Entry, 0, len(e.entries))
	for _, ent := range e.entries {
		cp := *ent
		cp.Meta = copyMeta(ent.Meta)
		out = append(out, cp)
	}
	return out
}

// ListRuns returns recent fire records for a schedule (newest first).
// Works from DB even after the schedule was Removed (audit trail).
func (e *Engine) ListRuns(scheduleID string, limit int) ([]crawmodels.ScheduleRun, error) {
	if scheduleID == "" {
		return nil, ErrNotFound
	}
	return listRuns(e.db, scheduleID, limit)
}
