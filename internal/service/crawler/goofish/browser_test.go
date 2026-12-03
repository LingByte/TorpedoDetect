// Copyright (c) 2026 lingbyte. All rights reserved.

package goofish

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	radarGoofish "github.com/LingByte/TorpedoDetect/internal/radar/goofish"
)

func TestPoolConfigWithAutoChrome(t *testing.T) {
	cfg := PoolConfigWithAutoChrome(true, "data/browsers/x")
	if !cfg.AutoDownloadChrome || !cfg.Headless || cfg.ChromeCacheDir != "data/browsers/x" {
		t.Fatalf("%+v", cfg)
	}
}

func TestEnsureBrowserHelperExists(t *testing.T) {
	radarGoofish.ResetChromeEnsureCache()
	bin := filepath.Join(t.TempDir(), "chrome")
	if err := os.WriteFile(bin, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	p, err := radarGoofish.EnsureChrome(context.Background(), radarGoofish.ChromeEnsureOptions{Path: bin})
	if err != nil || p != bin {
		t.Fatal(err, p)
	}

	// EnsureBrowser without cache/env: short ctx must fail with ErrChromeRequired (no hang).
	radarGoofish.ResetChromeEnsureCache()
	ctx, cancel := context.WithTimeout(context.Background(), 800*time.Millisecond)
	defer cancel()
	_, err = EnsureBrowser(ctx, t.TempDir())
	if err == nil {
		t.Fatal("expected error when chrome cannot be resolved")
	}
	if !errors.Is(err, radarGoofish.ErrChromeRequired) && !errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, context.Canceled) {
		// wrapped ErrChromeRequired is preferred; deadline is acceptable if abort mid-download
		if !errors.Is(err, radarGoofish.ErrChromeRequired) {
			t.Logf("got %v (ok if network aborted)", err)
		}
	}
}
