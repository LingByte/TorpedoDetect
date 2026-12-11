// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package models

import (
	"time"

	"github.com/LingByte/TorpedoDetect/internal/constants"
	"github.com/LingByte/TorpedoDetect/pkg/common"
	"gorm.io/gorm"
)

// LexiconTerm 从标题观察得到的黑话/品类词条。
type LexiconTerm struct {
	common.BaseModel
	Term       string    `json:"term" gorm:"size:64;uniqueIndex;not null;comment:词条"`
	Count      int       `json:"count" gorm:"not null;default:1;index;comment:出现次数"`
	Source     string    `json:"source" gorm:"size:32;default:title_ai;comment:来源(title_ai|title_term|manual)"`
	LastSeenAt time.Time `json:"lastSeenAt" gorm:"comment:最近见到时间"`
	ProbeOK    bool      `json:"probeOk" gorm:"not null;default:true;comment:横向探针是否可用"`
	TrackID    *uint     `json:"trackId,omitempty" gorm:"index;comment:所属赛道"`
}

func (LexiconTerm) TableName() string { return constants.TableLexiconTerms }

// BumpTerm increments or creates a lexicon term.
func (LexiconTerm) BumpTerm(db *gorm.DB, term, source string) error {
	return (LexiconTerm{}).BumpTermTrack(db, term, source, nil)
}

// BumpTermTrack bumps a term; term stays globally unique, track_id is sticky once set.
func (LexiconTerm) BumpTermTrack(db *gorm.DB, term, source string, trackID *uint) error {
	if term == "" {
		return nil
	}
	now := time.Now()
	var row LexiconTerm
	tx := db.Where("term = ?", term).Limit(1).Find(&row)
	if tx.Error != nil {
		return tx.Error
	}
	if tx.RowsAffected == 0 {
		row = LexiconTerm{Term: term, Count: 1, Source: source, LastSeenAt: now, ProbeOK: true, TrackID: trackID}
		return db.Select("Term", "Count", "Source", "LastSeenAt", "ProbeOK", "TrackID").Create(&row).Error
	}
	row.Count++
	row.LastSeenAt = now
	if source != "" {
		row.Source = source
	}
	if trackID != nil && *trackID > 0 && (row.TrackID == nil || *row.TrackID == 0) {
		row.TrackID = trackID
	}
	return db.Save(&row).Error
}

// TopTerms returns highest-count terms.
func (LexiconTerm) TopTerms(db *gorm.DB, limit int) ([]LexiconTerm, error) {
	return (LexiconTerm{}).TopTermsTrack(db, limit, nil)
}

// TopTermsTrack returns top probe-ok terms, optionally for one track.
func (LexiconTerm) TopTermsTrack(db *gorm.DB, limit int, trackID *uint) ([]LexiconTerm, error) {
	if limit <= 0 {
		limit = 30
	}
	q := db.Where("probe_ok = ?", true)
	if trackID != nil && *trackID > 0 {
		q = q.Where("track_id = ?", *trackID)
	}
	var rows []LexiconTerm
	err := q.Order("count DESC").Limit(limit).Find(&rows).Error
	return rows, err
}

// FindByID loads a term.
func (LexiconTerm) FindByID(db *gorm.DB, id uint) (*LexiconTerm, error) {
	var row LexiconTerm
	if err := db.First(&row, id).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

// List returns paginated lexicon terms.
func (LexiconTerm) List(db *gorm.DB, page, size int, qstr string) ([]LexiconTerm, int64, error) {
	return (LexiconTerm{}).ListTrack(db, page, size, qstr, nil)
}

// ListTrack filters by optional track.
func (LexiconTerm) ListTrack(db *gorm.DB, page, size int, qstr string, trackID *uint) ([]LexiconTerm, int64, error) {
	if page <= 0 {
		page = 1
	}
	if size <= 0 {
		size = 20
	}
	q := db.Model(&LexiconTerm{})
	if qstr != "" {
		q = q.Where("term LIKE ?", "%"+qstr+"%")
	}
	if trackID != nil && *trackID > 0 {
		q = q.Where("track_id = ?", *trackID)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []LexiconTerm
	err := q.Order("count DESC").Offset((page-1)*size).Limit(size).Find(&rows).Error
	return rows, total, err
}

// UpdateFields patches a term.
func (LexiconTerm) UpdateFields(db *gorm.DB, id uint, patch map[string]any) (*LexiconTerm, error) {
	if _, err := (LexiconTerm{}).FindByID(db, id); err != nil {
		return nil, err
	}
	if err := db.Model(&LexiconTerm{}).Where("id = ?", id).Updates(patch).Error; err != nil {
		return nil, err
	}
	return (LexiconTerm{}).FindByID(db, id)
}

// Delete soft-deletes a term.
func (LexiconTerm) Delete(db *gorm.DB, id uint) error {
	return db.Delete(&LexiconTerm{}, id).Error
}

// DeleteByIDs soft-deletes many terms.
func (LexiconTerm) DeleteByIDs(db *gorm.DB, ids []uint) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	res := db.Delete(&LexiconTerm{}, ids)
	return res.RowsAffected, res.Error
}
