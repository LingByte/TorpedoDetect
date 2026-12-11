// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/LingByte/TorpedoDetect/internal/media"
	"github.com/LingByte/TorpedoDetect/internal/models"
	"github.com/LingByte/TorpedoDetect/pkg/workpool"
)

func (ap *AgentPools) mirrorListingCover(ctx context.Context, log workpool.JobContext, listing *models.Listing, srcImageURL string) {
	if ap == nil || ap.mirror == nil || !ap.mirror.Enabled || listing == nil {
		return
	}
	if media.IsMirroredKey(listing.ImageURL) {
		return
	}
	src := strings.TrimSpace(srcImageURL)
	if src == "" {
		src = listing.ImageURL
	}
	if src == "" || !strings.HasPrefix(src, "http") {
		return
	}
	key := media.ListingCoverKey(listing.ItemID, src)
	got, err := ap.mirror.PutRemote(ctx, src, key)
	if err != nil {
		if log != nil {
			log.Warnf("mirror listing %s cover: %v", listing.ItemID, err)
		}
		return
	}
	listing.ImageURL = got
	_ = ap.db.Model(listing).Update("image_url", got).Error
	if log != nil {
		log.Infof("mirrored cover item=%s → %s", listing.ItemID, got)
	}
}

// mirrorListingGallery re-hosts ImageURLs JSON (alicdn…) into object storage keys.
func (ap *AgentPools) mirrorListingGallery(ctx context.Context, log workpool.JobContext, listing *models.Listing) {
	if ap == nil || ap.mirror == nil || !ap.mirror.Enabled || listing == nil {
		return
	}
	raw := strings.TrimSpace(listing.ImageURLs)
	if raw == "" {
		return
	}
	urls := parseImageURLList(raw)
	if len(urls) == 0 {
		return
	}
	changed := false
	out := make([]string, 0, len(urls))
	for i, src := range urls {
		src = strings.TrimSpace(src)
		if src == "" {
			continue
		}
		if media.IsMirroredKey(src) {
			out = append(out, src)
			continue
		}
		if !strings.HasPrefix(src, "http") {
			out = append(out, src)
			continue
		}
		key := media.ListingGalleryKey(listing.ItemID, i, src)
		got, err := ap.mirror.PutRemote(ctx, src, key)
		if err != nil {
			if log != nil {
				log.Warnf("mirror listing %s gallery[%d]: %v", listing.ItemID, i, err)
			}
			out = append(out, src)
			continue
		}
		out = append(out, got)
		changed = true
	}
	if !changed {
		return
	}
	b, err := json.Marshal(out)
	if err != nil {
		return
	}
	listing.ImageURLs = string(b)
	_ = ap.db.Model(listing).Update("image_urls", listing.ImageURLs).Error
	if log != nil {
		log.Infof("mirrored gallery item=%s count=%d", listing.ItemID, len(out))
	}
}

func parseImageURLList(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	if strings.HasPrefix(raw, "[") {
		var arr []string
		if err := json.Unmarshal([]byte(raw), &arr); err == nil {
			return arr
		}
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// MirrorBackfillResult summarizes a one-shot re-host of already-ingested media.
type MirrorBackfillResult struct {
	ListingCovers   int `json:"listingCovers"`
	ListingGalleries int `json:"listingGalleries"`
	MerchantAvatars int `json:"merchantAvatars"`
	Errors          int `json:"errors"`
	Scanned         int `json:"scanned"`
}

// BackfillMirrorImages re-hosts listing covers/galleries and merchant avatars that still point at remote HTTP URLs.
func (ap *AgentPools) BackfillMirrorImages(ctx context.Context, limit int) (*MirrorBackfillResult, error) {
	out := &MirrorBackfillResult{}
	if ap == nil || ap.db == nil {
		return out, nil
	}
	if ap.mirror == nil || !ap.mirror.Enabled {
		return out, fmt.Errorf("image mirror disabled (check storage.driver + storage.mirrorImages)")
	}
	if limit <= 0 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}

	var listings []models.Listing
	q := ap.db.WithContext(ctx).Where(
		"(image_url LIKE 'http%' OR image_urls LIKE '%http%')",
	).Order("updated_at ASC").Limit(limit)
	if err := q.Find(&listings).Error; err != nil {
		return out, err
	}
	out.Scanned = len(listings)
	for i := range listings {
		l := &listings[i]
		beforeCover := l.ImageURL
		beforeGal := l.ImageURLs
		ap.mirrorListingCover(ctx, nil, l, l.ImageURL)
		ap.mirrorListingGallery(ctx, nil, l)
		if l.ImageURL != beforeCover && media.IsMirroredKey(l.ImageURL) {
			out.ListingCovers++
		} else if strings.HasPrefix(strings.TrimSpace(beforeCover), "http") && !media.IsMirroredKey(l.ImageURL) {
			out.Errors++
		}
		if l.ImageURLs != beforeGal && strings.Contains(l.ImageURLs, media.KeyPrefix) {
			out.ListingGalleries++
		}
	}

	var merchants []models.Merchant
	if err := ap.db.WithContext(ctx).Where("avatar LIKE 'http%'").Order("updated_at ASC").Limit(limit).Find(&merchants).Error; err != nil {
		return out, err
	}
	out.Scanned += len(merchants)
	for i := range merchants {
		m := &merchants[i]
		before := m.Avatar
		ap.mirrorMerchantAvatar(ctx, nil, m, m.Avatar)
		if m.Avatar != before && media.IsMirroredKey(m.Avatar) {
			out.MerchantAvatars++
		} else if strings.HasPrefix(strings.TrimSpace(before), "http") && !media.IsMirroredKey(m.Avatar) {
			out.Errors++
		}
	}
	return out, nil
}

func (ap *AgentPools) mirrorMerchantAvatar(ctx context.Context, log workpool.JobContext, m *models.Merchant, srcAvatar string) {
	if ap == nil || ap.mirror == nil || !ap.mirror.Enabled || m == nil {
		return
	}
	if media.IsMirroredKey(m.Avatar) {
		return
	}
	src := strings.TrimSpace(srcAvatar)
	if src == "" {
		src = m.Avatar
	}
	if src == "" || !strings.HasPrefix(src, "http") {
		return
	}
	key := media.MerchantAvatarKey(m.SellerID, src)
	got, err := ap.mirror.PutRemote(ctx, src, key)
	if err != nil {
		if log != nil {
			log.Warnf("mirror merchant %s avatar: %v", m.SellerID, err)
		}
		return
	}
	m.Avatar = got
	_ = ap.db.Model(m).Update("avatar", got).Error
	if log != nil {
		log.Infof("mirrored avatar seller=%s → %s", m.SellerID, got)
	}
}
