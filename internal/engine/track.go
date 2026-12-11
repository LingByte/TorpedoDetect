// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package engine

import (
	"context"
	"fmt"
	"time"

	"github.com/LingByte/TorpedoDetect/internal/models"
)

// StartTrackColdStart enqueues first-wave searches for all seed keywords of a track.
func (ap *AgentPools) StartTrackColdStart(ctx context.Context, track models.Track) ([]string, error) {
	seeds := track.ParseSeedKeywords()
	if len(seeds) == 0 {
		return nil, fmt.Errorf("track has no seed keywords")
	}
	ids := make([]string, 0, len(seeds))
	for i, kw := range seeds {
		// 首波限流：最多 5 个种子，避免一次扇出过大
		if i >= 5 {
			break
		}
		jid, err := ap.SubmitListingSearch(ctx, ListingSearchPayload{
			Keyword:   kw,
			Pages:     1,
			TrackID:   track.ID,
			KindHint:  models.ScanKindDiscovery,
			AutoChain: true,
		})
		if err != nil {
			continue
		}
		ids = append(ids, jid)
	}
	if len(ids) == 0 {
		return nil, fmt.Errorf("failed to enqueue any seed search")
	}
	interval := track.IntervalSec
	if interval < 1800 {
		interval = 1800
	}
	next := time.Now().Add(time.Duration(interval) * time.Second)
	now := time.Now()
	_ = ap.db.Model(&models.Track{}).Where("id = ?", track.ID).Updates(map[string]any{
		"enabled":       true,
		"last_probe_at": now,
		"next_probe_at": next,
		"seed_index":    0,
	}).Error
	return ids, nil
}

// EnqueueDueTracks rotates one seed search + optional lexicon probe per due track.
func (ap *AgentPools) EnqueueDueTracks(ctx context.Context, limit int) (int, error) {
	if limit <= 0 {
		limit = 2
	}
	rows, err := (models.Track{}).DueTracks(ap.db, time.Now(), limit)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, t := range rows {
		interval := t.IntervalSec
		if interval < 1800 {
			interval = 1800
		}
		next := time.Now().Add(time.Duration(interval) * time.Second)
		kw := t.NextSeed()
		_ = ap.db.Model(&models.Track{}).Where("id = ?", t.ID).Updates(map[string]any{
			"last_probe_at": time.Now(),
			"next_probe_at": next,
			"seed_index":    t.SeedIndex,
		}).Error
		if kw != "" {
			if _, err := ap.SubmitListingSearch(ctx, ListingSearchPayload{
				Keyword:   kw,
				Pages:     1,
				TrackID:   t.ID,
				KindHint:  models.ScanKindDiscovery,
				AutoChain: true,
			}); err == nil {
				n++
			}
		}
		// 有界词网探针：每赛道每轮最多 1 个强词
		tid := t.ID
		terms, err := (models.LexiconTerm{}).TopTermsTrack(ap.db, 1, &tid)
		if err == nil {
			for _, term := range terms {
				if term.Term == "" || !term.ProbeOK || term.Term == kw {
					continue
				}
				_, _ = ap.EnqueueRivalProbeTrack(ctx, term.Term, 1, t.ID)
				n++
				break
			}
		}
	}
	return n, nil
}

// EnqueueRivalProbeTrack probes a lexicon term within a track scope.
func (ap *AgentPools) EnqueueRivalProbeTrack(ctx context.Context, term string, pages int, trackID uint) (string, error) {
	if term == "" {
		return "", nil
	}
	if pages <= 0 {
		pages = 1
	}
	return ap.SubmitListingSearch(ctx, ListingSearchPayload{
		Keyword:   term,
		Pages:     pages,
		TrackID:   trackID,
		KindHint:  models.ScanKindRival,
		AutoChain: true,
	})
}
