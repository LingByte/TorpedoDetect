// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package engine

import (
	"context"
	"testing"
	"time"

	"github.com/LingByte/TorpedoDetect/internal/models"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

func setupSessionDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:sess_"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&models.Session{}); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestReclaimOrphanBusySessions(t *testing.T) {
	db := setupSessionDB(t)
	row := &models.Session{
		Name: "t", ProfileDir: "p1", Status: models.SessionStatusBusy, Enabled: true, LoggedIn: true,
	}
	if err := db.Create(row).Error; err != nil {
		t.Fatal(err)
	}
	n, err := ReclaimOrphanBusySessions(db)
	if err != nil || n != 1 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	var got models.Session
	_ = db.First(&got, row.ID).Error
	if got.Status != models.SessionStatusReady {
		t.Fatalf("status=%s", got.Status)
	}
}

func TestAcquireReadySession_failFastWhenOnlyNeedLogin(t *testing.T) {
	db := setupSessionDB(t)
	row := &models.Session{
		Name: "t", ProfileDir: "p2", Status: models.SessionStatusNeedLogin, Enabled: true, LoggedIn: false,
	}
	if err := db.Create(row).Error; err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 800*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := AcquireReadySession(ctx, db, nil)
	if err == nil {
		t.Fatal("expected error")
	}
	if time.Since(start) > 1500*time.Millisecond {
		t.Fatalf("should fail fast, took %s", time.Since(start))
	}
}
