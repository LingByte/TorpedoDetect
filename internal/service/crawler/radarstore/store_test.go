// Copyright (c) 2026 lingbyte. All rights reserved.

package radarstore

import (
	"context"
	"testing"
	"time"

	"github.com/LingByte/TorpedoDetect/internal/models"
	"github.com/LingByte/TorpedoDetect/internal/radar/collect"
	"github.com/LingByte/TorpedoDetect/internal/service/crawler/crawl"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func testDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:radarstore-"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(
		&models.Listing{}, &models.ListingSnapshot{},
		&models.Merchant{}, &models.MerchantEvent{},
		&models.Watch{}, &models.ScanRun{},
	); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestIsPriceDrop(t *testing.T) {
	if !IsPriceDrop(100, 90) {
		t.Fatal("want drop")
	}
	if IsPriceDrop(100, 100) || IsPriceDrop(0, 10) || IsPriceDrop(100, 99.5) {
		t.Fatal("unexpected drop")
	}
}

func TestPersistItemsAndDelist(t *testing.T) {
	db := testDB(t)
	st := New(Options{DB: db, DelistMisses: 1})
	ctx := context.Background()

	watch := &models.Watch{Keyword: "键盘", Pages: 1, IntervalSec: 300, Status: models.WatchStatusActive}
	if err := db.Create(watch).Error; err != nil {
		t.Fatal(err)
	}
	run1 := &models.ScanRun{WatchID: watch.ID, Keyword: "键盘", Status: models.ScanStatusSuccess}
	if err := db.Create(run1).Error; err != nil {
		t.Fatal(err)
	}

	items := []collect.Item{
		{ItemID: "a1", Title: "A", Price: 100, SellerNick: "s1", SellerID: "sid1"},
		{ItemID: "a2", Title: "B", Price: 200, SellerNick: "s2", SellerID: "sid2"},
	}
	c, u := st.PersistItems(ctx, "键盘", run1.ID, items, false)
	if c != 2 || u != 0 {
		t.Fatalf("created=%d updated=%d", c, u)
	}

	run2 := &models.ScanRun{WatchID: watch.ID, Keyword: "键盘", Status: models.ScanStatusRunning}
	if err := db.Create(run2).Error; err != nil {
		t.Fatal(err)
	}
	now := time.Now().Add(time.Second)
	st.ReconcileDelist(ctx, watch.ID, run2.ID, now, []collect.Item{{ItemID: "a1", Title: "A", Price: 100}})

	var a2 models.Listing
	if err := db.Where("item_id = ?", "a2").First(&a2).Error; err != nil {
		t.Fatal(err)
	}
	if a2.MissStreak < 1 && a2.Status != models.ListingStatusDelisted {
		t.Fatalf("expected miss or delisted, status=%s miss=%d", a2.Status, a2.MissStreak)
	}
}

func TestFromCrawlItem(t *testing.T) {
	it := FromCrawlItem(crawl.Item{
		ID:    "x",
		Title: "t",
		URL:   "u",
		Payload: map[string]any{
			"price": 12.0, "sellerNick": "n", "sellerId": "id",
		},
	})
	if it.ItemID != "x" || it.Price != 12 || it.SellerNick != "n" {
		t.Fatalf("%+v", it)
	}
}
