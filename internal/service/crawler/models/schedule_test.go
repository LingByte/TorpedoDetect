// Copyright (c) 2026 lingbyte. All rights reserved.

package models

import (
	"testing"
	"time"
)

func TestScheduleSaveListDelete(t *testing.T) {
	db := testDB(t)
	row := &Schedule{
		ScheduleID: "s1", Name: "n", Kind: "interval", EveryMS: 1000,
		Target: "t", Enabled: true, MissPolicy: "skip",
	}
	row.SetMeta(map[string]string{"k": "v"})
	at := time.Now().Add(time.Hour)
	row.NextRunAt = &at
	if err := (Schedule{}).Save(db, row); err != nil {
		t.Fatal(err)
	}
	got, err := (Schedule{}).GetByScheduleID(db, "s1")
	if err != nil || got.Meta()["k"] != "v" {
		t.Fatalf("%+v %v", got, err)
	}
	en, err := (Schedule{}).ListEnabled(db)
	if err != nil || len(en) != 1 {
		t.Fatal(en, err)
	}
	all, _ := (Schedule{}).ListAll(db)
	if len(all) != 1 {
		t.Fatal(all)
	}
	row.Enabled = false
	row.NextRunAt = nil
	if err := (Schedule{}).Save(db, row); err != nil {
		t.Fatal(err)
	}
	got, err = (Schedule{}).GetByScheduleID(db, "s1")
	if err != nil || got.Enabled || got.NextRunAt != nil {
		t.Fatalf("want cleared next: %+v", got)
	}

	if err := (Schedule{}).DeleteByScheduleID(db, "s1"); err != nil {
		t.Fatal(err)
	}
	if _, err := (Schedule{}).GetByScheduleID(db, "s1"); err != ErrScheduleNotFound {
		t.Fatal(err)
	}
	// hard delete frees schedule_id
	row2 := &Schedule{ScheduleID: "s1", Kind: "once", Target: "x", Enabled: true}
	if err := (Schedule{}).Save(db, row2); err != nil {
		t.Fatal(err)
	}
}
