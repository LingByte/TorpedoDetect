// Copyright (c) 2026 lingbyte. All rights reserved.

package models

import (
	"testing"
	"time"
)

func TestScheduleRunAppendList(t *testing.T) {
	db := testDB(t)
	at := time.Now().UTC().Truncate(time.Millisecond)
	for i := 0; i < 3; i++ {
		row := &ScheduleRun{
			ScheduleID:  "sch1",
			JobID:       "j",
			Trigger:     "schedule",
			Status:      "ok",
			TriggeredAt: at.Add(time.Duration(i) * time.Millisecond),
		}
		if err := (ScheduleRun{}).Append(db, row); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := (ScheduleRun{}).ListByScheduleID(db, "sch1", 2)
	if err != nil || len(rows) != 2 {
		t.Fatalf("%d %v", len(rows), err)
	}
	if !rows[0].TriggeredAt.After(rows[1].TriggeredAt) && !rows[0].TriggeredAt.Equal(rows[1].TriggeredAt) {
		t.Fatalf("want newest first: %+v", rows)
	}
	if err := (ScheduleRun{}).Append(db, &ScheduleRun{}); err != ErrScheduleRunNotFound {
		t.Fatal(err)
	}
}
