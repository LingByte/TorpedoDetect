// Copyright (c) 2026 lingbyte. All rights reserved.

package risk

import (
	"context"
	"testing"
	"time"

	crawmodels "github.com/LingByte/TorpedoDetect/internal/service/crawler/models"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestDBStoreAppend(t *testing.T) {
	if NewDBStore(nil) != nil {
		t.Fatal("nil db")
	}
	db, err := gorm.Open(sqlite.Open("file:risk_db_store?mode=memory&cache=shared"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := crawmodels.AutoMigrate(db); err != nil {
		t.Fatal(err)
	}
	store := NewDBStore(db)
	now := time.Now().UTC().Truncate(time.Millisecond)
	if err := store.Append(context.Background(), Event{
		SessionID: "s1", JobID: "j1", Hint: HintRate, ErrType: ErrTypeRateLimited, Error: "429",
		CoolUntil: now.Add(10 * time.Minute), CoolFor: 10 * time.Minute,
		Platform: "goofish", TriggeredAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	rows, err := (crawmodels.RiskEvent{}).ListBySessionID(db, "s1", 5)
	if err != nil || len(rows) != 1 || rows[0].Hint != HintRate || rows[0].ErrType != ErrTypeRateLimited || rows[0].JobID != "j1" {
		t.Fatalf("%+v %v", rows, err)
	}
}
