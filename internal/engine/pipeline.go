// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package engine

import (
	"context"
	"encoding/json"

	"github.com/LingByte/TorpedoDetect/internal/configs"
	"github.com/LingByte/TorpedoDetect/internal/market"
	"github.com/LingByte/TorpedoDetect/internal/models"
	"gorm.io/gorm"
)

// AnalyzeResult is a rules-only market pass (no goofish crawl).
type AnalyzeResult struct {
	LexiconBumps int                 `json:"lexiconBumps"`
	Report       market.MarketReport `json:"report"`
	RiskTags     []string            `json:"riskTags"`
	Brief        models.BriefPayload `json:"brief"`
	Expand       []ExpandCandidate   `json:"expandCandidates"`
}

// AnalyzeMarketRound runs Lexicon → Market → Risk → Analyst → Expand on DB data only.
// Crawl work must already be in flight via the three workpools.
func AnalyzeMarketRound(ctx context.Context, db *gorm.DB, cfg *configs.Config) (*AnalyzeResult, error) {
	out := &AnalyzeResult{}

	var listings []models.Listing
	_ = db.Where("status = ?", models.ListingStatusActive).Order("heat DESC").Limit(800).Find(&listings).Error
	// LexiconTerm 由采集作业 AI 抽取；分析轮次只读词网，避免全量重打模型。

	rep := market.BuildMarketReport("global", listings, 100, 15)
	terms, _ := (models.LexiconTerm{}).TopTerms(db, 40)
	market.AttachClusters(&rep, listings, terms, 12)
	out.Report = rep
	out.RiskTags = market.AssessRisk(rep, listings)

	aiCfg := configs.AIConfig{}
	if cfg != nil {
		aiCfg = cfg.AI
	}
	brief, err := market.GenerateBrief(ctx, aiCfg, rep, out.RiskTags)
	if err != nil {
		brief = models.BriefPayload{
			Scope:    rep.Scope,
			Enabled:  false,
			Summary:  "简报生成失败：" + err.Error(),
			RiskTags: out.RiskTags,
			Note:     err.Error(),
		}
	}
	out.Brief = brief
	reportJSON, _ := json.Marshal(rep)
	_, _ = models.SaveBrief(db, brief, string(reportJSON))

	cands, _ := ProposeExpandMerchants(db, 15)
	out.Expand = cands
	return out, nil
}

// BuildReportOnly computes market report + clusters without crawling.
func BuildReportOnly(db *gorm.DB, scope string, limit int) (market.MarketReport, []string, error) {
	if limit <= 0 {
		limit = 500
	}
	if scope == "" {
		scope = "global"
	}
	var listings []models.Listing
	q := db.Where("status = ?", models.ListingStatusActive)
	var trackID *uint
	if tid := models.ParseTrackScope(scope); tid > 0 {
		trackID = &tid
		q = q.Where("track_id = ?", tid)
	} else if scope != "global" {
		like := "%" + scope + "%"
		q = q.Where("title LIKE ? OR keyword LIKE ?", like, like)
	}
	if err := q.Order("heat DESC").Limit(limit).Find(&listings).Error; err != nil {
		return market.MarketReport{}, nil, err
	}
	rep := market.BuildMarketReport(scope, listings, 100, 15)
	terms, _ := (models.LexiconTerm{}).TopTermsTrack(db, 40, trackID)
	market.AttachClusters(&rep, listings, terms, 12)
	return rep, market.AssessRisk(rep, listings), nil
}
