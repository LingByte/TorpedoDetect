// Copyright (c) 2026 lingbyte. All rights reserved.

package handlers

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/LingByte/TorpedoDetect/internal/models"
	"github.com/LingByte/TorpedoDetect/internal/radar"
	"github.com/LingByte/TorpedoDetect/internal/radar/goofish"
	"github.com/LingByte/TorpedoDetect/internal/service/crawler/watch"
	"github.com/LingByte/TorpedoDetect/internal/types"
	"github.com/LingByte/TorpedoDetect/pkg/common/response"
	respgin "github.com/LingByte/TorpedoDetect/pkg/common/response/gin"
	"github.com/LingByte/TorpedoDetect/pkg/common/validate"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// CreateWatch creates a keyword watch.
func (h *Handlers) CreateWatch(c *gin.Context) {
	var req types.CreateWatchRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respgin.WriteError(c, response.New(response.CodeBadRequest, err.Error()))
		return
	}
	if err := validate.Validate(&req); err != nil {
		respgin.WriteError(c, response.New(response.CodeBadRequest, err.Error()))
		return
	}
	if h.db == nil {
		respgin.WriteError(c, response.New(response.CodeInternal, "database not configured"))
		return
	}

	pages := req.Pages
	if pages == 0 {
		pages = 2
	}
	interval := req.IntervalSec
	if interval == 0 {
		interval = 300
	}
	now := time.Now()
	w := &models.Watch{
		Name:        req.Name,
		Keyword:     req.Keyword,
		Pages:       pages,
		MinPrice:    req.MinPrice,
		MaxPrice:    req.MaxPrice,
		IntervalSec: interval,
		Status:      models.WatchStatusActive,
		NextScanAt:  &now,
	}
	if err := h.db.WithContext(c.Request.Context()).Create(w).Error; err != nil {
		respgin.WriteError(c, response.Err(response.CodeInternal))
		return
	}
	respgin.Success(c, types.ToWatchResponse(w))
}

// ListWatches returns watches.
func (h *Handlers) ListWatches(c *gin.Context) {
	var req types.WatchListRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		respgin.WriteError(c, response.New(response.CodeBadRequest, err.Error()))
		return
	}
	page, size := req.Normalize()
	if h.db == nil {
		respgin.Success(c, response.NewPage([]types.WatchResponse{}, 0, page, size))
		return
	}
	rows, total, err := models.Watch{}.List(h.db.WithContext(c.Request.Context()), page, size, models.WatchListFilter{
		Keyword: req.Keyword,
		Status:  req.Status,
	})
	if err != nil {
		respgin.WriteError(c, response.Err(response.CodeInternal))
		return
	}
	out := make([]types.WatchResponse, len(rows))
	for i := range rows {
		out[i] = types.ToWatchResponse(&rows[i])
	}
	respgin.Success(c, response.NewPage(out, total, page, size))
}

// GetWatch returns one watch.
func (h *Handlers) GetWatch(c *gin.Context) {
	var req types.IDRequest
	if err := c.ShouldBindUri(&req); err != nil {
		respgin.WriteError(c, response.Err(response.CodeBadRequest))
		return
	}
	id, err := req.ID()
	if err != nil {
		respgin.FailWithCode(c, response.CodeBadRequest, err.Error(), nil)
		return
	}
	if h.db == nil {
		respgin.WriteError(c, response.Err(response.CodeNotFound))
		return
	}
	w, err := models.Watch{}.FindByID(h.db.WithContext(c.Request.Context()), id)
	if err != nil {
		respgin.WriteError(c, response.Err(response.CodeNotFound))
		return
	}
	respgin.Success(c, types.ToWatchResponse(w))
}

// UpdateWatch updates a watch.
func (h *Handlers) UpdateWatch(c *gin.Context) {
	var idReq types.IDRequest
	if err := c.ShouldBindUri(&idReq); err != nil {
		respgin.WriteError(c, response.Err(response.CodeBadRequest))
		return
	}
	id, err := idReq.ID()
	if err != nil {
		respgin.FailWithCode(c, response.CodeBadRequest, err.Error(), nil)
		return
	}
	var req types.UpdateWatchRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respgin.WriteError(c, response.New(response.CodeBadRequest, err.Error()))
		return
	}
	if h.db == nil {
		respgin.WriteError(c, response.New(response.CodeInternal, "database not configured"))
		return
	}
	w, err := models.Watch{}.FindByID(h.db.WithContext(c.Request.Context()), id)
	if err != nil {
		respgin.WriteError(c, response.Err(response.CodeNotFound))
		return
	}
	if req.Name != nil {
		w.Name = *req.Name
	}
	if req.Pages != nil {
		w.Pages = *req.Pages
	}
	if req.MinPrice != nil {
		w.MinPrice = req.MinPrice
	}
	if req.MaxPrice != nil {
		w.MaxPrice = req.MaxPrice
	}
	if req.IntervalSec != nil {
		w.IntervalSec = *req.IntervalSec
	}
	if req.Status != nil {
		w.Status = *req.Status
	}
	if err := h.db.WithContext(c.Request.Context()).Save(w).Error; err != nil {
		respgin.WriteError(c, response.Err(response.CodeInternal))
		return
	}
	respgin.Success(c, types.ToWatchResponse(w))
}

// DeleteWatch soft-deletes a watch.
func (h *Handlers) DeleteWatch(c *gin.Context) {
	var req types.IDRequest
	if err := c.ShouldBindUri(&req); err != nil {
		respgin.WriteError(c, response.Err(response.CodeBadRequest))
		return
	}
	id, err := req.ID()
	if err != nil {
		respgin.FailWithCode(c, response.CodeBadRequest, err.Error(), nil)
		return
	}
	if h.db == nil {
		respgin.WriteError(c, response.New(response.CodeInternal, "database not configured"))
		return
	}
	res := h.db.WithContext(c.Request.Context()).Delete(&models.Watch{}, id)
	if res.Error != nil {
		respgin.WriteError(c, response.Err(response.CodeInternal))
		return
	}
	if res.RowsAffected == 0 {
		respgin.FailWithCode(c, response.CodeNotFound, "关注不存在（ID 可能因精度丢失已失效，请刷新页面后重试）", nil)
		return
	}
	respgin.Success(c, gin.H{"deleted": true})
}

// ScanWatch enqueues an async scan job and returns immediately with status=pending/running.
func (h *Handlers) ScanWatch(c *gin.Context) {
	var req types.IDRequest
	if err := c.ShouldBindUri(&req); err != nil {
		respgin.WriteError(c, response.Err(response.CodeBadRequest))
		return
	}
	id, err := req.ID()
	if err != nil {
		respgin.FailWithCode(c, response.CodeBadRequest, err.Error(), nil)
		return
	}
	if h.scans == nil {
		respgin.FailWithCode(c, response.CodeInternal, "scan service not ready", nil)
		return
	}
	// Fail fast with UI-friendly copy before queuing a doomed job.
	if h.sessions != nil && !h.sessions.HasAvailable() {
		lease, err := h.sessions.Acquire(c.Request.Context())
		if err != nil {
			code := response.CodeUnauthorized
			if goofish.IsRiskErr(err) {
				code = response.CodeForbidden
			}
			respgin.FailWithCode(c, code, goofish.UserMessage(err), gin.H{"needLogin": errors.Is(err, goofish.ErrNotLoggedIn)})
			return
		}
		lease.Release()
	}
	run, err := h.scans.StartWatchScan(c.Request.Context(), id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			respgin.FailWithCode(c, response.CodeNotFound, "关注不存在（ID 可能已失效，请刷新关注列表后重试）", nil)
			return
		}
		if errors.Is(err, watch.ErrPoolFull) {
			c.JSON(429, gin.H{
				"code":  response.CodeNumRateLimited,
				"msg":   err.Error(),
				"error": string(response.CodeRateLimited),
				"data":  nil,
			})
			return
		}
		respgin.FailWithCode(c, response.CodeInternal, goofish.UserMessage(err), nil)
		return
	}
	respgin.Success(c, types.ToScanRunResponse(run))
}

// GetScanRun returns one scan run (for async job polling).
func (h *Handlers) GetScanRun(c *gin.Context) {
	var req types.IDRequest
	if err := c.ShouldBindUri(&req); err != nil {
		respgin.WriteError(c, response.Err(response.CodeBadRequest))
		return
	}
	id, err := req.ID()
	if err != nil {
		respgin.FailWithCode(c, response.CodeBadRequest, err.Error(), nil)
		return
	}
	if h.scans == nil {
		respgin.FailWithCode(c, response.CodeInternal, "scan service not ready", nil)
		return
	}
	run, err := h.scans.GetScanRun(c.Request.Context(), id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			respgin.FailWithCode(c, response.CodeNotFound, "扫描记录不存在", nil)
			return
		}
		respgin.FailWithCode(c, response.CodeInternal, err.Error(), nil)
		return
	}
	respgin.Success(c, types.ToScanRunResponse(run))
}

// ListListings returns the listing catalog sorted by heat by default.
func (h *Handlers) ListListings(c *gin.Context) {
	var req types.ListingListRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		respgin.WriteError(c, response.New(response.CodeBadRequest, err.Error()))
		return
	}
	page, size := req.Normalize()
	if h.db == nil {
		respgin.Success(c, response.NewPage([]types.ListingResponse{}, 0, page, size))
		return
	}
	rows, total, err := models.Listing{}.List(h.db.WithContext(c.Request.Context()), page, size, models.ListingListFilter{
		Keyword:  req.Keyword,
		MinHeat:  req.MinHeat,
		MinPrice: req.MinPrice,
		MaxPrice: req.MaxPrice,
		Sort:     req.Sort,
	})
	if err != nil {
		respgin.WriteError(c, response.Err(response.CodeInternal))
		return
	}
	out := make([]types.ListingResponse, len(rows))
	for i := range rows {
		out[i] = types.ToListingResponse(&rows[i])
	}
	respgin.Success(c, response.NewPage(out, total, page, size))
}

// GetListing returns one listing.
func (h *Handlers) GetListing(c *gin.Context) {
	var req types.IDRequest
	if err := c.ShouldBindUri(&req); err != nil {
		respgin.WriteError(c, response.Err(response.CodeBadRequest))
		return
	}
	id, err := req.ID()
	if err != nil {
		respgin.FailWithCode(c, response.CodeBadRequest, err.Error(), nil)
		return
	}
	if h.db == nil {
		respgin.WriteError(c, response.Err(response.CodeNotFound))
		return
	}
	row, err := models.Listing{}.FindByID(h.db.WithContext(c.Request.Context()), id)
	if err != nil {
		respgin.WriteError(c, response.Err(response.CodeNotFound))
		return
	}
	respgin.Success(c, types.ToListingResponse(row))
}

// ListScans returns scan runs.
func (h *Handlers) ListScans(c *gin.Context) {
	var req types.ScanListRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		respgin.WriteError(c, response.New(response.CodeBadRequest, err.Error()))
		return
	}
	page, size := req.Normalize()
	if h.db == nil {
		respgin.Success(c, response.NewPage([]types.ScanRunResponse{}, 0, page, size))
		return
	}
	rows, total, err := models.ScanRun{}.List(h.db.WithContext(c.Request.Context()), page, size, req.WatchID)
	if err != nil {
		respgin.WriteError(c, response.Err(response.CodeInternal))
		return
	}
	out := make([]types.ScanRunResponse, len(rows))
	for i := range rows {
		out[i] = types.ToScanRunResponse(&rows[i])
	}
	respgin.Success(c, response.NewPage(out, total, page, size))
}

// MarketReport returns heat + opportunity analysis.
func (h *Handlers) MarketReport(c *gin.Context) {
	var req types.ReportRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		respgin.WriteError(c, response.New(response.CodeBadRequest, err.Error()))
		return
	}
	if h.radar == nil {
		respgin.WriteError(c, response.New(response.CodeInternal, "radar service not ready"))
		return
	}
	rep, err := h.radar.ReportForKeyword(c.Request.Context(), req.Keyword, req.Limit)
	if err != nil {
		respgin.WriteError(c, response.New(response.CodeInternal, err.Error()))
		return
	}
	respgin.Success(c, rep)
}

// OpportunityBrief returns rule MarketReport plus seller-side AI brief.
func (h *Handlers) OpportunityBrief(c *gin.Context) {
	var req types.OpportunityBriefRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respgin.WriteError(c, response.New(response.CodeBadRequest, err.Error()))
		return
	}
	if h.radar == nil {
		respgin.WriteError(c, response.New(response.CodeInternal, "radar service not ready"))
		return
	}
	aiCfg := h.cfg.AI
	out, err := h.radar.OpportunityBriefForKeyword(c.Request.Context(), req.Keyword, req.Limit, req.TopN, aiCfg)
	if err != nil {
		respgin.FailWithCode(c, response.CodeInternal, err.Error(), nil)
		return
	}
	respgin.Success(c, out)
}

// RadarStatus returns collector backend info plus pool health.
func (h *Handlers) RadarStatus(c *gin.Context) {
	out := gin.H{
		"collector": "goofish",
		"mode":      "production",
		"note":      "页面驱动 mtop 搜索；请先完成扫码登录再扫描",
	}
	if h.scans != nil {
		for k, v := range h.scans.HealthSnapshot() {
			out[k] = v
		}
	}
	respgin.Success(c, out)
}

// GetGoofishSession is a legacy alias for the first/default pool session.
func (h *Handlers) GetGoofishSession(c *gin.Context) {
	row, sess, err := h.defaultSession()
	if err != nil {
		respgin.WriteError(c, response.New(response.CodeInternal, err.Error()))
		return
	}
	st, err := sess.Status(c.Request.Context())
	if err != nil {
		respgin.WriteError(c, response.New(response.CodeInternal, err.Error()))
		return
	}
	_, _ = h.sessions.RefreshLoginCache(row.ID)
	respgin.Success(c, sessionStatusJSON(row.ID, row, st, h.sessions.SlotAvailable(row.ID)))
}

// ProbeGoofishDetail calls idle.pc.detail once for debugging (returns parsed fields / error).
func (h *Handlers) ProbeGoofishDetail(c *gin.Context) {
	itemID := strings.TrimSpace(c.Query("itemId"))
	if itemID == "" {
		respgin.FailWithCode(c, response.CodeBadRequest, "itemId required", nil)
		return
	}
	if h.sessions == nil || !h.sessions.HasAvailable() {
		respgin.FailWithCode(c, response.CodeForbidden, goofish.UserMessage(goofish.ErrNotLoggedIn), nil)
		return
	}
	lease, err := h.sessions.Acquire(c.Request.Context())
	if err != nil {
		respgin.FailWithCode(c, response.CodeForbidden, goofish.UserMessage(err), nil)
		return
	}
	defer lease.Release()
	if lease.Session.NeedVerify() || lease.Session.CooldownUntil().After(time.Now()) {
		respgin.FailWithCode(c, response.CodeForbidden, goofish.UserMessage(goofish.ErrRiskControl), gin.H{
			"needVerify": lease.Session.NeedVerify(),
			"verifyUrl":  lease.Session.VerifyURL(),
		})
		return
	}
	col := goofish.NewCollector(lease.Session)
	res := col.ProbeDetail(c.Request.Context(), itemID)
	respgin.Success(c, res)
}

// LoginGoofishSession starts QR login on the default session (legacy).
func (h *Handlers) LoginGoofishSession(c *gin.Context) {
	row, sess, err := h.defaultSession()
	if err != nil {
		respgin.FailWithCode(c, response.CodeInternal, err.Error(), nil)
		return
	}
	st, err := sess.StartLoginInteractive(3 * time.Minute)
	if err != nil {
		respgin.FailWithCode(c, response.CodeInternal, err.Error(), nil)
		return
	}
	respgin.Success(c, gin.H{
		"id":           fmt.Sprintf("%d", row.ID),
		"started":      true,
		"loginPending": st.LoginPending,
		"loginUrl":     st.LoginURL,
		"qrImage":      st.QRImage,
		"loggedIn":     st.LoggedIn,
		"userId":       st.Account.UserID,
		"nick":         st.Account.Nick,
		"profileDir":   st.ProfileDir,
		"hint":         "请使用闲鱼 App 扫描下方二维码；登录走 passport 接口，无需弹出 Chrome",
	})
}

// ClearGoofishSession deletes the default session profile (legacy).
func (h *Handlers) ClearGoofishSession(c *gin.Context) {
	row, sess, err := h.defaultSession()
	if err != nil {
		respgin.WriteError(c, response.New(response.CodeInternal, err.Error()))
		return
	}
	if err := sess.ClearProfile(); err != nil {
		respgin.WriteError(c, response.New(response.CodeInternal, err.Error()))
		return
	}
	_ = h.sessions.SetEnabled(row.ID, true)
	_, _ = h.sessions.RefreshLoginCache(row.ID)
	respgin.Success(c, gin.H{"cleared": true, "id": fmt.Sprintf("%d", row.ID)})
}
