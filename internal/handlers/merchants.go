// Copyright (c) 2026 lingbyte. All rights reserved.

package handlers

import (
	"strings"

	"github.com/LingByte/TorpedoDetect/internal/models"
	"github.com/LingByte/TorpedoDetect/internal/types"
	"github.com/LingByte/TorpedoDetect/pkg/common/response"
	respgin "github.com/LingByte/TorpedoDetect/pkg/common/response/gin"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// ListMerchants returns sellers seen in scans.
func (h *Handlers) ListMerchants(c *gin.Context) {
	var req types.PageRequest
	_ = c.ShouldBindQuery(&req)
	page, size := req.Normalize()
	keyword := c.Query("keyword")
	if h.db == nil {
		respgin.Success(c, response.NewPage([]types.MerchantResponse{}, 0, page, size))
		return
	}
	rows, total, err := models.Merchant{}.List(h.db.WithContext(c.Request.Context()), page, size, keyword)
	if err != nil {
		respgin.FailWithCode(c, response.CodeInternal, err.Error(), nil)
		return
	}
	out := make([]types.MerchantResponse, len(rows))
	for i := range rows {
		out[i] = types.ToMerchantResponse(&rows[i])
	}
	respgin.Success(c, response.NewPage(out, total, page, size))
}

// GetMerchant returns one seller plus recent events.
func (h *Handlers) GetMerchant(c *gin.Context) {
	sellerID := c.Param("sellerId")
	if sellerID == "" {
		respgin.FailWithCode(c, response.CodeBadRequest, "sellerId required", nil)
		return
	}
	if h.db == nil {
		respgin.FailWithCode(c, response.CodeInternal, "database not configured", nil)
		return
	}
	m, err := models.Merchant{}.FindBySellerID(h.db.WithContext(c.Request.Context()), sellerID)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			respgin.FailWithCode(c, response.CodeNotFound, "商家不存在", nil)
			return
		}
		respgin.FailWithCode(c, response.CodeInternal, err.Error(), nil)
		return
	}
	events, _ := models.MerchantEvent{}.RecentForSeller(h.db.WithContext(c.Request.Context()), sellerID, 20)
	evOut := make([]types.MerchantEventResponse, len(events))
	for i := range events {
		evOut[i] = types.ToMerchantEventResponse(&events[i])
	}
	respgin.Success(c, gin.H{
		"merchant": types.ToMerchantResponse(m),
		"events":   evOut,
	})
}

// ListMerchantListings returns listings for a seller.
func (h *Handlers) ListMerchantListings(c *gin.Context) {
	sellerID := c.Param("sellerId")
	if sellerID == "" {
		respgin.FailWithCode(c, response.CodeBadRequest, "sellerId required", nil)
		return
	}
	var req types.PageRequest
	_ = c.ShouldBindQuery(&req)
	page, size := req.Normalize()
	if h.db == nil {
		respgin.Success(c, response.NewPage([]types.ListingResponse{}, 0, page, size))
		return
	}
	db := h.db.WithContext(c.Request.Context())
	m, _ := models.Merchant{}.FindBySellerID(db, sellerID)
	q := db.Model(&models.Listing{})
	switch {
	case m != nil && m.Nick != "":
		q = q.Where("seller_id = ? OR seller_id = ? OR seller_nick = ?", m.SellerID, models.NickKey(m.Nick), m.Nick)
	case models.IsNickKey(sellerID):
		nick := strings.TrimPrefix(sellerID, "nick:")
		q = q.Where("seller_id = ? OR seller_nick = ?", sellerID, nick)
	default:
		q = q.Where("seller_id = ?", sellerID)
	}
	var total int64
	_ = q.Count(&total).Error
	var rows []models.Listing
	err := q.Order("last_seen_at DESC").Offset((page - 1) * size).Limit(size).Find(&rows).Error
	if err != nil {
		respgin.FailWithCode(c, response.CodeInternal, err.Error(), nil)
		return
	}
	out := make([]types.ListingResponse, len(rows))
	for i := range rows {
		out[i] = types.ToListingResponse(&rows[i])
	}
	respgin.Success(c, response.NewPage(out, total, page, size))
}
