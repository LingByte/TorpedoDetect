// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package models

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/LingByte/TorpedoDetect/internal/constants"
	"github.com/LingByte/TorpedoDetect/pkg/common"
	"gorm.io/gorm"
)

// Track 供给赛道：采集与简报的主作用域。
type Track struct {
	common.BaseModel
	Name          string     `json:"name" gorm:"size:100;not null;comment:赛道显示名"`
	SeedKeywords  string     `json:"seedKeywords" gorm:"type:text;comment:种子词JSON数组"`
	Enabled       bool       `json:"enabled" gorm:"not null;default:true;index;comment:是否启用调度"`
	IntervalSec   int        `json:"intervalSec" gorm:"not null;default:1800;comment:种子词轮询间隔秒"`
	SeedIndex     int        `json:"seedIndex" gorm:"not null;default:0;comment:下一轮种子下标"`
	Note          string     `json:"note" gorm:"size:200;comment:备注"`
	LastProbeAt   *time.Time `json:"lastProbeAt,omitempty" gorm:"comment:最近种子/探针时间"`
	NextProbeAt   *time.Time `json:"nextProbeAt,omitempty;index;comment:下次调度时间"`
	LastBriefAt   *time.Time `json:"lastBriefAt,omitempty" gorm:"comment:最近简报时间"`
}

func (Track) TableName() string { return constants.TableTracks }

// ScopeKey returns OpportunityBrief scope string for this track.
func (t Track) ScopeKey() string {
	if t.ID == 0 {
		return "global"
	}
	return fmt.Sprintf("track:%d", t.ID)
}

// ParseSeedKeywords decodes SeedKeywords JSON into a clean string slice.
func (t Track) ParseSeedKeywords() []string {
	raw := strings.TrimSpace(t.SeedKeywords)
	if raw == "" {
		return nil
	}
	var arr []string
	if strings.HasPrefix(raw, "[") {
		_ = json.Unmarshal([]byte(raw), &arr)
	} else {
		for _, p := range strings.Split(raw, ",") {
			arr = append(arr, p)
		}
	}
	out := make([]string, 0, len(arr))
	seen := map[string]struct{}{}
	for _, s := range arr {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}

// SetSeedKeywords encodes keywords into SeedKeywords JSON.
func (t *Track) SetSeedKeywords(keywords []string) {
	if t == nil {
		return
	}
	clean := make([]string, 0, len(keywords))
	seen := map[string]struct{}{}
	for _, s := range keywords {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		clean = append(clean, s)
	}
	b, _ := json.Marshal(clean)
	t.SeedKeywords = string(b)
}

// NextSeed returns the next seed keyword and advances SeedIndex (in memory).
func (t *Track) NextSeed() string {
	seeds := t.ParseSeedKeywords()
	if len(seeds) == 0 {
		return ""
	}
	if t.SeedIndex < 0 || t.SeedIndex >= len(seeds) {
		t.SeedIndex = 0
	}
	kw := seeds[t.SeedIndex]
	t.SeedIndex = (t.SeedIndex + 1) % len(seeds)
	return kw
}

func (Track) FindByID(db *gorm.DB, id uint) (*Track, error) {
	var row Track
	if err := db.First(&row, id).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

func (Track) List(db *gorm.DB, page, size int, qstr string) ([]Track, int64, error) {
	if page < 1 {
		page = 1
	}
	if size <= 0 {
		size = 20
	}
	q := db.Model(&Track{})
	if qstr != "" {
		q = q.Where("name LIKE ?", "%"+qstr+"%")
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []Track
	err := q.Order("id DESC").Offset((page-1)*size).Limit(size).Find(&rows).Error
	return rows, total, err
}

// DueTracks returns enabled tracks whose next_probe_at is due.
func (Track) DueTracks(db *gorm.DB, now time.Time, limit int) ([]Track, error) {
	if limit <= 0 {
		limit = 3
	}
	var rows []Track
	err := db.Where("enabled = ? AND (next_probe_at IS NULL OR next_probe_at <= ?)", true, now).
		Order("next_probe_at ASC").Limit(limit).Find(&rows).Error
	return rows, err
}

func (Track) UpdateFields(db *gorm.DB, id uint, patch map[string]any) (*Track, error) {
	if _, err := (Track{}).FindByID(db, id); err != nil {
		return nil, err
	}
	if err := db.Model(&Track{}).Where("id = ?", id).Updates(patch).Error; err != nil {
		return nil, err
	}
	return (Track{}).FindByID(db, id)
}

func (Track) Delete(db *gorm.DB, id uint) error {
	return db.Delete(&Track{}, id).Error
}

// BriefScopeTrack builds scope string from track id.
func BriefScopeTrack(trackID uint) string {
	if trackID == 0 {
		return "global"
	}
	return fmt.Sprintf("track:%d", trackID)
}

// ParseTrackScope extracts track id from "track:123"; 0 if not a track scope.
func ParseTrackScope(scope string) uint {
	scope = strings.TrimSpace(scope)
	if !strings.HasPrefix(scope, "track:") {
		return 0
	}
	var id uint
	_, _ = fmt.Sscanf(scope, "track:%d", &id)
	return id
}
