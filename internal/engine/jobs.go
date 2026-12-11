// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package engine

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/LingByte/TorpedoDetect/internal/configs"
	"github.com/LingByte/TorpedoDetect/internal/market"
	"github.com/LingByte/TorpedoDetect/internal/models"
	"github.com/LingByte/TorpedoDetect/pkg/goofish"
	"github.com/LingByte/TorpedoDetect/pkg/workpool"
)

// ListingSearchPayload is cold-start / rival / watch search input.
type ListingSearchPayload struct {
	Keyword   string   `json:"keyword"`
	Pages     int      `json:"pages"`
	WatchID   uint     `json:"watchId,omitempty"`
	TrackID   uint     `json:"trackId,omitempty"`
	KindHint  string   `json:"kindHint,omitempty"` // discovery|rival|watch|track
	MinPrice  *float64 `json:"minPrice,omitempty"`
	MaxPrice  *float64 `json:"maxPrice,omitempty"`
	AutoChain bool     `json:"autoChain"` // enqueue merchant.fetch + enrich
}

// ListingSellerPayload scouts a followed seller's on-sale list.
type ListingSellerPayload struct {
	FollowID  uint   `json:"followId,omitempty"`
	SellerID  string `json:"sellerId"`
	TrackID   uint   `json:"trackId,omitempty"`
	Pages     int    `json:"pages"`
	AutoChain bool   `json:"autoChain"`
}

// EnrichPayload asks detail pool to enrich item ids (empty → pick pending).
type EnrichPayload struct {
	ItemIDs []string `json:"itemIds,omitempty"`
	Limit   int      `json:"limit,omitempty"`
	TrackID uint     `json:"trackId,omitempty"`
}

// MerchantFetchPayload loads seller profile and maybe auto-follow.
type MerchantFetchPayload struct {
	SellerID   string `json:"sellerId"`
	Source     string `json:"source,omitempty"` // cold_start|expand|manual|track
	AutoFollow bool   `json:"autoFollow"`
	TrackID    uint   `json:"trackId,omitempty"`
}

func decodePayload[T any](job workpool.Job, dst *T) error {
	if len(job.Payload) == 0 {
		return fmt.Errorf("empty payload")
	}
	return json.Unmarshal(job.Payload, dst)
}

func (ap *AgentPools) handleListingSearch(ctx workpool.JobContext) error {
	var p ListingSearchPayload
	if err := decodePayload(ctx.Job(), &p); err != nil {
		return err
	}
	if p.Keyword == "" {
		return fmt.Errorf("keyword required")
	}
	if p.Pages <= 0 {
		p.Pages = 1
	}
	if p.Pages > 3 {
		p.Pages = 3 // 风控：冷启动别翻太多页
	}
	kind := p.KindHint
	if kind == "" {
		kind = models.ScanKindDiscovery
	}

	now := time.Now()
	run := &models.ScanRun{
		Kind:      kind,
		WatchID:   p.WatchID,
		Keyword:   p.Keyword,
		Status:    models.ScanStatusRunning,
		StartedAt: &now,
	}
	_ = ap.db.Create(run).Error

	lease, err := ap.lease(ctx)
	if err != nil {
		ctx.Errorf("lease session failed: %v", err)
		finishScan(ap.db, run, models.ScanStatusFailed, err.Error())
		return err
	}
	defer lease.Release(ap.db)

	ctx.Infof("search start keyword=%q pages=%d kind=%s watchId=%d autoChain=%v",
		p.Keyword, p.Pages, kind, p.WatchID, p.AutoChain)
	items, err := lease.Collector.Search(ctx, goofish.Query{
		Keyword:  p.Keyword,
		Pages:    p.Pages,
		MinPrice: p.MinPrice,
		MaxPrice: p.MaxPrice,
	})
	if err != nil {
		if errors.Is(err, goofish.ErrSessionExpired) {
			lease.MarkNeedLogin(ap.db)
		}
		ctx.Errorf("search failed keyword=%q: %v", p.Keyword, err)
		finishScan(ap.db, run, models.ScanStatusFailed, err.Error())
		return err
	}
	ctx.Infof("search returned %d items", len(items))

	created, updated := 0, 0
	mirrored := 0
	sellers := map[string]struct{}{}
	itemIDs := make([]string, 0, len(items))
	titles := make([]string, 0, len(items))
	for _, it := range items {
		if it.ItemID == "" {
			continue
		}
		in := itemToListingTrack(it, p.Keyword, p.TrackID)
		res, err := (models.Listing{}).UpsertByItemID(ap.db, in)
		if err != nil {
			ctx.Warnf("upsert item=%s: %v", it.ItemID, err)
			continue
		}
		if res.Created {
			created++
		} else {
			updated++
		}
		if res.Listing != nil {
			titles = append(titles, res.Listing.Title)
			itemIDs = append(itemIDs, res.Listing.ItemID)
			_ = ap.db.Create(&models.ListingSnapshot{
				ListingID: res.Listing.ID,
				ItemID:    res.Listing.ItemID,
				Price:     res.Listing.Price,
				WantCount: res.Listing.WantCount,
				Heat:      res.Listing.Heat,
				ScanRunID: run.ID,
			}).Error
			before := res.Listing.ImageURL
			ap.mirrorListingCover(ctx, ctx, res.Listing, it.ImageURL)
			ap.mirrorListingGallery(ctx, ctx, res.Listing)
			if res.Listing.ImageURL != before && res.Listing.ImageURL != "" {
				mirrored++
			}
		}
		if it.SellerID != "" {
			sellers[it.SellerID] = struct{}{}
		}
	}
	aiCfg := configs.AIConfig{}
	if ap.cfg != nil {
		aiCfg = ap.cfg.AI
	}
	lexN, err := market.IngestTitlesTrack(ctx, ap.db, aiCfg, titles, trackIDPtr(p.TrackID))
	if err != nil {
		ctx.Warnf("lexicon ingest: %v", err)
	}
	ctx.Infof("upsert done created=%d updated=%d mirrored=%d sellers=%d lexiconTitles=%d lexiconBumps=%d",
		created, updated, mirrored, len(sellers), len(titles), lexN)

	run.Fetched = len(items)
	run.CreatedCount = created
	run.UpdatedCount = updated
	finishScan(ap.db, run, models.ScanStatusSuccess, "")

	if p.WatchID > 0 {
		var w models.Watch
		if err := ap.db.First(&w, p.WatchID).Error; err == nil {
			interval := w.IntervalSec
			if interval <= 0 {
				interval = 1800
			}
			next := time.Now().Add(time.Duration(interval) * time.Second)
			_ = ap.db.Model(&models.Watch{}).Where("id = ?", p.WatchID).Updates(map[string]any{
				"next_scan_at": next,
			}).Error
		}
	}

	result := map[string]any{
		"scanRunId":    fmt.Sprintf("%d", run.ID),
		"fetched":      len(items),
		"created":      created,
		"updated":      updated,
		"mirrored":     mirrored,
		"sellerCount":  len(sellers),
		"lexiconBumps": lexN,
		"keyword":      p.Keyword,
	}

	// 先归还 Session，再投递 AutoChain，避免唯一 ready 会话被本作业占着导致 enrich/merchant 拿不到
	lease.Release(ap.db)

	if p.AutoChain {
		if len(itemIDs) > 0 {
			limit := len(itemIDs)
			if ap.cfg != nil && ap.cfg.Radar.MaxEnrich > 0 && limit > ap.cfg.Radar.MaxEnrich {
				limit = ap.cfg.Radar.MaxEnrich
			}
			eid, err := ap.SubmitEnrich(ctx, EnrichPayload{ItemIDs: itemIDs[:limit], TrackID: p.TrackID})
			if err != nil {
				ctx.Warnf("enqueue enrich: %v", err)
			} else {
				ctx.Infof("enqueued enrich job=%s items=%d", eid, limit)
				result["enrichJobId"] = eid
			}
		}
		n := 0
		for sid := range sellers {
			// 单会话串行；过多 fan-out 只会把队列打满。租约侧会排队等待。
			if n >= 12 {
				break
			}
			src := "cold_start"
			if p.TrackID > 0 {
				src = "track"
			}
			mid, err := ap.SubmitMerchantFetch(ctx, MerchantFetchPayload{
				SellerID:   sid,
				Source:     src,
				AutoFollow: true,
				TrackID:    p.TrackID,
			})
			if err != nil {
				ctx.Warnf("enqueue merchant %s: %v", sid, err)
				continue
			}
			ctx.Infof("enqueued merchant.fetch seller=%s job=%s", sid, mid)
			n++
		}
		result["merchantJobs"] = n
	}

	return ctx.SetResult(result)
}

func (ap *AgentPools) handleListingSeller(ctx workpool.JobContext) error {
	var p ListingSellerPayload
	if err := decodePayload(ctx.Job(), &p); err != nil {
		return err
	}
	if p.SellerID == "" {
		return fmt.Errorf("sellerId required")
	}
	if p.Pages <= 0 {
		p.Pages = 2
	}
	if p.Pages > 3 {
		p.Pages = 3
	}

	now := time.Now()
	run := &models.ScanRun{
		Kind:      models.ScanKindMerchant,
		FollowID:  p.FollowID,
		SellerID:  p.SellerID,
		Keyword:   p.SellerID,
		Status:    models.ScanStatusRunning,
		StartedAt: &now,
	}
	_ = ap.db.Create(run).Error

	lease, err := ap.lease(ctx)
	if err != nil {
		finishScan(ap.db, run, models.ScanStatusFailed, err.Error())
		return err
	}
	defer lease.Release(ap.db)

	ctx.Infof("list seller start seller=%s pages=%d followId=%d", p.SellerID, p.Pages, p.FollowID)
	items, err := lease.Collector.ListSellerItems(ctx, goofish.SellerItemsQuery{
		SellerID:   p.SellerID,
		Pages:      p.Pages,
		OnSaleOnly: true,
	})
	if err != nil {
		if errors.Is(err, goofish.ErrSessionExpired) {
			lease.MarkNeedLogin(ap.db)
		}
		ctx.Errorf("list seller failed seller=%s: %v", p.SellerID, err)
		finishScan(ap.db, run, models.ScanStatusFailed, err.Error())
		return err
	}
	ctx.Infof("list seller returned %d items seller=%s", len(items), p.SellerID)

	trackID := p.TrackID
	if trackID == 0 && p.FollowID > 0 {
		var f models.MerchantFollow
		if err := ap.db.First(&f, p.FollowID).Error; err == nil && f.TrackID != nil {
			trackID = *f.TrackID
		}
	}
	created, updated := 0, 0
	mirrored := 0
	itemIDs := make([]string, 0, len(items))
	titles := make([]string, 0, len(items))
	for _, it := range items {
		if it.ItemID == "" {
			continue
		}
		in := itemToListingTrack(it, "merchant:"+p.SellerID, trackID)
		res, err := (models.Listing{}).UpsertByItemID(ap.db, in)
		if err != nil {
			ctx.Warnf("upsert item=%s: %v", it.ItemID, err)
			continue
		}
		if res.Created {
			created++
		} else {
			updated++
		}
		if res.Listing != nil {
			titles = append(titles, res.Listing.Title)
			itemIDs = append(itemIDs, res.Listing.ItemID)
			_ = ap.db.Create(&models.ListingSnapshot{
				ListingID: res.Listing.ID,
				ItemID:    res.Listing.ItemID,
				Price:     res.Listing.Price,
				WantCount: res.Listing.WantCount,
				Heat:      res.Listing.Heat,
				ScanRunID: run.ID,
			}).Error
			before := res.Listing.ImageURL
			ap.mirrorListingCover(ctx, ctx, res.Listing, it.ImageURL)
			ap.mirrorListingGallery(ctx, ctx, res.Listing)
			if res.Listing.ImageURL != before && res.Listing.ImageURL != "" {
				mirrored++
			}
		}
	}
	aiCfg := configs.AIConfig{}
	if ap.cfg != nil {
		aiCfg = ap.cfg.AI
	}
	lexN, err := market.IngestTitlesTrack(ctx, ap.db, aiCfg, titles, trackIDPtr(trackID))
	if err != nil {
		ctx.Warnf("lexicon ingest: %v", err)
	}
	ctx.Infof("seller upsert created=%d updated=%d mirrored=%d lexiconBumps=%d", created, updated, mirrored, lexN)
	run.Fetched = len(items)
	run.CreatedCount = created
	run.UpdatedCount = updated
	finishScan(ap.db, run, models.ScanStatusSuccess, "")

	if p.FollowID > 0 {
		interval := 3600
		var f models.MerchantFollow
		if err := ap.db.First(&f, p.FollowID).Error; err == nil && f.IntervalSec > 0 {
			interval = f.IntervalSec
		}
		next := time.Now().Add(time.Duration(interval) * time.Second)
		_ = ap.db.Model(&models.MerchantFollow{}).Where("id = ?", p.FollowID).Updates(map[string]any{
			"last_scan_at": time.Now(),
			"next_scan_at": next,
		}).Error
	}

	lease.Release(ap.db)

	if p.AutoChain && len(itemIDs) > 0 {
		limit := len(itemIDs)
		if ap.cfg != nil && ap.cfg.Radar.MaxEnrich > 0 && limit > ap.cfg.Radar.MaxEnrich {
			limit = ap.cfg.Radar.MaxEnrich
		}
		_, _ = ap.SubmitEnrich(ctx, EnrichPayload{ItemIDs: itemIDs[:limit]})
		_, _ = ap.SubmitMerchantFetch(ctx, MerchantFetchPayload{
			SellerID:   p.SellerID,
			Source:     "scout",
			AutoFollow: false,
		})
	}

	return ctx.SetResult(map[string]any{
		"scanRunId":    fmt.Sprintf("%d", run.ID),
		"fetched":      len(items),
		"created":      created,
		"updated":      updated,
		"mirrored":     mirrored,
		"lexiconBumps": lexN,
	})
}

func (ap *AgentPools) handleListingEnrich(ctx workpool.JobContext) error {
	var p EnrichPayload
	_ = decodePayload(ctx.Job(), &p)
	limit := p.Limit
	if limit <= 0 {
		limit = 15
	}
	if ap.cfg != nil && ap.cfg.Radar.MaxEnrich > 0 && limit > ap.cfg.Radar.MaxEnrich {
		limit = ap.cfg.Radar.MaxEnrich
	}

	var rows []models.Listing
	if len(p.ItemIDs) > 0 {
		ids := p.ItemIDs
		if len(ids) > limit {
			ids = ids[:limit]
		}
		if err := ap.db.Where("item_id IN ?", ids).Find(&rows).Error; err != nil {
			return err
		}
	} else {
		if err := ap.db.Where("status = ? AND (detail_fetched_at IS NULL OR (want_count = 0 AND browse_count = 0))", models.ListingStatusActive).
			Order("heat DESC, id DESC").Limit(limit).Find(&rows).Error; err != nil {
			return err
		}
	}
	if len(rows) == 0 {
		return ctx.SetResult(map[string]any{"enriched": 0})
	}

	lease, err := ap.lease(ctx)
	if err != nil {
		return err
	}
	defer lease.Release(ap.db)

	items := make([]goofish.Item, 0, len(rows))
	for _, r := range rows {
		items = append(items, goofish.Item{ItemID: r.ItemID, Title: r.Title, Price: r.Price, SellerID: r.SellerID})
	}
	ctx.Infof("enrich start count=%d", len(items))
	if err := lease.Collector.EnrichDetails(ctx, items, func(item goofish.Item, index, total int, ok bool) {
		ctx.Infof("enrich progress %d/%d item=%s ok=%v want=%d browse=%d",
			index+1, total, item.ItemID, ok, item.WantCount, item.BrowseCount)
	}); err != nil {
		if errors.Is(err, goofish.ErrSessionExpired) {
			lease.MarkNeedLogin(ap.db)
		}
		ctx.Errorf("enrich failed: %v", err)
		return err
	}
	n := 0
	mirrored := 0
	for _, it := range items {
		in := itemToListing(it, "")
		res, err := (models.Listing{}).UpsertByItemID(ap.db, in)
		if err != nil {
			ctx.Warnf("enrich upsert item=%s: %v", it.ItemID, err)
			continue
		}
		n++
		if res.Listing != nil {
			before := res.Listing.ImageURL
			ap.mirrorListingCover(ctx, ctx, res.Listing, it.ImageURL)
			ap.mirrorListingGallery(ctx, ctx, res.Listing)
			if res.Listing.ImageURL != before && res.Listing.ImageURL != "" {
				mirrored++
			}
		}
	}
	ctx.Infof("enrich done upserted=%d mirrored=%d", n, mirrored)
	return ctx.SetResult(map[string]any{"enriched": n, "mirrored": mirrored})
}

func (ap *AgentPools) handleMerchantFetch(ctx workpool.JobContext) error {
	var p MerchantFetchPayload
	if err := decodePayload(ctx.Job(), &p); err != nil {
		return err
	}
	if p.SellerID == "" {
		return fmt.Errorf("sellerId required")
	}

	lease, err := ap.lease(ctx)
	if err != nil {
		return err
	}
	defer lease.Release(ap.db)

	ctx.Infof("fetch merchant start seller=%s source=%s autoFollow=%v", p.SellerID, p.Source, p.AutoFollow)
	seller, err := lease.Collector.FetchSeller(ctx, p.SellerID)
	if err != nil {
		if errors.Is(err, goofish.ErrSessionExpired) {
			lease.MarkNeedLogin(ap.db)
		}
		ctx.Errorf("fetch merchant failed seller=%s: %v", p.SellerID, err)
		return err
	}
	resolvedID := strings.TrimSpace(seller.SellerID)
	if resolvedID == "" {
		resolvedID = p.SellerID
	}
	ctx.Infof("fetch merchant ok seller=%s resolved=%s nick=%q items=%d sold=%d hasAvatar=%v",
		p.SellerID, resolvedID, seller.Nick, seller.ItemCount, seller.SoldCount, seller.Avatar != "")
	// 搜索带来的加密 seller_id 与 head 数字 ID 对齐，便于跟商列表与 recent 统计。
	if p.SellerID != "" && resolvedID != "" && p.SellerID != resolvedID {
		_ = ap.db.Model(&models.Listing{}).Where("seller_id = ?", p.SellerID).
			Update("seller_id", resolvedID).Error
	}
	seller.SellerID = resolvedID
	m, err := (models.Merchant{}).UpsertBySellerID(ap.db, sellerToMerchant(seller))
	if err != nil {
		return err
	}
	ap.mirrorMerchantAvatar(ctx, ctx, m, seller.Avatar)

	var recent int64
	since := time.Now().Add(-14 * 24 * time.Hour)
	_ = ap.db.Model(&models.Listing{}).
		Where("seller_id = ? AND last_seen_at >= ?", resolvedID, since).
		Count(&recent).Error
	decision := DecideAutoFollow(ap.cfg, m, recent > 0)
	ctx.Infof("auto-follow decision seller=%s follow=%v reason=%s recentListings=%d",
		resolvedID, decision.Follow, decision.Reason, recent)

	followed := false
	if p.AutoFollow && decision.Follow {
		f, err := EnsureFollowTrack(ap.db, resolvedID, "auto:"+decision.Reason, false, p.TrackID)
		if err != nil {
			ctx.Warnf("auto follow: %v", err)
		} else {
			followed = f != nil && f.Enabled && !f.Pending
			if followed {
				jid, err := ap.SubmitListingSeller(ctx, ListingSellerPayload{
					FollowID:  f.ID,
					SellerID:  resolvedID,
					Pages:     2,
					AutoChain: true,
				})
				if err != nil {
					ctx.Warnf("enqueue listing.seller after follow: %v", err)
				} else {
					ctx.Infof("followed seller=%s enqueue listing.seller job=%s", resolvedID, jid)
				}
			}
		}
	}

	return ctx.SetResult(map[string]any{
		"sellerId":   resolvedID,
		"requestId":  p.SellerID,
		"nick":       m.Nick,
		"itemCount":  m.ItemCount,
		"soldCount":  m.SoldCount,
		"avatar":     m.Avatar,
		"decision":   decision,
		"followed":   followed,
		"merchantId": fmt.Sprintf("%d", m.ID),
	})
}
