// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package media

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

	"github.com/LingByte/TorpedoDetect/pkg/stores"
)

// Mirror downloads remote images and re-hosts them on object storage.
type Mirror struct {
	Store    stores.Store
	Client   *http.Client
	MaxBytes int64
	Enabled  bool
}

// NewMirror returns a Mirror; Enabled is true only when store is non-nil and flag is on.
func NewMirror(store stores.Store, enabled bool, maxBytes int64) *Mirror {
	if maxBytes <= 0 {
		maxBytes = 10 << 20
	}
	return &Mirror{
		Store:   store,
		Enabled: enabled && store != nil,
		MaxBytes: maxBytes,
		Client: &http.Client{
			Timeout: 45 * time.Second,
		},
	}
}

// PutRemote downloads srcURL and writes under key. Returns key on success.
// Skips download when the object already exists.
func (m *Mirror) PutRemote(ctx context.Context, srcURL, key string) (string, error) {
	if m == nil || !m.Enabled {
		return "", fmt.Errorf("mirror disabled")
	}
	srcURL = strings.TrimSpace(srcURL)
	if srcURL == "" || !strings.HasPrefix(srcURL, "http") {
		return "", fmt.Errorf("invalid src url")
	}
	if IsMirroredKey(srcURL) {
		return srcURL, nil
	}
	if key == "" {
		return "", fmt.Errorf("empty key")
	}
	if ok, err := m.Store.Exists(key); err == nil && ok {
		return key, nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srcURL, nil)
	if err != nil {
		return "", err
	}
	// 闲鱼 CDN 常拦空 UA / 无 Referer；用浏览器头提高拉图成功率。
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/122.0.0.0 Safari/537.36")
	req.Header.Set("Referer", "https://www.goofish.com/")
	req.Header.Set("Accept", "image/avif,image/webp,image/apng,image/*,*/*;q=0.8")
	resp, err := m.Client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("download status %d", resp.StatusCode)
	}
	limited := io.LimitReader(resp.Body, m.MaxBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return "", err
	}
	if int64(len(data)) > m.MaxBytes {
		return "", fmt.Errorf("image too large")
	}
	if err := m.Store.Write(key, bytes.NewReader(data)); err != nil {
		return "", err
	}
	return key, nil
}

// ListingCoverKey builds a stable object key for a listing cover.
func ListingCoverKey(itemID, srcURL string) string {
	ext := extFromURL(srcURL)
	if itemID == "" {
		sum := sha1.Sum([]byte(srcURL))
		return KeyPrefix + "listings/" + hex.EncodeToString(sum[:8]) + "/cover" + ext
	}
	return KeyPrefix + "listings/" + itemID + "/cover" + ext
}

// ListingGalleryKey builds a key for the n-th gallery image of a listing.
func ListingGalleryKey(itemID string, index int, srcURL string) string {
	ext := extFromURL(srcURL)
	id := itemID
	if id == "" {
		sum := sha1.Sum([]byte(srcURL))
		id = hex.EncodeToString(sum[:8])
	}
	return fmt.Sprintf("%slistings/%s/g/%d%s", KeyPrefix, id, index, ext)
}

// MerchantAvatarKey builds a stable object key for a merchant avatar.
func MerchantAvatarKey(sellerID, srcURL string) string {
	ext := extFromURL(srcURL)
	if sellerID == "" {
		sum := sha1.Sum([]byte(srcURL))
		return KeyPrefix + "merchants/" + hex.EncodeToString(sum[:8]) + "/avatar" + ext
	}
	return KeyPrefix + "merchants/" + sellerID + "/avatar" + ext
}

func extFromURL(u string) string {
	u = strings.Split(u, "?")[0]
	ext := strings.ToLower(path.Ext(u))
	switch ext {
	case ".jpg", ".jpeg", ".png", ".webp", ".gif", ".bmp":
		return ext
	default:
		return ".jpg"
	}
}
