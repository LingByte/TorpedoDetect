// Copyright (c) 2026 lingbyte. All rights reserved.

// Package types defines shared DTOs used across handler and API layers.
package types

import (
	"fmt"
	"strconv"
)

// PageRequest is the standard pagination query parameter.
type PageRequest struct {
	Page int `json:"page" form:"page" example:"1" validate:"gte=1"`
	Size int `json:"size" form:"size" example:"20" validate:"gte=1,lte=100"`
}

// Normalize returns sanitized (page, size) with defaults.
func (r *PageRequest) Normalize() (int, int) {
	page := r.Page
	size := r.Size
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 20
	}
	return page, size
}

// IDRequest extracts an ID from the URL path as a string (snowflake-safe).
type IDRequest struct {
	IDStr string `json:"id" uri:"id" example:"1" binding:"required" validate:"required"`
}

// ID parses the path id as uint (snowflake).
func (r IDRequest) ID() (uint, error) {
	v, err := strconv.ParseUint(r.IDStr, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid id: %s", r.IDStr)
	}
	return uint(v), nil
}

// FileUploadResponse is the response for a successful file upload.
type FileUploadResponse struct {
	Key       string `json:"key" example:"avatars/20260107_120000_photo.jpg"`
	Name      string `json:"name" example:"photo.jpg"`
	Size      int64  `json:"size" example:"102400"`
	PublicURL string `json:"publicUrl" example:"/uploads/avatars/20260107_120000_photo.jpg"`
}
