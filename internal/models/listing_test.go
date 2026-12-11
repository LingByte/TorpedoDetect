// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package models

import (
	"testing"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

func setupModelsDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:models_"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(All()...); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestListing_UpsertByItemID_persistsDetail(t *testing.T) {
	db := setupModelsDB(t)
	now := time.Now()
	res, err := (Listing{}).UpsertByItemID(db, &Listing{
		ItemID: "L1", Title: "标题", Price: 12, WantCount: 4, BrowseCount: 20,
		SellerID: "s", Status: ListingStatusActive, DetailFetchedAt: &now,
	})
	if err != nil || !res.Created {
		t.Fatalf("create %+v err=%v", res, err)
	}
	res2, err := (Listing{}).UpsertByItemID(db, &Listing{
		ItemID: "L1", Title: "标题改", Price: 11, WantCount: 7, BrowseCount: 30,
		SellerID: "s", Status: ListingStatusActive, DetailFetchedAt: &now,
	})
	if err != nil || res2.Created {
		t.Fatalf("update %+v err=%v", res2, err)
	}
	var got Listing
	if err := db.Where("item_id = ?", "L1").First(&got).Error; err != nil {
		t.Fatal(err)
	}
	if got.WantCount != 7 || got.Title != "标题改" {
		t.Fatalf("got %+v", got)
	}
}

func TestListing_UpsertByItemID_restoresSoftDeleted(t *testing.T) {
	db := setupModelsDB(t)
	res, err := (Listing{}).UpsertByItemID(db, &Listing{
		ItemID: "Lsoft", Title: "旧", Price: 9, SellerID: "s", Status: ListingStatusActive,
	})
	if err != nil || !res.Created {
		t.Fatalf("create %+v err=%v", res, err)
	}
	if err := db.Delete(&Listing{}, res.Listing.ID).Error; err != nil {
		t.Fatal(err)
	}
	res2, err := (Listing{}).UpsertByItemID(db, &Listing{
		ItemID: "Lsoft", Title: "新标题", Price: 10, WantCount: 2, SellerID: "s", Status: ListingStatusActive,
	})
	if err != nil {
		t.Fatalf("upsert soft-deleted: %v", err)
	}
	if res2.Created {
		t.Fatalf("expected restore/update, got create %+v", res2)
	}
	if !res2.Reactivated {
		t.Fatalf("expected Reactivated %+v", res2)
	}
	var got Listing
	if err := db.Where("item_id = ?", "Lsoft").First(&got).Error; err != nil {
		t.Fatal(err)
	}
	if got.Title != "新标题" || got.DeletedAt.Valid {
		t.Fatalf("got %+v", got)
	}
}

func TestMerchant_UpsertBySellerID(t *testing.T) {
	db := setupModelsDB(t)
	m, err := (Merchant{}).UpsertBySellerID(db, &Merchant{SellerID: "m1", Nick: "N", ItemCount: 9, SoldCount: 2})
	if err != nil || m.ID == 0 {
		t.Fatalf("%+v %v", m, err)
	}
	m2, err := (Merchant{}).UpsertBySellerID(db, &Merchant{SellerID: "m1", Nick: "N2", ItemCount: 11, SoldCount: 3})
	if err != nil || m2.ItemCount != 11 || m2.Nick != "N2" {
		t.Fatalf("%+v %v", m2, err)
	}
}
