// Copyright (c) 2026 lingbyte. All rights reserved.

package types

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/LingByte/TorpedoDetect/internal/models"
	"github.com/LingByte/TorpedoDetect/internal/radar/goofish"
	pkgstorage "github.com/LingByte/TorpedoDetect/pkg/storage"
)

// FriendlyScanError rewrites stored scan errors for API / UI.
func FriendlyScanError(raw string) string {
	return goofish.FriendlyScanMessage(raw)
}

// CreateWatchRequest creates a keyword watch.
type CreateWatchRequest struct {
	Name        string   `json:"name" binding:"required,min=1,max=100" validate:"required,min=1,max=100"`
	Keyword     string   `json:"keyword" binding:"required,min=1,max=200" validate:"required,min=1,max=200"`
	Pages       int      `json:"pages" binding:"omitempty,gte=1,lte=10"`
	MinPrice    *float64 `json:"minPrice" binding:"omitempty,gte=0"`
	MaxPrice    *float64 `json:"maxPrice" binding:"omitempty,gte=0"`
	IntervalSec int      `json:"intervalSec" binding:"omitempty,gte=60,lte=86400"`
}

// UpdateWatchRequest updates watch fields.
type UpdateWatchRequest struct {
	Name        *string  `json:"name" binding:"omitempty,min=1,max=100"`
	Pages       *int     `json:"pages" binding:"omitempty,gte=1,lte=10"`
	MinPrice    *float64 `json:"minPrice" binding:"omitempty,gte=0"`
	MaxPrice    *float64 `json:"maxPrice" binding:"omitempty,gte=0"`
	IntervalSec *int     `json:"intervalSec" binding:"omitempty,gte=60,lte=86400"`
	Status      *int     `json:"status" binding:"omitempty,oneof=-1 0 1"`
}

// WatchListRequest lists watches.
type WatchListRequest struct {
	PageRequest
	Keyword string `json:"keyword" form:"keyword"`
	Status  *int   `json:"status" form:"status"`
}

// WatchResponse is the public watch DTO.
// IDs are strings so browsers do not lose snowflake precision.
type WatchResponse struct {
	ID            string     `json:"id"`
	Name          string     `json:"name"`
	Keyword       string     `json:"keyword"`
	Pages         int        `json:"pages"`
	MinPrice      *float64   `json:"minPrice,omitempty"`
	MaxPrice      *float64   `json:"maxPrice,omitempty"`
	IntervalSec   int        `json:"intervalSec"`
	Status        int        `json:"status"`
	LastScannedAt *time.Time `json:"lastScannedAt,omitempty"`
	NextScanAt    *time.Time `json:"nextScanAt,omitempty"`
	CreatedAt     time.Time  `json:"createdAt"`
	UpdatedAt     time.Time  `json:"updatedAt"`
}

// ToWatchResponse maps a model.
func ToWatchResponse(w *models.Watch) WatchResponse {
	return WatchResponse{
		ID:            fmt.Sprintf("%d", w.ID),
		Name:          w.Name,
		Keyword:       w.Keyword,
		Pages:         w.Pages,
		MinPrice:      w.MinPrice,
		MaxPrice:      w.MaxPrice,
		IntervalSec:   w.IntervalSec,
		Status:        w.Status,
		LastScannedAt: w.LastScannedAt,
		NextScanAt:    w.NextScanAt,
		CreatedAt:     w.CreatedAt,
		UpdatedAt:     w.UpdatedAt,
	}
}

// ListingListRequest lists listings.
type ListingListRequest struct {
	PageRequest
	Keyword  string   `json:"keyword" form:"keyword"`
	MinHeat  *float64 `json:"minHeat" form:"minHeat"`
	MinPrice *float64 `json:"minPrice" form:"minPrice"`
	MaxPrice *float64 `json:"maxPrice" form:"maxPrice"`
	Sort     string   `json:"sort" form:"sort"` // heat|price|want|newest
}

// ListingResponse is the public listing DTO.
type ListingResponse struct {
	ID              string     `json:"id"`
	ItemID          string     `json:"itemId"`
	Title           string     `json:"title"`
	Description     string     `json:"description,omitempty"`
	Price           float64    `json:"price"`
	OriginalPrice   float64    `json:"originalPrice,omitempty"`
	WantCount       int        `json:"wantCount"`
	BrowseCount     int        `json:"browseCount"`
	CollectCount    int        `json:"collectCount"`
	Heat            float64    `json:"heat"`
	Location        string     `json:"location,omitempty"`
	SellerNick      string     `json:"sellerNick,omitempty"`
	ImageURL        string     `json:"imageUrl,omitempty"`
	ImageURLs       []string   `json:"imageUrls,omitempty"`
	ItemURL         string     `json:"itemUrl,omitempty"`
	Category        string     `json:"category,omitempty"`
	ConditionLabel  string     `json:"conditionLabel,omitempty"`
	Keyword         string     `json:"keyword,omitempty"`
	Status          string     `json:"status,omitempty"`
	PublishedAt     *time.Time `json:"publishedAt,omitempty"`
	LastSeenAt      time.Time  `json:"lastSeenAt"`
	FirstSeenAt     time.Time  `json:"firstSeenAt"`
	DetailFetchedAt *time.Time `json:"detailFetchedAt,omitempty"`
}

// ToListingResponse maps a model.
func ToListingResponse(l *models.Listing) ListingResponse {
	var gallery []string
	if l.ImageURLs != "" {
		_ = json.Unmarshal([]byte(l.ImageURLs), &gallery)
	}
	for i := range gallery {
		gallery[i] = pkgstorage.AccessURL(gallery[i])
	}
	return ListingResponse{
		ID:              fmt.Sprintf("%d", l.ID),
		ItemID:          l.ItemID,
		Title:           l.Title,
		Description:     l.Description,
		Price:           l.Price,
		OriginalPrice:   l.OriginalPrice,
		WantCount:       l.WantCount,
		BrowseCount:     l.BrowseCount,
		CollectCount:    l.CollectCount,
		Heat:            l.Heat,
		Location:        l.Location,
		SellerNick:      l.SellerNick,
		ImageURL:        pkgstorage.AccessURL(l.ImageURL),
		ImageURLs:       gallery,
		ItemURL:         l.ItemURL,
		Category:        l.Category,
		ConditionLabel:  l.ConditionLabel,
		Keyword:         l.Keyword,
		Status:          l.Status,
		PublishedAt:     l.PublishedAt,
		LastSeenAt:      l.LastSeenAt,
		FirstSeenAt:     l.FirstSeenAt,
		DetailFetchedAt: l.DetailFetchedAt,
	}
}

// ScanListRequest lists scan runs.
type ScanListRequest struct {
	PageRequest
	WatchID *uint `json:"watchId" form:"watchId"`
}

// ScanRunResponse is the public scan DTO.
type ScanRunResponse struct {
	ID           string     `json:"id"`
	WatchID      string     `json:"watchId"`
	Keyword      string     `json:"keyword"`
	Status       string     `json:"status"`
	Fetched      int        `json:"fetched"`
	CreatedCount int        `json:"createdCount"`
	UpdatedCount int        `json:"updatedCount"`
	ErrorMessage string     `json:"errorMessage,omitempty"`
	StartedAt    *time.Time `json:"startedAt,omitempty"`
	FinishedAt   *time.Time `json:"finishedAt,omitempty"`
	CreatedAt    time.Time  `json:"createdAt"`
}

// ToScanRunResponse maps a model.
func ToScanRunResponse(r *models.ScanRun) ScanRunResponse {
	return ScanRunResponse{
		ID:           fmt.Sprintf("%d", r.ID),
		WatchID:      fmt.Sprintf("%d", r.WatchID),
		Keyword:      r.Keyword,
		Status:       r.Status,
		Fetched:      r.Fetched,
		CreatedCount: r.CreatedCount,
		UpdatedCount: r.UpdatedCount,
		ErrorMessage: FriendlyScanError(r.ErrorMessage),
		StartedAt:    r.StartedAt,
		FinishedAt:   r.FinishedAt,
		CreatedAt:    r.CreatedAt,
	}
}

// ReportRequest queries a market report.
type ReportRequest struct {
	Keyword string `json:"keyword" form:"keyword" binding:"required"`
	Limit   int    `json:"limit" form:"limit"`
}

// OpportunityBriefRequest asks for seller-side AI opportunity brief.
type OpportunityBriefRequest struct {
	Keyword string `json:"keyword" binding:"required"`
	Limit   int    `json:"limit"`
	TopN    int    `json:"topN"`
}

// MerchantResponse is a seller DTO.
type MerchantResponse struct {
	ID            string     `json:"id"`
	SellerID      string     `json:"sellerId"`
	Nick          string     `json:"nick"`
	Location      string     `json:"location,omitempty"`
	ListingCount  int        `json:"listingCount"`
	FirstSeenAt   time.Time  `json:"firstSeenAt"`
	LastSeenAt    time.Time  `json:"lastSeenAt"`
	LastNewItemAt *time.Time `json:"lastNewItemAt,omitempty"`
	LastNewItemID string     `json:"lastNewItemId,omitempty"`
}

// ToMerchantResponse maps a model.
func ToMerchantResponse(m *models.Merchant) MerchantResponse {
	return MerchantResponse{
		ID:            fmt.Sprintf("%d", m.ID),
		SellerID:      m.SellerID,
		Nick:          m.Nick,
		Location:      m.Location,
		ListingCount:  m.ListingCount,
		FirstSeenAt:   m.FirstSeenAt,
		LastSeenAt:    m.LastSeenAt,
		LastNewItemAt: m.LastNewItemAt,
		LastNewItemID: m.LastNewItemID,
	}
}

// MerchantEventResponse is a seller activity event.
type MerchantEventResponse struct {
	ID         string    `json:"id"`
	SellerID   string    `json:"sellerId"`
	ItemID     string    `json:"itemId"`
	Event      string    `json:"event"`
	Payload    string    `json:"payload,omitempty"`
	OccurredAt time.Time `json:"occurredAt"`
}

// ToMerchantEventResponse maps a model.
func ToMerchantEventResponse(e *models.MerchantEvent) MerchantEventResponse {
	return MerchantEventResponse{
		ID:         fmt.Sprintf("%d", e.ID),
		SellerID:   e.SellerID,
		ItemID:     e.ItemID,
		Event:      e.Event,
		Payload:    e.Payload,
		OccurredAt: e.OccurredAt,
	}
}
