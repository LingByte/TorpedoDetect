// Copyright (c) 2026 lingbyte. All rights reserved.

package workpool

import (
	"testing"
	"time"
)

func TestPersistRoundTrip(t *testing.T) {
	db := testWorkDB(t)
	j := &Job{
		ID: "p1", Target: "t", Priority: 3, Status: JobQueued,
		Attempts: 1, MaxTries: 2, Meta: map[string]string{"k": "v"},
		StartedAt: time.Now().Add(-time.Minute), Err: "",
	}
	if err := saveJobDB(db, j); err != nil {
		t.Fatal(err)
	}
	got, err := getJobDB(db, "p1")
	if err != nil || got.Target != "t" || got.Meta["k"] != "v" || got.Priority != 3 {
		t.Fatalf("%+v %v", got, err)
	}
	_ = appendLogDB(db, TaskLog{JobID: "p1", Level: LogInfo, Message: "hi", Fields: map[string]string{"a": "b"}})
	logs, err := listLogsDB(db, "p1", 0)
	if err != nil || len(logs) != 1 || logs[0].Fields["a"] != "b" {
		t.Fatalf("%+v %v", logs, err)
	}
	list, err := listJobsDB(db, JobQueued)
	if err != nil || len(list) != 1 {
		t.Fatalf("%v %v", list, err)
	}
	if err := saveJobDB(nil, j); err != nil {
		t.Fatal(err)
	}
	if _, err := getJobDB(nil, "p1"); err != ErrTaskNotFound {
		t.Fatalf("%v", err)
	}
}
