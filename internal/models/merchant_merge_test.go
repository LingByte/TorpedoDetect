// Copyright (c) 2026 lingbyte. All rights reserved.

package models

import (
	"testing"
	"time"

	"github.com/LingByte/TorpedoDetect/pkg/common"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func testDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file::memory:?cache=shared"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&Merchant{}, &MerchantEvent{}, &Listing{}); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestMergeNickAlias(t *testing.T) {
	db := testDB(t)
	now := time.Now()
	alias := Merchant{
		BaseModel:    common.BaseModel{},
		SellerID:     "nick:tbNick_a",
		Nick:         "tbNick_a",
		ListingCount: 2,
		FirstSeenAt:  now.Add(-time.Hour),
		LastSeenAt:   now.Add(-time.Minute),
	}
	if err := db.Create(&alias).Error; err != nil {
		t.Fatal(err)
	}
	ev := MerchantEvent{SellerID: "nick:tbNick_a", ItemID: "i1", Event: MerchantEventNewListing, OccurredAt: now}
	if err := db.Create(&ev).Error; err != nil {
		t.Fatal(err)
	}
	listing := Listing{
		ItemID: "i1", Title: "t", Price: 10, SellerNick: "tbNick_a", SellerID: "nick:tbNick_a",
		Status: ListingStatusActive, FirstSeenAt: now, LastSeenAt: now,
	}
	if err := db.Create(&listing).Error; err != nil {
		t.Fatal(err)
	}

	if err := MergeNickAlias(db, "999001", "tbNick_a"); err != nil {
		t.Fatal(err)
	}

	var nickLeft int64
	_ = db.Model(&Merchant{}).Where("seller_id = ?", "nick:tbNick_a").Count(&nickLeft).Error
	if nickLeft != 0 {
		t.Fatalf("alias row should be gone, left=%d", nickLeft)
	}
	var real Merchant
	if err := db.Where("seller_id = ?", "999001").First(&real).Error; err != nil {
		t.Fatal(err)
	}
	if real.ListingCount != 2 || real.Nick != "tbNick_a" {
		t.Fatalf("merged merchant: %+v", real)
	}
	var evCount int64
	_ = db.Model(&MerchantEvent{}).Where("seller_id = ?", "999001").Count(&evCount).Error
	if evCount != 1 {
		t.Fatalf("events reassigned, got %d", evCount)
	}
	var l Listing
	_ = db.Where("item_id = ?", "i1").First(&l)
	if l.SellerID != "999001" {
		t.Fatalf("listing seller_id=%q", l.SellerID)
	}
}

func TestPriceDropAndDelistHelpers(t *testing.T) {
	db := testDB(t)
	now := time.Now()
	row := Listing{
		ItemID: "x1", Title: "old", Price: 100, Keyword: "相机", Status: ListingStatusActive,
		SellerID: "s1", SellerNick: "n1", FirstSeenAt: now, LastSeenAt: now,
	}
	if err := db.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	// miss once — not yet delisted
	gone, err := (Listing{}).MarkMissingFromScan(db, "相机", nil, 2)
	if err != nil || len(gone) != 0 {
		t.Fatalf("first miss should not delist: gone=%v err=%v", gone, err)
	}
	gone, err = (Listing{}).MarkMissingFromScan(db, "相机", nil, 2)
	if err != nil || len(gone) != 1 {
		t.Fatalf("second miss should delist: gone=%d err=%v", len(gone), err)
	}
	if gone[0].Status != ListingStatusDelisted {
		t.Fatalf("status=%s", gone[0].Status)
	}
}
