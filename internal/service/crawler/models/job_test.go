// Copyright (c) 2026 lingbyte. All rights reserved.

package models

import (
	"testing"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func testDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:crawler_models?mode=memory&cache=shared"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := AutoMigrate(db); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestJobSaveGetListMeta(t *testing.T) {
	db := testDB(t)
	j := &Job{JobID: "j1", Target: "t", Status: "queued", Priority: 2}
	j.SetMeta(map[string]string{"a": "b"})
	if err := (Job{}).Save(db, j); err != nil {
		t.Fatal(err)
	}
	j.Status = "running"
	j.Attempts = 1
	if err := (Job{}).Save(db, j); err != nil {
		t.Fatal(err)
	}
	got, err := (Job{}).GetByJobID(db, "j1")
	if err != nil || got.Status != "running" || got.Meta()["a"] != "b" {
		t.Fatalf("%+v %v", got, err)
	}
	list, err := (Job{}).ListByStatus(db, "running")
	if err != nil || len(list) != 1 {
		t.Fatalf("%v %v", list, err)
	}

	now := time.Now()
	j.StartedAt = &now
	j.Finished = &now
	if err := (Job{}).Save(db, j); err != nil {
		t.Fatal(err)
	}
	j.StartedAt = nil
	j.Finished = nil
	if err := (Job{}).Save(db, j); err != nil {
		t.Fatal(err)
	}
	got, err = (Job{}).GetByJobID(db, "j1")
	if err != nil || got.StartedAt != nil || got.Finished != nil {
		t.Fatalf("want cleared times, got %+v", got)
	}

	if _, err := (Job{}).GetByJobID(db, "missing"); err != ErrJobNotFound {
		t.Fatalf("%v", err)
	}
	if err := (Job{}).Save(nil, j); err != ErrJobNotFound {
		t.Fatalf("%v", err)
	}
}

func TestJobLogAppendList(t *testing.T) {
	db := testDB(t)
	_ = (Job{}).Save(db, &Job{JobID: "j1", Status: "running"})
	for i := 0; i < 5; i++ {
		l := &JobLog{JobID: "j1", Level: "info", Message: "m", At: time.Now().Add(time.Duration(i) * time.Millisecond)}
		l.SetFields(map[string]string{"i": "x"})
		if err := (JobLog{}).Append(db, l); err != nil {
			t.Fatal(err)
		}
	}
	all, err := (JobLog{}).ListByJobID(db, "j1", 0)
	if err != nil || len(all) != 5 {
		t.Fatalf("%d %v", len(all), err)
	}
	tail, err := (JobLog{}).ListByJobID(db, "j1", 2)
	if err != nil || len(tail) != 2 {
		t.Fatalf("%d %v", len(tail), err)
	}
	if err := (JobLog{}).Append(db, &JobLog{}); err != ErrJobNotFound {
		t.Fatalf("%v", err)
	}
}
