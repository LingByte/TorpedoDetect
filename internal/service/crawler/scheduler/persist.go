// Copyright (c) 2026 lingbyte. All rights reserved.

package scheduler

import (
	"time"

	crawmodels "github.com/LingByte/TorpedoDetect/internal/service/crawler/models"
	"gorm.io/gorm"
)

func entryToModel(e *Entry) *crawmodels.Schedule {
	row := &crawmodels.Schedule{
		ScheduleID: e.ID,
		Name:       e.Name,
		Kind:       string(e.Kind),
		Expr:       e.Expr,
		EveryMS:    e.Every.Milliseconds(),
		Target:     e.Target,
		Priority:   e.Priority,
		Enabled:    e.Enabled,
		MissPolicy: string(e.Miss),
		MaxRuns:    e.MaxRuns,
		RunCount:   e.RunCount,
		LastError:  e.LastError,
	}
	row.SetMeta(e.Meta)
	if !e.At.IsZero() {
		t := e.At
		row.At = &t
	}
	if !e.LastRunAt.IsZero() {
		t := e.LastRunAt
		row.LastRunAt = &t
	}
	if !e.NextRunAt.IsZero() {
		t := e.NextRunAt
		row.NextRunAt = &t
	}
	return row
}

func modelToEntry(row *crawmodels.Schedule) Entry {
	e := Entry{
		Spec: Spec{
			ID:       row.ScheduleID,
			Name:     row.Name,
			Kind:     Kind(row.Kind),
			Expr:     row.Expr,
			Every:    time.Duration(row.EveryMS) * time.Millisecond,
			Target:   row.Target,
			Priority: row.Priority,
			Meta:     row.Meta(),
			Enabled:  row.Enabled,
			Miss:     MissPolicy(row.MissPolicy),
			MaxRuns:  row.MaxRuns,
		},
		RunCount:  row.RunCount,
		LastError: row.LastError,
	}
	if row.At != nil {
		e.At = *row.At
	}
	if row.LastRunAt != nil {
		e.LastRunAt = *row.LastRunAt
	}
	if row.NextRunAt != nil {
		e.NextRunAt = *row.NextRunAt
	}
	if e.Miss == "" {
		e.Miss = MissSkip
	}
	return e
}

func saveEntry(db *gorm.DB, e *Entry) error {
	if db == nil {
		return nil
	}
	return (crawmodels.Schedule{}).Save(db, entryToModel(e))
}

func loadAll(db *gorm.DB) ([]Entry, error) {
	if db == nil {
		return nil, nil
	}
	rows, err := (crawmodels.Schedule{}).ListAll(db)
	if err != nil {
		return nil, err
	}
	out := make([]Entry, 0, len(rows))
	for i := range rows {
		out = append(out, modelToEntry(&rows[i]))
	}
	return out, nil
}

func deleteEntry(db *gorm.DB, id string) error {
	if db == nil {
		return nil
	}
	return (crawmodels.Schedule{}).DeleteByScheduleID(db, id)
}

func appendRun(db *gorm.DB, scheduleID, jobID, trigger string, at time.Time, ferr error) error {
	if db == nil || scheduleID == "" {
		return nil
	}
	row := &crawmodels.ScheduleRun{
		ScheduleID:  scheduleID,
		JobID:       jobID,
		Trigger:     trigger,
		TriggeredAt: at,
		Status:      "ok",
	}
	if ferr != nil {
		row.Status = "dispatch_failed"
		row.Error = ferr.Error()
	}
	return (crawmodels.ScheduleRun{}).Append(db, row)
}

func listRuns(db *gorm.DB, scheduleID string, limit int) ([]crawmodels.ScheduleRun, error) {
	return (crawmodels.ScheduleRun{}).ListByScheduleID(db, scheduleID, limit)
}
