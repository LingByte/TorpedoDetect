// Copyright (c) 2026 lingbyte. All rights reserved.

package radarstore

import (
	"context"
	"encoding/json"
	"time"

	"github.com/LingByte/TorpedoDetect/internal/constants"
	"github.com/LingByte/TorpedoDetect/internal/models"
	"github.com/LingByte/TorpedoDetect/internal/radar/collect"
	"github.com/LingByte/TorpedoDetect/internal/service/crawler/crawl"
	"github.com/LingByte/TorpedoDetect/internal/service/crawler/workpool"
	"github.com/LingByte/TorpedoDetect/pkg/common/eventbus"
	"github.com/LingByte/TorpedoDetect/pkg/common/logger"
	pkgstorage "github.com/LingByte/TorpedoDetect/pkg/storage"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// Options configures listing persistence + merchant events.
type Options struct {
	DB           *gorm.DB
	Events       eventbus.Bus
	MirrorImages bool
	DelistMisses int // consecutive keyword misses before delisted (default 2)
}

// Store persists collect/crawl items into listings, snapshots, and merchant events.
type Store struct {
	db           *gorm.DB
	events       eventbus.Bus
	mirrorImages bool
	delistMisses int
}

// New builds a Store. DelistMisses defaults to 2.
func New(opt Options) *Store {
	misses := opt.DelistMisses
	if misses < 1 {
		misses = 2
	}
	return &Store{
		db:           opt.DB,
		events:       opt.Events,
		mirrorImages: opt.MirrorImages,
		delistMisses: misses,
	}
}

// PersistItems upserts listings + snapshots (ported from radar.Service.persistItems).
func (s *Store) PersistItems(ctx context.Context, keyword string, runID uint, items []collect.Item, emitPriceDrop bool) (created, updated int) {
	if s == nil || s.db == nil {
		return 0, 0
	}
	db := s.db.WithContext(ctx)
	for _, it := range items {
		cover := it.ImageURL
		gallery := it.ImageURLs
		if s.mirrorImages {
			cover, gallery = pkgstorage.MirrorListingImages(ctx, it.ItemID, cover, gallery)
			it.ImageURL = cover
			it.ImageURLs = gallery
		}
		imageURLs := ""
		if len(gallery) > 0 {
			if b, err := json.Marshal(gallery); err == nil {
				imageURLs = string(b)
			}
		}
		listing := &models.Listing{
			ItemID:          it.ItemID,
			Title:           it.Title,
			Description:     it.Description,
			Price:           it.Price,
			OriginalPrice:   it.OriginalPrice,
			WantCount:       it.WantCount,
			BrowseCount:     it.BrowseCount,
			CollectCount:    it.CollectCount,
			Location:        it.Location,
			SellerNick:      it.SellerNick,
			SellerID:        it.SellerID,
			ImageURL:        cover,
			ImageURLs:       imageURLs,
			ItemURL:         it.ItemURL,
			Category:        it.Category,
			ConditionLabel:  it.Condition,
			Keyword:         keyword,
			Status:          models.ListingStatusActive,
			PublishedAt:     it.PublishedAt,
			DetailFetchedAt: it.DetailFetchedAt,
		}
		res, err := models.Listing{}.UpsertByItemID(db, listing)
		if err != nil {
			if logger.Lg != nil {
				logger.Lg.Warn("upsert listing failed", zap.String("itemId", it.ItemID), zap.Error(err))
			}
			continue
		}
		saved := res.Listing
		isNew := res.Created || res.Reactivated
		if res.Created {
			created++
		} else {
			updated++
		}
		mid := models.MerchantKey(it.SellerID, it.SellerNick)
		if mid != "" {
			ev, _ := models.Merchant{}.UpsertOnListingSight(
				db, it.SellerID, it.SellerNick, it.Location, it.ItemID, isNew,
			)
			if ev != nil {
				s.PublishMerchantActivity(ctx, ev, it.SellerNick, it.Title, saved.Price)
			}
			mid = models.MerchantKey(it.SellerID, it.SellerNick)
			if emitPriceDrop && !res.Created && res.HadPrev && IsPriceDrop(res.PrevPrice, saved.Price) {
				payload := map[string]any{
					"priceFrom": res.PrevPrice,
					"priceTo":   saved.Price,
					"title":     saved.Title,
				}
				if dropEv, err := models.RecordEvent(db, mid, saved.ItemID, models.MerchantEventPriceDrop, payload); err == nil && dropEv != nil {
					s.PublishMerchantActivity(ctx, dropEv, it.SellerNick, saved.Title, saved.Price)
				}
			}
		}
		_ = db.Create(&models.ListingSnapshot{
			ListingID: saved.ID,
			ItemID:    saved.ItemID,
			Price:     saved.Price,
			WantCount: saved.WantCount,
			Heat:      saved.Heat,
			ScanRunID: runID,
		}).Error
	}
	return created, updated
}

// ReconcileDelist marks missing previous-sight listings as delisted.
func (s *Store) ReconcileDelist(ctx context.Context, watchID, currentRunID uint, scanStarted time.Time, items []collect.Item) {
	if s == nil || s.db == nil || watchID == 0 {
		return
	}
	seen := make([]string, 0, len(items))
	for _, it := range items {
		if it.ItemID != "" {
			seen = append(seen, it.ItemID)
		}
	}
	prevIDs, err := models.PreviousWatchItemIDs(s.db.WithContext(ctx), watchID, currentRunID)
	if err != nil {
		if logger.Lg != nil {
			logger.Lg.Warn("delist previous sight failed", zap.Uint("watchId", watchID), zap.Error(err))
		}
		return
	}
	delisted, err := models.Listing{}.MarkMissingByPreviousSight(s.db.WithContext(ctx), prevIDs, seen, scanStarted, s.delistMisses)
	if err != nil {
		if logger.Lg != nil {
			logger.Lg.Warn("delist reconcile failed", zap.Uint("watchId", watchID), zap.Error(err))
		}
		return
	}
	for i := range delisted {
		row := delisted[i]
		mid := models.MerchantKey(row.SellerID, row.SellerNick)
		if mid == "" {
			continue
		}
		payload := map[string]any{
			"title":   row.Title,
			"price":   row.Price,
			"misses":  row.MissStreak,
			"keyword": row.Keyword,
			"watchId": watchID,
		}
		ev, err := models.RecordEvent(s.db.WithContext(ctx), mid, row.ItemID, models.MerchantEventDelisted, payload)
		if err != nil || ev == nil {
			continue
		}
		s.PublishMerchantActivity(ctx, ev, row.SellerNick, row.Title, row.Price)
	}
}

// PublishMerchantActivity emits EventRadarMerchantActivity.
func (s *Store) PublishMerchantActivity(ctx context.Context, ev *models.MerchantEvent, nick, title string, price float64) {
	if s == nil || ev == nil || s.events == nil {
		return
	}
	payload := map[string]any{
		"eventId":    ev.ID,
		"sellerId":   ev.SellerID,
		"nick":       nick,
		"itemId":     ev.ItemID,
		"event":      ev.Event,
		"title":      title,
		"price":      price,
		"payload":    ev.Payload,
		"occurredAt": ev.OccurredAt,
	}
	_ = s.events.Publish(ctx, eventbus.New(constants.EventRadarMerchantActivity, payload))
}

// IsPriceDrop reports whether next is a meaningful drop from prev.
func IsPriceDrop(prev, next float64) bool {
	if prev <= 0 || next <= 0 || next >= prev {
		return false
	}
	drop := prev - next
	if drop < 1 && drop/prev < 0.01 {
		return false
	}
	return true
}

// SaveItems implements crawl.Store using Meta watch/run + emit_price_drop.
func (s *Store) SaveItems(ctx context.Context, job *workpool.Job, items []crawl.Item) error {
	if s == nil || len(items) == 0 {
		return nil
	}
	keyword := crawl.Keyword(job)
	runID := MetaRunID(job)
	emit := MetaEmitPriceDrop(job)
	_, _ = s.PersistItems(ctx, keyword, runID, FromCrawlItems(items), emit)
	return nil
}

// SaveJob implements crawl.Store (no-op; ScanRun updates live in watch handler).
func (s *Store) SaveJob(context.Context, *workpool.Job) error { return nil }
