// Copyright (c) 2026 lingbyte. All rights reserved.

package goofish

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"
	"time"
)

func TestLooksLikeBrowserAndPlatform(t *testing.T) {
	ResetChromeEnsureCache()
	dir := t.TempDir()
	bin := filepath.Join(dir, "chrome")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if !looksLikeBrowser(bin) {
		t.Fatal("expected executable")
	}
	if looksLikeBrowser(filepath.Join(dir, "missing")) {
		t.Fatal()
	}
	_, rel, err := chromePlatformPaths()
	if err != nil || rel == "" {
		t.Fatal(err, rel)
	}
}

func TestEnsureChromeExplicitAndCache(t *testing.T) {
	ResetChromeEnsureCache()
	dir := t.TempDir()
	bin := filepath.Join(dir, "chrome-bin")
	if err := os.WriteFile(bin, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	p, err := EnsureChrome(context.Background(), ChromeEnsureOptions{Path: bin})
	if err != nil || p != bin {
		t.Fatal(err, p)
	}

	ResetChromeEnsureCache()
	platform, rel, err := chromePlatformPaths()
	if err != nil {
		t.Fatal(err)
	}
	_ = platform
	cache := t.TempDir()
	verDir := filepath.Join(cache, "1.0.0")
	full := filepath.Join(verDir, rel)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := EnsureChrome(context.Background(), ChromeEnsureOptions{CacheDir: cache, AutoDownload: false})
	if err != nil || got != full {
		t.Fatal(err, got)
	}
}

func TestEnsureChromeAutoDownload(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("zip layout test focuses on unix paths")
	}
	ResetChromeEnsureCache()
	platform, rel, err := chromePlatformPaths()
	if err != nil {
		t.Fatal(err)
	}

	zipDir := t.TempDir()
	zipPath := filepath.Join(zipDir, "chrome.zip")
	if err := writeTestChromeZip(zipPath, rel); err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/versions.json", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"channels": map[string]any{
				"Stable": map[string]any{
					"version": "9.9.9",
					"downloads": map[string]any{
						"chrome": []map[string]string{
							{"platform": platform, "url": "http://" + r.Host + "/chrome.zip"},
						},
					},
				},
			},
		})
	})
	mux.HandleFunc("/chrome.zip", func(w http.ResponseWriter, r *http.Request) {
		b, _ := os.ReadFile(zipPath)
		_, _ = w.Write(b)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	cache := t.TempDir()
	got, err := EnsureChrome(context.Background(), ChromeEnsureOptions{
		CacheDir:     cache,
		AutoDownload: true,
		HTTPClient:   srv.Client(),
		VersionsURLs: []string{srv.URL + "/versions.json"},
		ZipURLs:      []string{srv.URL + "/chrome.zip"},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(cache, "9.9.9", rel)
	if got != want {
		t.Fatalf("got %s want %s", got, want)
	}
	if !looksLikeBrowser(got) {
		t.Fatal("not executable")
	}
}

func TestEnsureChromeFailoverSources(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("zip layout test focuses on unix paths")
	}
	ResetChromeEnsureCache()
	platform, rel, err := chromePlatformPaths()
	if err != nil {
		t.Fatal(err)
	}

	zipDir := t.TempDir()
	zipPath := filepath.Join(zipDir, "chrome.zip")
	if err := writeTestChromeZip(zipPath, rel); err != nil {
		t.Fatal(err)
	}

	var versionHits, zipHits atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/versions-bad.json", func(w http.ResponseWriter, r *http.Request) {
		versionHits.Add(1)
		http.Error(w, "down", http.StatusGatewayTimeout)
	})
	mux.HandleFunc("/versions-ok.json", func(w http.ResponseWriter, r *http.Request) {
		versionHits.Add(1)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"channels": map[string]any{
				"Stable": map[string]any{
					"version": "8.8.8",
					"downloads": map[string]any{
						"chrome": []map[string]string{
							{"platform": platform, "url": "http://" + r.Host + "/zip-primary.zip"},
						},
					},
				},
			},
		})
	})
	mux.HandleFunc("/zip-bad.zip", func(w http.ResponseWriter, r *http.Request) {
		zipHits.Add(1)
		http.Error(w, "fail", http.StatusBadGateway)
	})
	mux.HandleFunc("/zip-ok.zip", func(w http.ResponseWriter, r *http.Request) {
		zipHits.Add(1)
		b, _ := os.ReadFile(zipPath)
		_, _ = w.Write(b)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	cache := t.TempDir()
	got, err := EnsureChrome(context.Background(), ChromeEnsureOptions{
		CacheDir:       cache,
		AutoDownload:   true,
		HTTPClient:     srv.Client(),
		AttemptTimeout: 2 * time.Second,
		VersionsURLs: []string{
			srv.URL + "/versions-bad.json",
			srv.URL + "/versions-ok.json",
		},
		ZipURLs: []string{
			srv.URL + "/zip-bad.zip",
			srv.URL + "/zip-ok.zip",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(cache, "8.8.8", rel)
	if got != want {
		t.Fatalf("got %s want %s", got, want)
	}
	if versionHits.Load() < 2 {
		t.Fatalf("expected version feed failover, hits=%d", versionHits.Load())
	}
	if zipHits.Load() < 2 {
		t.Fatalf("expected zip mirror failover, hits=%d", zipHits.Load())
	}
}

func TestEnsureChromeAllSourcesFail(t *testing.T) {
	ResetChromeEnsureCache()
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "down", http.StatusServiceUnavailable)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	_, err := EnsureChrome(context.Background(), ChromeEnsureOptions{
		CacheDir:       t.TempDir(),
		AutoDownload:   true,
		HTTPClient:     srv.Client(),
		AttemptTimeout: time.Second,
		VersionsURLs:   []string{srv.URL + "/a", srv.URL + "/b"},
	})
	if err == nil {
		t.Fatal("want error")
	}
	if !errors.Is(err, ErrChromeRequired) {
		t.Fatalf("want ErrChromeRequired, got %v", err)
	}
}

func writeTestChromeZip(zipPath, rel string) error {
	f, err := os.Create(zipPath)
	if err != nil {
		return err
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	w, err := zw.Create(filepath.ToSlash(rel))
	if err != nil {
		return err
	}
	if _, err := w.Write([]byte("fake-chrome")); err != nil {
		return err
	}
	return zw.Close()
}

func TestEnsureChromeNoDownloadFails(t *testing.T) {
	ResetChromeEnsureCache()
	_, err := EnsureChrome(context.Background(), ChromeEnsureOptions{
		CacheDir: t.TempDir(), AutoDownload: false,
	})
	if err == nil {
		t.Fatal("want error")
	}
	if !errors.Is(err, ErrChromeRequired) {
		t.Fatalf("want ErrChromeRequired, got %v", err)
	}
}

func TestZipMirrorsOrder(t *testing.T) {
	urls := zipMirrors("https://storage.googleapis.com/chrome-for-testing-public/1.0/linux64/chrome-linux64.zip", "1.0", "linux64")
	if len(urls) < 2 {
		t.Fatalf("expected mirrors, got %v", urls)
	}
	if urls[0] != "https://storage.googleapis.com/chrome-for-testing-public/1.0/linux64/chrome-linux64.zip" {
		t.Fatalf("primary first: %v", urls[0])
	}
}
