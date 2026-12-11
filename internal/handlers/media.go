// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package handlers

import (
	"encoding/json"
	"strings"

	"github.com/LingByte/TorpedoDetect/internal/media"
	"github.com/LingByte/TorpedoDetect/internal/models"
)

func (h *Handlers) resolveListing(l *models.Listing) {
	if h == nil || l == nil {
		return
	}
	l.ImageURL = media.ResolveURL(h.media, l.ImageURL)
	l.ImageURLs = resolveImageURLListJSON(h, l.ImageURLs)
}

func (h *Handlers) resolveMerchant(m *models.Merchant) {
	if h == nil || m == nil {
		return
	}
	m.Avatar = media.ResolveURL(h.media, m.Avatar)
}

func resolveImageURLListJSON(h *Handlers, raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || h == nil {
		return raw
	}
	var arr []string
	if strings.HasPrefix(raw, "[") {
		if err := json.Unmarshal([]byte(raw), &arr); err != nil {
			return raw
		}
	} else {
		for _, p := range strings.Split(raw, ",") {
			p = strings.TrimSpace(p)
			if p != "" {
				arr = append(arr, p)
			}
		}
	}
	if len(arr) == 0 {
		return raw
	}
	out := make([]string, len(arr))
	changed := false
	for i, u := range arr {
		resolved := media.ResolveURL(h.media, u)
		out[i] = resolved
		if resolved != u {
			changed = true
		}
	}
	if !changed {
		return raw
	}
	b, err := json.Marshal(out)
	if err != nil {
		return raw
	}
	return string(b)
}
