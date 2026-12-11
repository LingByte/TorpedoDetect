// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package handlers

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/LingByte/TorpedoDetect/internal/engine"
	"github.com/LingByte/TorpedoDetect/internal/market"
	"github.com/LingByte/TorpedoDetect/internal/models"
	"github.com/LingByte/TorpedoDetect/pkg/common/response"
	ginresp "github.com/LingByte/TorpedoDetect/pkg/common/response/gin"
	"github.com/gin-gonic/gin"
)

type trackReq struct {
	Name         string   `json:"name"`
	SeedKeywords []string `json:"seedKeywords"`
	IntervalSec  *int     `json:"intervalSec"`
	Enabled      *bool    `json:"enabled"`
	Note         string   `json:"note"`
}

func (h *Handlers) ListTracks(c *gin.Context) {
	if !h.requireDB(c) {
		return
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("size", "20"))
	rows, total, err := (models.Track{}).List(h.db, page, size, c.Query("q"))
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	ginresp.Success(c, gin.H{"list": rows, "total": total, "page": page, "size": size})
}

func (h *Handlers) GetTrack(c *gin.Context) {
	if !h.requireDB(c) {
		return
	}
	id, ok := parseIDParam(c)
	if !ok {
		return
	}
	row, err := (models.Track{}).FindByID(h.db, id)
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	ginresp.Success(c, row)
}

func (h *Handlers) CreateTrack(c *gin.Context) {
	if !h.requireDB(c) {
		return
	}
	var req trackReq
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Name) == "" {
		ginresp.WriteError(c, response.New(response.CodeValidation, "name required"))
		return
	}
	if len(req.SeedKeywords) == 0 {
		ginresp.WriteError(c, response.New(response.CodeValidation, "seedKeywords required"))
		return
	}
	t := &models.Track{
		Name:        strings.TrimSpace(req.Name),
		Enabled:     true,
		IntervalSec: 1800,
		Note:        req.Note,
	}
	t.SetSeedKeywords(req.SeedKeywords)
	if req.IntervalSec != nil && *req.IntervalSec >= 1800 {
		t.IntervalSec = *req.IntervalSec
	}
	if req.Enabled != nil {
		t.Enabled = *req.Enabled
	}
	if err := h.db.Create(t).Error; err != nil {
		ginresp.WriteError(c, err)
		return
	}
	ginresp.Success(c, t)
}

func (h *Handlers) UpdateTrack(c *gin.Context) {
	if !h.requireDB(c) {
		return
	}
	id, ok := parseIDParam(c)
	if !ok {
		return
	}
	var req trackReq
	if err := c.ShouldBindJSON(&req); err != nil {
		ginresp.WriteError(c, response.New(response.CodeValidation, "invalid body"))
		return
	}
	patch := map[string]any{}
	if strings.TrimSpace(req.Name) != "" {
		patch["name"] = strings.TrimSpace(req.Name)
	}
	if req.Note != "" {
		patch["note"] = req.Note
	}
	if req.Enabled != nil {
		patch["enabled"] = *req.Enabled
	}
	if req.IntervalSec != nil && *req.IntervalSec >= 1800 {
		patch["interval_sec"] = *req.IntervalSec
	}
	if len(req.SeedKeywords) > 0 {
		tmp := models.Track{}
		tmp.SetSeedKeywords(req.SeedKeywords)
		patch["seed_keywords"] = tmp.SeedKeywords
	}
	row, err := (models.Track{}).UpdateFields(h.db, id, patch)
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	ginresp.Success(c, row)
}

func (h *Handlers) DeleteTrack(c *gin.Context) {
	if !h.requireDB(c) {
		return
	}
	id, ok := parseIDParam(c)
	if !ok {
		return
	}
	if err := (models.Track{}).Delete(h.db, id); err != nil {
		ginresp.WriteError(c, err)
		return
	}
	ginresp.Success(c, gin.H{"ok": true})
}

// StartTrack 启用赛道并投递首波种子搜索（AutoChain）。
func (h *Handlers) StartTrack(c *gin.Context) {
	if !h.requirePools(c) {
		return
	}
	id, ok := parseIDParam(c)
	if !ok {
		return
	}
	row, err := (models.Track{}).FindByID(h.db, id)
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	jobIDs, err := h.pools.StartTrackColdStart(c.Request.Context(), *row)
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	ginresp.Success(c, gin.H{
		"trackId": row.ID,
		"jobIds":  jobIDs,
		"scope":   row.ScopeKey(),
		"message": "已入队赛道种子搜索；达标商家会自动订阅，调度器按间隔续转",
	})
}

// GenerateTrackBrief builds OpportunityBrief scoped to track:{id}.
func (h *Handlers) GenerateTrackBrief(c *gin.Context) {
	if !h.requireDB(c) {
		return
	}
	id, ok := parseIDParam(c)
	if !ok {
		return
	}
	row, err := (models.Track{}).FindByID(h.db, id)
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	scope := row.ScopeKey()
	rep, risks, err := engine.BuildReportOnly(h.db, scope, 500)
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Minute)
	defer cancel()
	aiCfg := h.cfg.AI
	brief, err := market.GenerateBrief(ctx, aiCfg, rep, risks)
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	reportJSON, _ := jsonMarshal(rep)
	saved, err := models.SaveBrief(h.db, brief, reportJSON)
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	_ = h.db.Model(row).Update("last_brief_at", time.Now()).Error
	ginresp.Success(c, gin.H{"brief": saved.ToPayload(), "report": rep, "riskTags": risks})
}

func parseTrackIDQuery(c *gin.Context) *uint {
	raw := strings.TrimSpace(c.Query("trackId"))
	if raw == "" {
		return nil
	}
	n, err := strconv.ParseUint(raw, 10, 64)
	if err != nil || n == 0 {
		return nil
	}
	id := uint(n)
	return &id
}
