// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package models

import (
	"encoding/json"
	"time"

	"github.com/LingByte/TorpedoDetect/internal/constants"
	"github.com/LingByte/TorpedoDetect/pkg/common"
	"gorm.io/gorm"
)

// OpportunityBriefRow 商机简报落库行。
type OpportunityBriefRow struct {
	common.BaseModel
	Scope       string    `json:"scope" gorm:"size:64;index;comment:作用域global或词条"`
	Enabled     bool      `json:"enabled" gorm:"not null;default:true;comment:是否有效"`
	Summary     string    `json:"summary" gorm:"type:text;comment:摘要"`
	HotThemes   string    `json:"hotThemes" gorm:"type:text;comment:热主题JSON"`
	RecBands    string    `json:"recommendedBands" gorm:"type:text;comment:推荐价带JSON"`
	Risks       string    `json:"risks" gorm:"type:text;comment:风险JSON"`
	Actions     string    `json:"actions" gorm:"type:text;comment:动作建议JSON"`
	RiskTags    string    `json:"riskTags" gorm:"type:text;comment:风险标签JSON"`
	Model       string    `json:"model" gorm:"size:64;comment:模型名"`
	Note        string    `json:"note" gorm:"size:500;comment:备注"`
	GeneratedAt time.Time `json:"generatedAt" gorm:"comment:生成时间"`
	ReportJSON  string    `json:"reportJson" gorm:"type:text;comment:行情报告快照JSON"`
}

func (OpportunityBriefRow) TableName() string { return constants.TableOpportunityBrief }

// BriefPayload is the API-facing brief shape.
type BriefPayload struct {
	ID               uint      `json:"id,string,omitempty"`
	Scope            string    `json:"scope"`
	Enabled          bool      `json:"enabled"`
	Summary          string    `json:"summary"`
	HotThemes        []string  `json:"hotThemes"`
	RecommendedBands []string  `json:"recommendedBands"`
	Risks            []string  `json:"risks"`
	Actions          []string  `json:"actions"`
	RiskTags         []string  `json:"riskTags"`
	Model            string    `json:"model,omitempty"`
	Note             string    `json:"note,omitempty"`
	GeneratedAt      time.Time `json:"generatedAt,omitempty"`
}

// ToPayload converts stored row to API payload.
func (r OpportunityBriefRow) ToPayload() BriefPayload {
	return BriefPayload{
		ID:               r.ID,
		Scope:            r.Scope,
		Enabled:          r.Enabled,
		Summary:          r.Summary,
		HotThemes:        decodeStringSlice(r.HotThemes),
		RecommendedBands: decodeStringSlice(r.RecBands),
		Risks:            decodeStringSlice(r.Risks),
		Actions:          decodeStringSlice(r.Actions),
		RiskTags:         decodeStringSlice(r.RiskTags),
		Model:            r.Model,
		Note:             r.Note,
		GeneratedAt:      r.GeneratedAt,
	}
}

// SaveBrief upserts latest brief for scope (append-style: always create new row).
func SaveBrief(db *gorm.DB, p BriefPayload, reportJSON string) (*OpportunityBriefRow, error) {
	row := &OpportunityBriefRow{
		Scope:       p.Scope,
		Enabled:     p.Enabled,
		Summary:     p.Summary,
		HotThemes:   encodeStringSlice(p.HotThemes),
		RecBands:    encodeStringSlice(p.RecommendedBands),
		Risks:       encodeStringSlice(p.Risks),
		Actions:     encodeStringSlice(p.Actions),
		RiskTags:    encodeStringSlice(p.RiskTags),
		Model:       p.Model,
		Note:        p.Note,
		GeneratedAt: p.GeneratedAt,
		ReportJSON:  reportJSON,
	}
	if row.GeneratedAt.IsZero() {
		row.GeneratedAt = time.Now()
	}
	if err := db.Create(row).Error; err != nil {
		return nil, err
	}
	return row, nil
}

// LatestBrief returns most recent brief for scope (empty scope = any).
func LatestBrief(db *gorm.DB, scope string) (*OpportunityBriefRow, error) {
	q := db.Model(&OpportunityBriefRow{})
	if scope != "" {
		q = q.Where("scope = ?", scope)
	}
	var row OpportunityBriefRow
	if err := q.Order("id DESC").First(&row).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

// ListBriefs returns paginated briefs.
func ListBriefs(db *gorm.DB, page, size int, scope string) ([]OpportunityBriefRow, int64, error) {
	if page <= 0 {
		page = 1
	}
	if size <= 0 {
		size = 20
	}
	q := db.Model(&OpportunityBriefRow{})
	if scope != "" {
		q = q.Where("scope = ?", scope)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []OpportunityBriefRow
	err := q.Order("id DESC").Offset((page-1)*size).Limit(size).Find(&rows).Error
	return rows, total, err
}

// DeleteBrief soft-deletes a brief.
func DeleteBrief(db *gorm.DB, id uint) error {
	return db.Delete(&OpportunityBriefRow{}, id).Error
}

func encodeStringSlice(v []string) string {
	if v == nil {
		v = []string{}
	}
	b, _ := json.Marshal(v)
	return string(b)
}

func decodeStringSlice(s string) []string {
	if s == "" {
		return []string{}
	}
	var out []string
	if err := json.Unmarshal([]byte(s), &out); err != nil {
		return []string{}
	}
	return out
}
