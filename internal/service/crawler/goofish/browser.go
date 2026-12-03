// Copyright (c) 2026 lingbyte. All rights reserved.

package goofish

import (
	"context"

	radarGoofish "github.com/LingByte/TorpedoDetect/internal/radar/goofish"
)

// EnsureBrowser detects a Chrome binary or auto-downloads Chrome for Testing
// into cacheDir (default data/browsers/chrome-for-testing).
// On timeout/failure it rotates version feeds and zip mirrors; if all fail
// it returns an error wrapping radarGoofish.ErrChromeRequired.
func EnsureBrowser(ctx context.Context, cacheDir string) (string, error) {
	return radarGoofish.EnsureChrome(ctx, radarGoofish.ChromeEnsureOptions{
		CacheDir:     cacheDir,
		AutoDownload: true,
	})
}

// PoolConfigWithAutoChrome returns radar pool config that auto-downloads Chrome when missing.
// NewPool will hard-fail with ErrChromeRequired if no binary can be resolved.
func PoolConfigWithAutoChrome(headless bool, cacheDir string) radarGoofish.PoolConfig {
	return radarGoofish.PoolConfig{
		Headless:           headless,
		AutoDownloadChrome: true,
		ChromeCacheDir:     cacheDir,
	}
}
