// Copyright (c) 2026 lingbyte. All rights reserved.

package workpool

import (
	"context"
	"testing"
)

func TestDBTaskLoggerLevels(t *testing.T) {
	db := testWorkDB(t)
	ctx := context.Background()
	_ = saveJobDB(db, &Job{ID: "j", Status: JobRunning})
	log := newDBTaskLogger(ctx, db, "j")
	log.Info("i", "a", "1")
	log.Warn("w", "a", "2")
	log.Error("e", "a", "3")
	log.Debug("d")
	logs, err := listLogsDB(db, "j", 0)
	if err != nil || len(logs) != 4 {
		t.Fatalf("logs=%d err=%v", len(logs), err)
	}
	if logs[0].Level != LogInfo || logs[0].Fields["a"] != "1" {
		t.Fatalf("%+v", logs[0])
	}
}

func TestDBTaskLoggerNilDB(t *testing.T) {
	log := newDBTaskLogger(context.Background(), nil, "j")
	log.Info("noop")
}
