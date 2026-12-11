// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/LingByte/TorpedoDetect/internal/engine"
	"github.com/LingByte/TorpedoDetect/internal/market"
	"github.com/LingByte/TorpedoDetect/internal/models"
	"github.com/LingByte/TorpedoDetect/pkg/common/response"
	ginresp "github.com/LingByte/TorpedoDetect/pkg/common/response/gin"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func (h *Handlers) requireDB(c *gin.Context) bool {
	if h.db == nil {
		ginresp.WriteError(c, response.New(response.CodeServiceUnavail, "database not configured"))
		return false
	}
	return true
}

func (h *Handlers) requirePools(c *gin.Context) bool {
	if !h.requireDB(c) {
		return false
	}
	if h.pools == nil {
		ginresp.WriteError(c, response.New(response.CodeServiceUnavail, "agent pools not started"))
		return false
	}
	return true
}

// ── Merchants / Follows ──────────────────────────────────────────

type followReq struct {
	SellerID    string `json:"sellerId"`
	Note        string `json:"note"`
	IntervalSec int    `json:"intervalSec"`
	Enabled     *bool  `json:"enabled"`
}

func (h *Handlers) ListMerchantFollows(c *gin.Context) {
	if !h.requireDB(c) {
		return
	}
	pendingOnly := c.Query("pending") == "1" || c.Query("pending") == "true"
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("size", "20"))
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 20
	}
	rows, total, err := (models.MerchantFollow{}).ListTrack(h.db, page, size, false, pendingOnly, parseTrackIDQuery(c))
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	ginresp.Success(c, gin.H{"list": rows, "total": total, "page": page, "size": size})
}

func (h *Handlers) CreateMerchantFollow(c *gin.Context) {
	if !h.requireDB(c) {
		return
	}
	var req followReq
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.SellerID) == "" {
		ginresp.WriteError(c, response.New(response.CodeValidation, "sellerId required"))
		return
	}
	f, err := engine.EnsureFollow(h.db, strings.TrimSpace(req.SellerID), req.Note, false)
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	if req.IntervalSec > 0 {
		f.IntervalSec = req.IntervalSec
		_ = h.db.Save(f).Error
	}
	if req.Enabled != nil {
		f.Enabled = *req.Enabled
		_ = h.db.Save(f).Error
	}
	ginresp.Created(c, f)
}

func (h *Handlers) DeleteMerchantFollow(c *gin.Context) {
	if !h.requireDB(c) {
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		ginresp.WriteError(c, response.New(response.CodeValidation, "invalid id"))
		return
	}
	if err := h.db.Delete(&models.MerchantFollow{}, id).Error; err != nil {
		ginresp.WriteError(c, err)
		return
	}
	ginresp.Success(c, gin.H{"ok": true})
}

func (h *Handlers) ScoutMerchantFollow(c *gin.Context) {
	if !h.requirePools(c) {
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		ginresp.WriteError(c, response.New(response.CodeValidation, "invalid id"))
		return
	}
	var f models.MerchantFollow
	if err := h.db.First(&f, id).Error; err != nil {
		ginresp.WriteError(c, err)
		return
	}
	jobID, err := h.pools.SubmitListingSeller(c.Request.Context(), engine.ListingSellerPayload{
		FollowID:  f.ID,
		SellerID:  f.SellerID,
		Pages:     2,
		AutoChain: true,
	})
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	ginresp.Success(c, gin.H{"jobId": jobID, "pool": engine.PoolListing, "kind": engine.KindListingSeller})
}

// ── Listings / Lexicon / Report ──────────────────────────────────

func (h *Handlers) ListListings(c *gin.Context) {
	if !h.requireDB(c) {
		return
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("size", "20"))
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 20
	}
	f := models.ListingListFilter{
		Keyword:  c.Query("q"),
		SellerID: c.Query("sellerId"),
		Status:   c.Query("status"),
		TrackID:  parseTrackIDQuery(c),
		Sort:     c.DefaultQuery("sort", "heat"),
	}
	rows, total, err := (models.Listing{}).List(h.db, page, size, f)
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	for i := range rows {
		h.resolveListing(&rows[i])
	}
	ginresp.Success(c, gin.H{"list": rows, "total": total, "page": page, "size": size})
}

func (h *Handlers) ListLexicon(c *gin.Context) {
	if !h.requireDB(c) {
		return
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("size", "20"))
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 20
	}
	rows, total, err := (models.LexiconTerm{}).ListTrack(h.db, page, size, c.Query("q"), parseTrackIDQuery(c))
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	ginresp.Success(c, gin.H{"list": rows, "total": total, "page": page, "size": size})
}

func (h *Handlers) GetMarketReport(c *gin.Context) {
	if !h.requireDB(c) {
		return
	}
	scope := c.DefaultQuery("scope", "global")
	rep, risks, err := engine.BuildReportOnly(h.db, scope, 500)
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	ginresp.Success(c, gin.H{"report": rep, "riskTags": risks})
}

func (h *Handlers) GetLatestBrief(c *gin.Context) {
	if !h.requireDB(c) {
		return
	}
	scope := c.Query("scope")
	row, err := models.LatestBrief(h.db, scope)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			ginresp.Success(c, nil)
			return
		}
		ginresp.WriteError(c, err)
		return
	}
	ginresp.Success(c, row.ToPayload())
}

func (h *Handlers) GenerateBrief(c *gin.Context) {
	if !h.requireDB(c) {
		return
	}
	scope := c.DefaultQuery("scope", "global")
	rep, risks, err := engine.BuildReportOnly(h.db, scope, 500)
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Minute)
	defer cancel()
	brief, err := market.GenerateBrief(ctx, h.cfg.AI, rep, risks)
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	reportJSON, _ := jsonMarshal(rep)
	row, err := models.SaveBrief(h.db, brief, reportJSON)
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	ginresp.Success(c, gin.H{"brief": row.ToPayload(), "report": rep, "riskTags": risks})
}

// ── Agents（一律投递协程池，HTTP 立即返回 jobId）────────────────

type coldStartReq struct {
	Keyword string `json:"keyword"`
	Pages   int    `json:"pages"`
	TrackID uint   `json:"trackId"`
}

// ColdStart：关键词搜索 → 列表入库 → 异步拉商家画像 → 达标自动订阅。
func (h *Handlers) ColdStart(c *gin.Context) {
	if !h.requirePools(c) {
		return
	}
	var req coldStartReq
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Keyword) == "" {
		ginresp.WriteError(c, response.New(response.CodeValidation, "keyword required"))
		return
	}
	pages := req.Pages
	if pages <= 0 {
		pages = 1
	}
	jobID, err := h.pools.SubmitListingSearch(c.Request.Context(), engine.ListingSearchPayload{
		Keyword:   strings.TrimSpace(req.Keyword),
		Pages:     pages,
		TrackID:   req.TrackID,
		KindHint:  models.ScanKindDiscovery,
		AutoChain: true,
	})
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	ginresp.Success(c, gin.H{
		"jobId":   jobID,
		"pool":    engine.PoolListing,
		"kind":    engine.KindListingSearch,
		"trackId": req.TrackID,
		"message": "已入队：列表搜索完成后会自动投递商家画像与详情任务",
	})
}

func (h *Handlers) RunEnrich(c *gin.Context) {
	if !h.requirePools(c) {
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "15"))
	jobID, err := h.pools.SubmitEnrich(c.Request.Context(), engine.EnrichPayload{Limit: limit})
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	ginresp.Success(c, gin.H{"jobId": jobID, "pool": engine.PoolDetail, "kind": engine.KindListingEnrich})
}

// MirrorBackfill 把库里仍指向闲鱼 CDN 的封面/图集/头像转存到对象存储。
func (h *Handlers) MirrorBackfill(c *gin.Context) {
	if !h.requirePools(c) {
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "100"))
	res, err := h.pools.BackfillMirrorImages(c.Request.Context(), limit)
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	ginresp.Success(c, res)
}

func (h *Handlers) RunRival(c *gin.Context) {
	if !h.requirePools(c) {
		return
	}
	term := strings.TrimSpace(c.Query("term"))
	if term == "" {
		terms, err := (models.LexiconTerm{}).TopTerms(h.db, 5)
		if err != nil {
			ginresp.WriteError(c, err)
			return
		}
		ids := make([]string, 0, len(terms))
		for _, t := range terms {
			id, err := h.pools.SubmitListingSearch(c.Request.Context(), engine.ListingSearchPayload{
				Keyword:   t.Term,
				Pages:     1,
				KindHint:  models.ScanKindRival,
				AutoChain: false,
			})
			if err != nil {
				continue
			}
			ids = append(ids, id)
		}
		ginresp.Success(c, gin.H{"jobIds": ids, "pool": engine.PoolListing})
		return
	}
	jobID, err := h.pools.SubmitListingSearch(c.Request.Context(), engine.ListingSearchPayload{
		Keyword:   term,
		Pages:     1,
		KindHint:  models.ScanKindRival,
		AutoChain: false,
	})
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	ginresp.Success(c, gin.H{"jobId": jobID, "pool": engine.PoolListing, "kind": engine.KindListingSearch})
}

func (h *Handlers) ListAgentPools(c *gin.Context) {
	if !h.requirePools(c) {
		return
	}
	ginresp.Success(c, gin.H{
		"pools": []gin.H{
			{"name": engine.PoolListing, "kinds": []string{engine.KindListingSearch, engine.KindListingSeller}},
			{"name": engine.PoolDetail, "kinds": []string{engine.KindListingEnrich}},
			{"name": engine.PoolMerchant, "kinds": []string{engine.KindMerchantFetch}},
		},
		"note": "goofish 采集只进这三池；HTTP 不阻塞等待浏览器",
	})
}

func (h *Handlers) ListExpandCandidates(c *gin.Context) {
	if !h.requireDB(c) {
		return
	}
	rows, err := engine.ProposeExpandMerchants(h.db, 30)
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	ginresp.Success(c, rows)
}

type expandActionReq struct {
	SellerID string `json:"sellerId"`
	Note     string `json:"note"`
}

func (h *Handlers) QueueExpand(c *gin.Context) {
	if !h.requireDB(c) {
		return
	}
	var req expandActionReq
	if err := c.ShouldBindJSON(&req); err != nil || req.SellerID == "" {
		ginresp.WriteError(c, response.New(response.CodeValidation, "sellerId required"))
		return
	}
	f, err := engine.QueueExpandCandidate(h.db, req.SellerID, req.Note)
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	ginresp.Success(c, f)
}

func (h *Handlers) ConfirmExpand(c *gin.Context) {
	if !h.requireDB(c) {
		return
	}
	var req expandActionReq
	if err := c.ShouldBindJSON(&req); err != nil || req.SellerID == "" {
		ginresp.WriteError(c, response.New(response.CodeValidation, "sellerId required"))
		return
	}
	f, err := engine.ConfirmExpand(h.db, req.SellerID)
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	out := gin.H{"follow": f}
	if h.pools != nil && f != nil {
		if jobID, err := h.pools.SubmitListingSeller(c.Request.Context(), engine.ListingSellerPayload{
			FollowID:  f.ID,
			SellerID:  f.SellerID,
			Pages:     2,
			AutoChain: true,
		}); err == nil {
			out["jobId"] = jobID
			out["pool"] = engine.PoolListing
		}
	}
	ginresp.Success(c, out)
}

func (h *Handlers) RejectExpand(c *gin.Context) {
	if !h.requireDB(c) {
		return
	}
	var req expandActionReq
	if err := c.ShouldBindJSON(&req); err != nil || req.SellerID == "" {
		ginresp.WriteError(c, response.New(response.CodeValidation, "sellerId required"))
		return
	}
	if err := engine.RejectExpand(h.db, req.SellerID); err != nil {
		ginresp.WriteError(c, err)
		return
	}
	ginresp.Success(c, gin.H{"ok": true})
}

// ── Watches ──────────────────────────────────────────────────────

type watchReq struct {
	Name        string   `json:"name"`
	Keyword     string   `json:"keyword"`
	Pages       int      `json:"pages"`
	MinPrice    *float64 `json:"minPrice"`
	MaxPrice    *float64 `json:"maxPrice"`
	IntervalSec int      `json:"intervalSec"`
	Status      *int     `json:"status"`
	TrackID     uint     `json:"trackId"`
}

func (h *Handlers) ListWatches(c *gin.Context) {
	if !h.requireDB(c) {
		return
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("size", "20"))
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 20
	}
	rows, total, err := (models.Watch{}).List(h.db, page, size, models.WatchListFilter{
		Keyword: c.Query("q"),
		TrackID: parseTrackIDQuery(c),
	})
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	ginresp.Success(c, gin.H{"list": rows, "total": total, "page": page, "size": size})
}

func (h *Handlers) CreateWatch(c *gin.Context) {
	if !h.requireDB(c) {
		return
	}
	var req watchReq
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Keyword) == "" {
		ginresp.WriteError(c, response.New(response.CodeValidation, "keyword required"))
		return
	}
	w, err := engine.PromoteWatchTrack(h.db, strings.TrimSpace(req.Keyword), req.Name, req.TrackID)
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	if req.Pages > 0 {
		w.Pages = req.Pages
	}
	if req.IntervalSec > 0 {
		w.IntervalSec = req.IntervalSec
	}
	w.MinPrice = req.MinPrice
	w.MaxPrice = req.MaxPrice
	_ = h.db.Save(w).Error
	ginresp.Created(c, w)
}

func (h *Handlers) PromoteWatchFromTerm(c *gin.Context) {
	if !h.requireDB(c) {
		return
	}
	var req watchReq
	if err := c.ShouldBindJSON(&req); err != nil || req.Keyword == "" {
		ginresp.WriteError(c, response.New(response.CodeValidation, "keyword required"))
		return
	}
	w, err := engine.PromoteWatchTrack(h.db, req.Keyword, req.Name, req.TrackID)
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	ginresp.Created(c, w)
}

func (h *Handlers) ScanWatch(c *gin.Context) {
	if !h.requirePools(c) {
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		ginresp.WriteError(c, response.New(response.CodeValidation, "invalid id"))
		return
	}
	w, err := (models.Watch{}).FindByID(h.db, uint(id))
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	jobID, err := h.pools.SubmitListingSearch(c.Request.Context(), engine.ListingSearchPayload{
		Keyword:   w.Keyword,
		Pages:     w.Pages,
		WatchID:   w.ID,
		KindHint:  models.ScanKindWatch,
		MinPrice:  w.MinPrice,
		MaxPrice:  w.MaxPrice,
		AutoChain: true,
	})
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	ginresp.Success(c, gin.H{"jobId": jobID, "pool": engine.PoolListing, "kind": engine.KindListingSearch})
}

func (h *Handlers) ListScanRuns(c *gin.Context) {
	if !h.requireDB(c) {
		return
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("size", "30"))
	kind := c.Query("kind")
	rows, total, err := (models.ScanRun{}).List(h.db, page, size, nil, kind)
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	ginresp.Success(c, gin.H{"list": rows, "total": total})
}

func jsonMarshal(v any) (string, error) {
	b, err := json.Marshal(v)
	return string(b), err
}
