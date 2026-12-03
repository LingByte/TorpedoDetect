// Copyright (c) 2026 lingbyte. All rights reserved.

package workpool

import (
	"testing"

	crawmodels "github.com/LingByte/TorpedoDetect/internal/service/crawler/models"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func testWorkDB(t *testing.T) *gorm.DB {
	t.Helper()
	// unique DSN per test to avoid shared-memory collisions across packages.
	dsn := "file:" + t.Name() + "?mode=memory&cache=shared"
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := crawmodels.AutoMigrate(db); err != nil {
		t.Fatal(err)
	}
	return db
}
