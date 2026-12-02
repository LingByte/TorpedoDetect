// Copyright (c) 2026 lingbyte. All rights reserved.

package storage

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/LingByte/TorpedoDetect/pkg/common/logger"
	"go.uber.org/zap"
)

const (
	listingImagePrefix = "torpedo/listings"
	maxGalleryMirror   = 8
	mirrorHTTPTimeout  = 25 * time.Second
)

var mirrorClient = &http.Client{Timeout: mirrorHTTPTimeout}

// MirrorListingImages downloads remote listing images and re-uploads them to
// object storage. Returns stable (unsigned) CDN URLs suitable for DB persistence.
// Failures fall back to the original remote URL so scans are not blocked.
func MirrorListingImages(ctx context.Context, itemID, cover string, gallery []string) (string, []string) {
	if Store == nil || strings.TrimSpace(itemID) == "" {
		return cover, gallery
	}

	seen := map[string]struct{}{}
	var out []string

	mirrorOne := func(src string) string {
		src = strings.TrimSpace(src)
		if src == "" {
			return ""
		}
		if _, ok := seen[src]; ok {
			return ""
		}
		seen[src] = struct{}{}
		if OwnsURL(src) {
			// already on our CDN — keep stable form (strip query/signature)
			if key, ok := ObjectKey(src); ok {
				return PublicURL(key)
			}
			return src
		}
		stable, err := mirrorRemoteImage(ctx, itemID, src)
		if err != nil {
			if logger.Lg != nil {
				logger.Lg.Warn("listing image mirror failed",
					zap.String("itemId", itemID),
					zap.String("src", truncate(src, 120)),
					zap.Error(err),
				)
			}
			return src
		}
		return stable
	}

	newCover := mirrorOne(cover)
	if newCover != "" {
		out = append(out, newCover)
	}
	for _, g := range gallery {
		if len(out) >= maxGalleryMirror {
			break
		}
		u := mirrorOne(g)
		if u == "" {
			continue
		}
		// dedupe by mirrored URL too
		dup := false
		for _, e := range out {
			if e == u {
				dup = true
				break
			}
		}
		if !dup {
			out = append(out, u)
		}
	}
	if newCover == "" && len(out) > 0 {
		newCover = out[0]
	}
	return newCover, out
}

func mirrorRemoteImage(ctx context.Context, itemID, src string) (string, error) {
	src = normalizeImageURL(src)
	key := listingImageKey(itemID, src)

	if ok, err := Exists(key); err == nil && ok {
		return PublicURL(key), nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, src, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; TorpedoDetect/1.0)")
	req.Header.Set("Referer", "https://www.goofish.com/")

	resp, err := mirrorClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("download status %s", resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxMirrorBytes()))
	if err != nil {
		return "", err
	}
	if len(body) == 0 {
		return "", fmt.Errorf("empty image body")
	}
	if err := CheckFileSize(int64(len(body))); err != nil {
		return "", err
	}
	if err := Write(key, bytes.NewReader(body)); err != nil {
		return "", err
	}
	return PublicURL(key), nil
}

func maxMirrorBytes() int64 {
	if MaxFileSize > 0 {
		return MaxFileSize
	}
	return 10 * 1024 * 1024
}

// mirrorRemoteImage fixed below — rewrite Write to use bytes.
func listingImageKey(itemID, src string) string {
	sum := sha1.Sum([]byte(src))
	hash := hex.EncodeToString(sum[:])[:16]
	ext := imageExt(src)
	return path.Join(listingImagePrefix, sanitizeKeyPart(itemID), hash+ext)
}

func imageExt(src string) string {
	u := src
	if i := strings.IndexByte(u, '?'); i >= 0 {
		u = u[:i]
	}
	ext := strings.ToLower(path.Ext(u))
	switch ext {
	case ".jpg", ".jpeg", ".png", ".webp", ".gif", ".bmp", ".heic":
		return ext
	default:
		return ".jpg"
	}
}

func normalizeImageURL(src string) string {
	src = strings.TrimSpace(src)
	if strings.HasPrefix(src, "//") {
		return "https:" + src
	}
	return src
}

func sanitizeKeyPart(s string) string {
	s = strings.TrimSpace(s)
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	out := b.String()
	if out == "" {
		return "unknown"
	}
	return out
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
