// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package handlers

import (
	"strconv"
	"strings"

	"github.com/LingByte/TorpedoDetect/internal/engine"
	"github.com/LingByte/TorpedoDetect/internal/models"
	"github.com/LingByte/TorpedoDetect/pkg/common/response"
	ginresp "github.com/LingByte/TorpedoDetect/pkg/common/response/gin"
	"github.com/gin-gonic/gin"
)

func parseIDParam(c *gin.Context) (uint, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		ginresp.WriteError(c, response.New(response.CodeValidation, "invalid id"))
		return 0, false
	}
	return uint(id), true
}

// ── Listings CRUD ────────────────────────────────────────────────

func (h *Handlers) GetListing(c *gin.Context) {
	if !h.requireDB(c) {
		return
	}
	id, ok := parseIDParam(c)
	if !ok {
		return
	}
	row, err := (models.Listing{}).FindByID(h.db, id)
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	h.resolveListing(row)
	ginresp.Success(c, row)
}

type listingCreateReq struct {
	ItemID     string  `json:"itemId"`
	Title      string  `json:"title"`
	Price      float64 `json:"price"`
	SellerID   string  `json:"sellerId"`
	SellerNick string  `json:"sellerNick"`
	Keyword    string  `json:"keyword"`
	Status     string  `json:"status"`
}

func (h *Handlers) CreateListing(c *gin.Context) {
	if !h.requireDB(c) {
		return
	}
	var req listingCreateReq
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.ItemID) == "" || strings.TrimSpace(req.Title) == "" {
		ginresp.WriteError(c, response.New(response.CodeValidation, "itemId and title required"))
		return
	}
	in := &models.Listing{
		ItemID:     strings.TrimSpace(req.ItemID),
		Title:      strings.TrimSpace(req.Title),
		Price:      req.Price,
		SellerID:   req.SellerID,
		SellerNick: req.SellerNick,
		Keyword:    req.Keyword,
		Status:     req.Status,
	}
	res, err := (models.Listing{}).UpsertByItemID(h.db, in)
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	if res.Created {
		ginresp.Created(c, res.Listing)
		return
	}
	ginresp.Success(c, res.Listing)
}

type listingPatchReq struct {
	Title    *string  `json:"title"`
	Price    *float64 `json:"price"`
	Keyword  *string  `json:"keyword"`
	Status   *string  `json:"status"`
	Remark   *string  `json:"remark"`
}

func (h *Handlers) UpdateListing(c *gin.Context) {
	if !h.requireDB(c) {
		return
	}
	id, ok := parseIDParam(c)
	if !ok {
		return
	}
	var req listingPatchReq
	if err := c.ShouldBindJSON(&req); err != nil {
		ginresp.WriteError(c, response.New(response.CodeValidation, "invalid body"))
		return
	}
	patch := map[string]any{}
	if req.Title != nil {
		patch["title"] = *req.Title
	}
	if req.Price != nil {
		patch["price"] = *req.Price
	}
	if req.Keyword != nil {
		patch["keyword"] = *req.Keyword
	}
	if req.Status != nil {
		patch["status"] = *req.Status
	}
	if req.Remark != nil {
		patch["remark"] = *req.Remark
	}
	if len(patch) == 0 {
		ginresp.WriteError(c, response.New(response.CodeValidation, "no fields"))
		return
	}
	row, err := (models.Listing{}).UpdateFields(h.db, id, patch)
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	ginresp.Success(c, row)
}

func (h *Handlers) DeleteListing(c *gin.Context) {
	if !h.requireDB(c) {
		return
	}
	id, ok := parseIDParam(c)
	if !ok {
		return
	}
	if err := (models.Listing{}).Delete(h.db, id); err != nil {
		ginresp.WriteError(c, err)
		return
	}
	ginresp.Success(c, gin.H{"ok": true})
}

// ── Merchants CRUD ───────────────────────────────────────────────

func (h *Handlers) ListMerchants(c *gin.Context) {
	if !h.requireDB(c) {
		return
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("size", "20"))
	rows, total, err := (models.Merchant{}).List(h.db, page, size, models.MerchantListFilter{Q: c.Query("q")})
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	for i := range rows {
		h.resolveMerchant(&rows[i])
	}
	ginresp.Success(c, gin.H{"list": rows, "total": total})
}

func (h *Handlers) GetMerchant(c *gin.Context) {
	if !h.requireDB(c) {
		return
	}
	id, ok := parseIDParam(c)
	if !ok {
		return
	}
	row, err := (models.Merchant{}).FindByID(h.db, id)
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	h.resolveMerchant(row)
	ginresp.Success(c, row)
}

type merchantCreateReq struct {
	SellerID  string `json:"sellerId"`
	Nick      string `json:"nick"`
	ItemCount int    `json:"itemCount"`
	SoldCount int    `json:"soldCount"`
	Note      string `json:"remark"`
}

func (h *Handlers) CreateMerchant(c *gin.Context) {
	if !h.requireDB(c) {
		return
	}
	var req merchantCreateReq
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.SellerID) == "" {
		ginresp.WriteError(c, response.New(response.CodeValidation, "sellerId required"))
		return
	}
	m, err := (models.Merchant{}).UpsertBySellerID(h.db, &models.Merchant{
		SellerID:  strings.TrimSpace(req.SellerID),
		Nick:      req.Nick,
		ItemCount: req.ItemCount,
		SoldCount: req.SoldCount,
		Remark:    req.Note,
	})
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	ginresp.Created(c, m)
}

type merchantPatchReq struct {
	Nick      *string `json:"nick"`
	ItemCount *int    `json:"itemCount"`
	SoldCount *int    `json:"soldCount"`
	Remark    *string `json:"remark"`
}

func (h *Handlers) UpdateMerchant(c *gin.Context) {
	if !h.requireDB(c) {
		return
	}
	id, ok := parseIDParam(c)
	if !ok {
		return
	}
	var req merchantPatchReq
	if err := c.ShouldBindJSON(&req); err != nil {
		ginresp.WriteError(c, response.New(response.CodeValidation, "invalid body"))
		return
	}
	patch := map[string]any{}
	if req.Nick != nil {
		patch["nick"] = *req.Nick
	}
	if req.ItemCount != nil {
		patch["item_count"] = *req.ItemCount
	}
	if req.SoldCount != nil {
		patch["sold_count"] = *req.SoldCount
	}
	if req.Remark != nil {
		patch["remark"] = *req.Remark
	}
	if len(patch) == 0 {
		ginresp.WriteError(c, response.New(response.CodeValidation, "no fields"))
		return
	}
	row, err := (models.Merchant{}).UpdateFields(h.db, id, patch)
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	ginresp.Success(c, row)
}

func (h *Handlers) DeleteMerchant(c *gin.Context) {
	if !h.requireDB(c) {
		return
	}
	id, ok := parseIDParam(c)
	if !ok {
		return
	}
	if err := (models.Merchant{}).Delete(h.db, id); err != nil {
		ginresp.WriteError(c, err)
		return
	}
	ginresp.Success(c, gin.H{"ok": true})
}

func (h *Handlers) FetchMerchantJob(c *gin.Context) {
	if !h.requirePools(c) {
		return
	}
	id, ok := parseIDParam(c)
	if !ok {
		return
	}
	m, err := (models.Merchant{}).FindByID(h.db, id)
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	jobID, err := h.pools.SubmitMerchantFetch(c.Request.Context(), engine.MerchantFetchPayload{
		SellerID:   m.SellerID,
		Source:     "manual",
		AutoFollow: false,
	})
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	ginresp.Success(c, gin.H{"jobId": jobID, "pool": engine.PoolMerchant})
}

// ── Follows update ───────────────────────────────────────────────

type followPatchReq struct {
	Note        *string `json:"note"`
	IntervalSec *int    `json:"intervalSec"`
	Enabled     *bool   `json:"enabled"`
	Pending     *bool   `json:"pending"`
}

func (h *Handlers) GetMerchantFollow(c *gin.Context) {
	if !h.requireDB(c) {
		return
	}
	id, ok := parseIDParam(c)
	if !ok {
		return
	}
	row, err := (models.MerchantFollow{}).FindByID(h.db, id)
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	ginresp.Success(c, row)
}

func (h *Handlers) UpdateMerchantFollow(c *gin.Context) {
	if !h.requireDB(c) {
		return
	}
	id, ok := parseIDParam(c)
	if !ok {
		return
	}
	var req followPatchReq
	if err := c.ShouldBindJSON(&req); err != nil {
		ginresp.WriteError(c, response.New(response.CodeValidation, "invalid body"))
		return
	}
	patch := map[string]any{}
	if req.Note != nil {
		patch["note"] = *req.Note
	}
	if req.IntervalSec != nil {
		patch["interval_sec"] = *req.IntervalSec
	}
	if req.Enabled != nil {
		patch["enabled"] = *req.Enabled
	}
	if req.Pending != nil {
		patch["pending"] = *req.Pending
	}
	if len(patch) == 0 {
		ginresp.WriteError(c, response.New(response.CodeValidation, "no fields"))
		return
	}
	row, err := (models.MerchantFollow{}).UpdateFields(h.db, id, patch)
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	ginresp.Success(c, row)
}

// ── Watches CRUD ─────────────────────────────────────────────────

func (h *Handlers) GetWatch(c *gin.Context) {
	if !h.requireDB(c) {
		return
	}
	id, ok := parseIDParam(c)
	if !ok {
		return
	}
	row, err := (models.Watch{}).FindByID(h.db, id)
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	ginresp.Success(c, row)
}

type watchPatchReq struct {
	Name        *string  `json:"name"`
	Keyword     *string  `json:"keyword"`
	Pages       *int     `json:"pages"`
	IntervalSec *int     `json:"intervalSec"`
	Status      *int     `json:"status"`
	MinPrice    *float64 `json:"minPrice"`
	MaxPrice    *float64 `json:"maxPrice"`
}

func (h *Handlers) UpdateWatch(c *gin.Context) {
	if !h.requireDB(c) {
		return
	}
	id, ok := parseIDParam(c)
	if !ok {
		return
	}
	var req watchPatchReq
	if err := c.ShouldBindJSON(&req); err != nil {
		ginresp.WriteError(c, response.New(response.CodeValidation, "invalid body"))
		return
	}
	patch := map[string]any{}
	if req.Name != nil {
		patch["name"] = *req.Name
	}
	if req.Keyword != nil {
		patch["keyword"] = *req.Keyword
	}
	if req.Pages != nil {
		patch["pages"] = *req.Pages
	}
	if req.IntervalSec != nil {
		patch["interval_sec"] = *req.IntervalSec
	}
	if req.Status != nil {
		patch["status"] = *req.Status
	}
	if req.MinPrice != nil {
		patch["min_price"] = *req.MinPrice
	}
	if req.MaxPrice != nil {
		patch["max_price"] = *req.MaxPrice
	}
	if len(patch) == 0 {
		ginresp.WriteError(c, response.New(response.CodeValidation, "no fields"))
		return
	}
	row, err := (models.Watch{}).UpdateFields(h.db, id, patch)
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	ginresp.Success(c, row)
}

func (h *Handlers) DeleteWatch(c *gin.Context) {
	if !h.requireDB(c) {
		return
	}
	id, ok := parseIDParam(c)
	if !ok {
		return
	}
	if err := (models.Watch{}).Delete(h.db, id); err != nil {
		ginresp.WriteError(c, err)
		return
	}
	ginresp.Success(c, gin.H{"ok": true})
}

// ── Lexicon CRUD ─────────────────────────────────────────────────

func (h *Handlers) GetLexiconTerm(c *gin.Context) {
	if !h.requireDB(c) {
		return
	}
	id, ok := parseIDParam(c)
	if !ok {
		return
	}
	row, err := (models.LexiconTerm{}).FindByID(h.db, id)
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	ginresp.Success(c, row)
}

type lexiconCreateReq struct {
	Term   string `json:"term"`
	Source string `json:"source"`
}

func (h *Handlers) CreateLexiconTerm(c *gin.Context) {
	if !h.requireDB(c) {
		return
	}
	var req lexiconCreateReq
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Term) == "" {
		ginresp.WriteError(c, response.New(response.CodeValidation, "term required"))
		return
	}
	src := req.Source
	if src == "" {
		src = "manual"
	}
	if err := (models.LexiconTerm{}).BumpTerm(h.db, strings.TrimSpace(req.Term), src); err != nil {
		ginresp.WriteError(c, err)
		return
	}
	var row models.LexiconTerm
	if err := h.db.Where("term = ?", strings.TrimSpace(req.Term)).First(&row).Error; err != nil {
		ginresp.WriteError(c, err)
		return
	}
	ginresp.Created(c, row)
}

type lexiconPatchReq struct {
	Count   *int  `json:"count"`
	ProbeOK *bool `json:"probeOk"`
	Source  *string `json:"source"`
}

func (h *Handlers) UpdateLexiconTerm(c *gin.Context) {
	if !h.requireDB(c) {
		return
	}
	id, ok := parseIDParam(c)
	if !ok {
		return
	}
	var req lexiconPatchReq
	if err := c.ShouldBindJSON(&req); err != nil {
		ginresp.WriteError(c, response.New(response.CodeValidation, "invalid body"))
		return
	}
	patch := map[string]any{}
	if req.Count != nil {
		patch["count"] = *req.Count
	}
	if req.ProbeOK != nil {
		patch["probe_ok"] = *req.ProbeOK
	}
	if req.Source != nil {
		patch["source"] = *req.Source
	}
	if len(patch) == 0 {
		ginresp.WriteError(c, response.New(response.CodeValidation, "no fields"))
		return
	}
	row, err := (models.LexiconTerm{}).UpdateFields(h.db, id, patch)
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	ginresp.Success(c, row)
}

func (h *Handlers) DeleteLexiconTerm(c *gin.Context) {
	if !h.requireDB(c) {
		return
	}
	id, ok := parseIDParam(c)
	if !ok {
		return
	}
	if err := (models.LexiconTerm{}).Delete(h.db, id); err != nil {
		ginresp.WriteError(c, err)
		return
	}
	ginresp.Success(c, gin.H{"ok": true})
}

// ── Scan runs ────────────────────────────────────────────────────

func (h *Handlers) GetScanRun(c *gin.Context) {
	if !h.requireDB(c) {
		return
	}
	id, ok := parseIDParam(c)
	if !ok {
		return
	}
	row, err := (models.ScanRun{}).FindByID(h.db, id)
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	ginresp.Success(c, row)
}

func (h *Handlers) DeleteScanRun(c *gin.Context) {
	if !h.requireDB(c) {
		return
	}
	id, ok := parseIDParam(c)
	if !ok {
		return
	}
	if err := (models.ScanRun{}).Delete(h.db, id); err != nil {
		ginresp.WriteError(c, err)
		return
	}
	ginresp.Success(c, gin.H{"ok": true})
}

// ── Briefs ───────────────────────────────────────────────────────

func (h *Handlers) ListBriefs(c *gin.Context) {
	if !h.requireDB(c) {
		return
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("size", "20"))
	rows, total, err := models.ListBriefs(h.db, page, size, c.Query("scope"))
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	out := make([]models.BriefPayload, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.ToPayload())
	}
	ginresp.Success(c, gin.H{"list": out, "total": total})
}

func (h *Handlers) DeleteBrief(c *gin.Context) {
	if !h.requireDB(c) {
		return
	}
	id, ok := parseIDParam(c)
	if !ok {
		return
	}
	if err := models.DeleteBrief(h.db, id); err != nil {
		ginresp.WriteError(c, err)
		return
	}
	ginresp.Success(c, gin.H{"ok": true})
}

// ── Batch delete ─────────────────────────────────────────────────

type batchIDsReq struct {
	IDs []string `json:"ids"`
}

func parseBatchIDs(raw []string) ([]uint, error) {
	if len(raw) == 0 {
		return nil, response.New(response.CodeValidation, "ids required")
	}
	if len(raw) > 500 {
		return nil, response.New(response.CodeValidation, "too many ids (max 500)")
	}
	out := make([]uint, 0, len(raw))
	for _, s := range raw {
		id, err := strconv.ParseUint(strings.TrimSpace(s), 10, 64)
		if err != nil || id == 0 {
			return nil, response.New(response.CodeValidation, "invalid id: "+s)
		}
		out = append(out, uint(id))
	}
	return out, nil
}

func (h *Handlers) BatchDeleteListings(c *gin.Context) {
	if !h.requireDB(c) {
		return
	}
	var req batchIDsReq
	if err := c.ShouldBindJSON(&req); err != nil {
		ginresp.WriteError(c, response.New(response.CodeValidation, "invalid body"))
		return
	}
	ids, err := parseBatchIDs(req.IDs)
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	n, err := (models.Listing{}).DeleteByIDs(h.db, ids)
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	ginresp.Success(c, gin.H{"deleted": n})
}

func (h *Handlers) BatchDeleteMerchants(c *gin.Context) {
	if !h.requireDB(c) {
		return
	}
	var req batchIDsReq
	if err := c.ShouldBindJSON(&req); err != nil {
		ginresp.WriteError(c, response.New(response.CodeValidation, "invalid body"))
		return
	}
	ids, err := parseBatchIDs(req.IDs)
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	n, err := (models.Merchant{}).DeleteByIDs(h.db, ids)
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	ginresp.Success(c, gin.H{"deleted": n})
}

func (h *Handlers) BatchDeleteMerchantFollows(c *gin.Context) {
	if !h.requireDB(c) {
		return
	}
	var req batchIDsReq
	if err := c.ShouldBindJSON(&req); err != nil {
		ginresp.WriteError(c, response.New(response.CodeValidation, "invalid body"))
		return
	}
	ids, err := parseBatchIDs(req.IDs)
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	n, err := (models.MerchantFollow{}).DeleteByIDs(h.db, ids)
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	ginresp.Success(c, gin.H{"deleted": n})
}

func (h *Handlers) BatchDeleteWatches(c *gin.Context) {
	if !h.requireDB(c) {
		return
	}
	var req batchIDsReq
	if err := c.ShouldBindJSON(&req); err != nil {
		ginresp.WriteError(c, response.New(response.CodeValidation, "invalid body"))
		return
	}
	ids, err := parseBatchIDs(req.IDs)
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	n, err := (models.Watch{}).DeleteByIDs(h.db, ids)
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	ginresp.Success(c, gin.H{"deleted": n})
}

func (h *Handlers) BatchDeleteLexiconTerms(c *gin.Context) {
	if !h.requireDB(c) {
		return
	}
	var req batchIDsReq
	if err := c.ShouldBindJSON(&req); err != nil {
		ginresp.WriteError(c, response.New(response.CodeValidation, "invalid body"))
		return
	}
	ids, err := parseBatchIDs(req.IDs)
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	n, err := (models.LexiconTerm{}).DeleteByIDs(h.db, ids)
	if err != nil {
		ginresp.WriteError(c, err)
		return
	}
	ginresp.Success(c, gin.H{"deleted": n})
}
