// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package engine

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/LingByte/TorpedoDetect/internal/configs"
	"github.com/LingByte/TorpedoDetect/internal/models"
	"github.com/LingByte/TorpedoDetect/pkg/goofish"
	"github.com/LingByte/TorpedoDetect/pkg/workpool"
	"go.uber.org/zap"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

func setupEngineTest(t *testing.T) (*gorm.DB, *AgentPools, *fakeCollector) {
	t.Helper()
	dsn := "file:engine_" + t.Name() + "?mode=memory&cache=shared"
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(models.All()...); err != nil {
		t.Fatal(err)
	}
	store, err := workpool.NewGormStore(db)
	if err != nil {
		t.Fatal(err)
	}
	cfg := &configs.Config{Radar: configs.RadarConfig{
		ListWorkers:        1,
		DetailWorkers:      1,
		MerchantWorkers:    1,
		ScanQueueSize:      64,
		MaxEnrich:          20,
		AutoFollowMinItems: 5,
		AutoFollowMinSold:  1,
	}}
	ap, err := NewAgentPools(cfg, db, store, zap.NewNop())
	if err != nil {
		t.Fatal(err)
	}
	fake := &fakeCollector{
		SearchItems: map[string][]goofish.Item{},
		SellerItems: map[string][]goofish.Item{},
		Sellers:     map[string]goofish.Seller{},
		Details:     map[string]goofish.Item{},
	}
	ap.SetAcquire(func(ctx context.Context, db *gorm.DB, cfg *configs.Config) (*Lease, error) {
		return &Lease{Collector: fake}, nil
	})
	ctx := context.Background()
	if err := ap.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = ap.Stop(context.Background())
	})
	return db, ap, fake
}

func waitJob(t *testing.T, pool *workpool.Pool, id string) *workpool.Job {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	job, err := pool.Wait(ctx, id)
	if err != nil {
		t.Fatalf("wait %s: %v", id, err)
	}
	if job.Status != workpool.StatusSucceeded {
		t.Fatalf("job %s status=%s err=%s result=%s", id, job.Status, job.LastError, string(job.Result))
	}
	return job
}

func waitPoolIdle(t *testing.T, pool *workpool.Pool, d time.Duration) {
	t.Helper()
	name := pool.Stats().Name
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		jobs, err := pool.ListJobs(context.Background(), workpool.ListQuery{Pool: name, Limit: 50})
		if err != nil {
			t.Fatal(err)
		}
		busy := 0
		for _, j := range jobs {
			switch j.Status {
			case workpool.StatusPending, workpool.StatusRunning:
				busy++
			}
		}
		if busy == 0 {
			return
		}
		time.Sleep(40 * time.Millisecond)
	}
	t.Fatalf("pool %s still busy after %s", name, d)
}

func TestColdStart_persistsListingsAndAutoFollowsMerchant(t *testing.T) {
	db, ap, fake := setupEngineTest(t)

	fake.SearchItems["机械键盘"] = []goofish.Item{
		{ItemID: "i1", Title: "HHKB 静电容", Price: 800, SellerID: "sellerA", SellerNick: "A店"},
		{ItemID: "i2", Title: "Keychron Q1", Price: 600, SellerID: "sellerA", SellerNick: "A店"},
		{ItemID: "i3", Title: "杂牌轴", Price: 50, SellerID: "sellerB", SellerNick: "B店"},
	}
	fake.Sellers["sellerA"] = goofish.Seller{
		SellerID: "sellerA", Nick: "A店", ItemCount: 12, SoldCount: 40,
	}
	fake.Sellers["sellerB"] = goofish.Seller{
		SellerID: "sellerB", Nick: "B店", ItemCount: 2, SoldCount: 0,
	}
	fake.SellerItems["sellerA"] = []goofish.Item{
		{ItemID: "i1", Title: "HHKB 静电容", Price: 800, SellerID: "sellerA"},
		{ItemID: "i4", Title: "新上架键帽", Price: 120, SellerID: "sellerA"},
	}
	fake.Details["i1"] = goofish.Item{WantCount: 9, BrowseCount: 40, Description: "成色新"}

	ctx := context.Background()
	searchID, err := ap.SubmitListingSearch(ctx, ListingSearchPayload{
		Keyword:   "机械键盘",
		Pages:     1,
		KindHint:  models.ScanKindDiscovery,
		AutoChain: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	searchJob := waitJob(t, ap.Listing, searchID)
	var searchResult map[string]any
	_ = json.Unmarshal(searchJob.Result, &searchResult)
	if n, _ := searchResult["merchantJobs"].(float64); n < 1 {
		t.Fatalf("expected chained merchant jobs, result=%s", string(searchJob.Result))
	}

	var listings []models.Listing
	if err := db.Find(&listings).Error; err != nil {
		t.Fatal(err)
	}
	if len(listings) < 3 {
		t.Fatalf("want >=3 listings, got %d", len(listings))
	}

	waitPoolIdle(t, ap.Merchant, 8*time.Second)

	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		var merchants, follows, enriched int64
		_ = db.Model(&models.Merchant{}).Where("seller_id = ?", "sellerA").Count(&merchants).Error
		_ = db.Model(&models.MerchantFollow{}).Where("seller_id = ? AND enabled = ? AND pending = ?", "sellerA", true, false).Count(&follows).Error
		_ = db.Model(&models.Listing{}).Where("item_id = ? AND want_count > 0", "i1").Count(&enriched).Error
		if merchants > 0 && follows > 0 && enriched > 0 {
			break
		}
		time.Sleep(40 * time.Millisecond)
	}

	var m models.Merchant
	if err := db.Where("seller_id = ?", "sellerA").First(&m).Error; err != nil {
		t.Fatalf("merchant A missing: %v (fetchCalls=%d)", err, fake.FetchCalls)
	}
	if m.ItemCount != 12 || m.SoldCount != 40 {
		t.Fatalf("merchant fields %+v", m)
	}

	var followA, followB int64
	_ = db.Model(&models.MerchantFollow{}).Where("seller_id = ? AND enabled = ? AND pending = ?", "sellerA", true, false).Count(&followA).Error
	_ = db.Model(&models.MerchantFollow{}).Where("seller_id = ?", "sellerB").Count(&followB).Error
	if followA != 1 {
		t.Fatalf("sellerA should be auto-followed, got %d", followA)
	}
	if followB != 0 {
		t.Fatalf("sellerB below threshold must not follow, got %d", followB)
	}

	var listing models.Listing
	if err := db.Where("item_id = ?", "i1").First(&listing).Error; err != nil {
		t.Fatal(err)
	}
	if listing.WantCount < 1 {
		t.Fatalf("enrich should write want_count, got %d", listing.WantCount)
	}

	var runs int64
	_ = db.Model(&models.ScanRun{}).Where("status = ?", models.ScanStatusSuccess).Count(&runs).Error
	if runs < 1 {
		t.Fatalf("expected successful scan_runs, got %d", runs)
	}

	if fake.SearchCalls < 1 || fake.FetchCalls < 1 || fake.EnrichCalls < 1 {
		t.Fatalf("collector calls search=%d fetch=%d enrich=%d", fake.SearchCalls, fake.FetchCalls, fake.EnrichCalls)
	}
}

func TestListingSeller_upsertsAndChainsEnrich(t *testing.T) {
	db, ap, fake := setupEngineTest(t)
	fake.SellerItems["s9"] = []goofish.Item{
		{ItemID: "x1", Title: "商品一", Price: 10, SellerID: "s9"},
	}
	fake.Sellers["s9"] = goofish.Seller{SellerID: "s9", Nick: "九", ItemCount: 3, SoldCount: 1}

	f, err := EnsureFollow(db, "s9", "manual", false)
	if err != nil {
		t.Fatal(err)
	}
	id, err := ap.SubmitListingSeller(context.Background(), ListingSellerPayload{
		FollowID: f.ID, SellerID: "s9", Pages: 1, AutoChain: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	waitJob(t, ap.Listing, id)

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		var n int64
		_ = db.Model(&models.Listing{}).Where("item_id = ?", "x1").Count(&n).Error
		if n == 1 {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	var n int64
	_ = db.Model(&models.Listing{}).Where("item_id = ?", "x1").Count(&n).Error
	if n != 1 {
		t.Fatalf("listing not upserted")
	}
}

func TestEnsureFollow_pendingThenConfirm(t *testing.T) {
	db, _, _ := setupEngineTest(t)
	f, err := EnsureFollow(db, "exp1", "expand", true)
	if err != nil || !f.Pending || f.Enabled {
		t.Fatalf("pending follow %+v err=%v", f, err)
	}
	got, err := ConfirmExpand(db, "exp1")
	if err != nil || got.Pending || !got.Enabled {
		t.Fatalf("confirm %+v err=%v", got, err)
	}
}

func TestAnalyzeMarketRound_noCrawl(t *testing.T) {
	db, ap, fake := setupEngineTest(t)
	now := time.Now()
	_ = db.Create(&models.Listing{
		ItemID: "a1", Title: "测试黑话词条键帽", Price: 99, WantCount: 5, BrowseCount: 20,
		Heat: 10, Status: models.ListingStatusActive, SellerID: "s", FirstSeenAt: now, LastSeenAt: now,
	}).Error

	out, err := AnalyzeMarketRound(context.Background(), db, ap.cfg)
	if err != nil {
		t.Fatal(err)
	}
	if out.Report.SampleSize < 1 {
		t.Fatalf("report empty %+v", out.Report)
	}
	if fake.SearchCalls+fake.FetchCalls+fake.EnrichCalls+fake.SellerCalls != 0 {
		t.Fatalf("analyze must not crawl, calls=%+v", fake)
	}
	if _, err := json.Marshal(out); err != nil {
		t.Fatal(err)
	}
}
