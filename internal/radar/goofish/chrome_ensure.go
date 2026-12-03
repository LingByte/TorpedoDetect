// Copyright (c) 2026 lingbyte. All rights reserved.

package goofish

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

const defaultChromeCacheDir = "data/browsers/chrome-for-testing"

// Default version-feed URLs (tried in order on timeout/failure).
var defaultVersionSources = []string{
	"https://googlechromelabs.github.io/chrome-for-testing/last-known-good-versions-with-downloads.json",
	"https://raw.githubusercontent.com/GoogleChromeLabs/chrome-for-testing/main/data/last-known-good-versions-with-downloads.json",
	"https://cdn.jsdelivr.net/gh/GoogleChromeLabs/chrome-for-testing@main/data/last-known-good-versions-with-downloads.json",
}

// ChromeEnsureOptions controls detection / auto-download of Chrome for Testing.
type ChromeEnsureOptions struct {
	// Path is an explicit browser binary; if set and valid, used as-is.
	Path string
	// CacheDir stores downloaded Chrome for Testing (default data/browsers/chrome-for-testing).
	CacheDir string
	// AutoDownload downloads Stable chrome when no usable binary is found.
	AutoDownload bool
	// HTTPClient optional; defaults per-attempt timeout client.
	HTTPClient *http.Client
	// VersionsURLs overrides version JSON feeds (tests / mirrors). Tried in order.
	VersionsURLs []string
	// ZipURLs overrides chrome zip mirrors (tests / pinned mirrors). Tried in order.
	// When empty, mirrors are derived from the Stable feed URL + CDN fallbacks.
	ZipURLs []string
	// AttemptTimeout overrides both version-feed and zip attempt budgets (tests).
	// Defaults: 30s for version JSON, 3m for zip downloads.
	AttemptTimeout time.Duration
}

var (
	chromeEnsureMu    sync.Mutex
	chromeEnsuredPath string
)

// EnsureChrome returns a usable Chrome/Chromium binary path.
// Order: explicit Path → env → cache → (optional) multi-mirror download.
// On total failure returns an error wrapping ErrChromeRequired when AutoDownload was requested.
func EnsureChrome(ctx context.Context, opt ChromeEnsureOptions) (string, error) {
	chromeEnsureMu.Lock()
	defer chromeEnsureMu.Unlock()

	if p := strings.TrimSpace(opt.Path); p != "" {
		if looksLikeBrowser(p) {
			chromeEnsuredPath = p
			return p, nil
		}
		return "", fmt.Errorf("%w: chrome path not executable: %s", ErrChromeRequired, p)
	}
	if p := strings.TrimSpace(os.Getenv("GOOFISH_CHROME_PATH")); p != "" && looksLikeBrowser(p) {
		chromeEnsuredPath = p
		return p, nil
	}
	if p := strings.TrimSpace(os.Getenv("CHROME_PATH")); p != "" && looksLikeBrowser(p) {
		chromeEnsuredPath = p
		return p, nil
	}
	if chromeEnsuredPath != "" && looksLikeBrowser(chromeEnsuredPath) {
		return chromeEnsuredPath, nil
	}

	cacheDir := opt.CacheDir
	if cacheDir == "" {
		cacheDir = defaultChromeCacheDir
	}
	if p, ok := findCachedChrome(cacheDir); ok {
		chromeEnsuredPath = p
		return p, nil
	}

	if !opt.AutoDownload {
		return "", fmt.Errorf("%w: no chrome binary found (set ChromePath / GOOFISH_CHROME_PATH or enable AutoDownloadChrome)", ErrChromeRequired)
	}

	p, err := downloadChromeForTesting(ctx, opt, cacheDir)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrChromeRequired, err)
	}
	chromeEnsuredPath = p
	return p, nil
}

// ResetChromeEnsureCache clears the process-local ensured path (tests).
func ResetChromeEnsureCache() {
	chromeEnsureMu.Lock()
	chromeEnsuredPath = ""
	chromeEnsureMu.Unlock()
}

func looksLikeBrowser(path string) bool {
	if path == "" {
		return false
	}
	st, err := os.Stat(path)
	if err != nil || st.IsDir() {
		return false
	}
	if runtime.GOOS != "windows" && st.Mode()&0o111 == 0 {
		return false
	}
	return true
}

func findCachedChrome(cacheDir string) (string, bool) {
	_, rel, err := chromePlatformPaths()
	if err != nil {
		return "", false
	}
	entries, err := os.ReadDir(cacheDir)
	if err != nil {
		return "", false
	}
	for i := len(entries) - 1; i >= 0; i-- {
		e := entries[i]
		if !e.IsDir() {
			continue
		}
		cand := filepath.Join(cacheDir, e.Name(), rel)
		if looksLikeBrowser(cand) {
			return cand, true
		}
	}
	flat := filepath.Join(cacheDir, rel)
	if looksLikeBrowser(flat) {
		return flat, true
	}
	return "", false
}

func chromePlatformPaths() (platform, binaryRel string, err error) {
	switch runtime.GOOS {
	case "darwin":
		if runtime.GOARCH == "arm64" {
			return "mac-arm64", filepath.Join("chrome-mac-arm64", "Google Chrome for Testing.app", "Contents", "MacOS", "Google Chrome for Testing"), nil
		}
		return "mac-x64", filepath.Join("chrome-mac-x64", "Google Chrome for Testing.app", "Contents", "MacOS", "Google Chrome for Testing"), nil
	case "linux":
		if runtime.GOARCH == "arm64" {
			return "linux-arm64", filepath.Join("chrome-linux-arm64", "chrome"), nil
		}
		return "linux64", filepath.Join("chrome-linux64", "chrome"), nil
	case "windows":
		if runtime.GOARCH == "386" {
			return "win32", filepath.Join("chrome-win32", "chrome.exe"), nil
		}
		return "win64", filepath.Join("chrome-win64", "chrome.exe"), nil
	default:
		return "", "", fmt.Errorf("unsupported OS %s/%s for chrome download", runtime.GOOS, runtime.GOARCH)
	}
}

type cftResponse struct {
	Channels map[string]struct {
		Version   string `json:"version"`
		Downloads struct {
			Chrome []struct {
				Platform string `json:"platform"`
				URL      string `json:"url"`
			} `json:"chrome"`
		} `json:"downloads"`
	} `json:"channels"`
}

func versionAttemptTimeout(opt ChromeEnsureOptions) time.Duration {
	if opt.AttemptTimeout > 0 {
		return opt.AttemptTimeout
	}
	return 30 * time.Second
}

func zipAttemptTimeout(opt ChromeEnsureOptions) time.Duration {
	if opt.AttemptTimeout > 0 {
		return opt.AttemptTimeout
	}
	// Chrome for Testing zip is large; allow slow links before rotating mirrors.
	return 3 * time.Minute
}

func httpClient(opt ChromeEnsureOptions) *http.Client {
	if opt.HTTPClient != nil {
		return opt.HTTPClient
	}
	// No client-level Timeout — each request is bounded by context.WithTimeout.
	return &http.Client{}
}

func versionSources(opt ChromeEnsureOptions) []string {
	if len(opt.VersionsURLs) > 0 {
		return opt.VersionsURLs
	}
	return append([]string(nil), defaultVersionSources...)
}

// zipMirrors builds candidate download URLs for a Chrome for Testing zip.
func zipMirrors(primary, version, platform string) []string {
	out := make([]string, 0, 6)
	seen := map[string]struct{}{}
	add := func(u string) {
		u = strings.TrimSpace(u)
		if u == "" {
			return
		}
		if _, ok := seen[u]; ok {
			return
		}
		seen[u] = struct{}{}
		out = append(out, u)
	}
	add(primary)
	// npmmirror binary CDN (common in CN networks)
	add(fmt.Sprintf("https://cdn.npmmirror.com/binaries/chrome-for-testing/%s/%s/chrome-%s.zip", version, platform, platform))
	// ghproxy fronting google storage / githubusercontent
	if strings.HasPrefix(primary, "https://") {
		add("https://mirror.ghproxy.com/" + primary)
		add("https://ghproxy.net/" + primary)
	}
	return out
}

func downloadChromeForTesting(ctx context.Context, opt ChromeEnsureOptions, cacheDir string) (string, error) {
	platform, rel, err := chromePlatformPaths()
	if err != nil {
		return "", err
	}
	client := httpClient(opt)
	metaTimeout := versionAttemptTimeout(opt)
	dlTimeout := zipAttemptTimeout(opt)

	var meta cftResponse
	var versionErrs []string
	fetched := false
	for _, versionsURL := range versionSources(opt) {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		attemptCtx, cancel := context.WithTimeout(ctx, metaTimeout)
		m, err := fetchCFTMeta(attemptCtx, client, versionsURL)
		cancel()
		if err != nil {
			versionErrs = append(versionErrs, fmt.Sprintf("%s: %v", versionsURL, err))
			continue
		}
		meta = m
		fetched = true
		break
	}
	if !fetched {
		return "", fmt.Errorf("all version feeds failed: %s", strings.Join(versionErrs, " | "))
	}

	ch, ok := meta.Channels["Stable"]
	if !ok {
		return "", errors.New("Stable channel missing from chrome-for-testing feed")
	}
	var primaryZip string
	for _, d := range ch.Downloads.Chrome {
		if d.Platform == platform {
			primaryZip = d.URL
			break
		}
	}
	if primaryZip == "" {
		return "", fmt.Errorf("no chrome download for platform %s", platform)
	}

	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return "", err
	}
	zipPath := filepath.Join(cacheDir, fmt.Sprintf("chrome-%s-%s.zip", ch.Version, platform))
	destDir := filepath.Join(cacheDir, ch.Version)

	zipURLs := opt.ZipURLs
	if len(zipURLs) == 0 {
		zipURLs = zipMirrors(primaryZip, ch.Version, platform)
	}

	var dlErrs []string
	downloaded := false
	for _, u := range zipURLs {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		attemptCtx, cancel := context.WithTimeout(ctx, dlTimeout)
		err := downloadFile(attemptCtx, client, u, zipPath)
		cancel()
		if err != nil {
			dlErrs = append(dlErrs, fmt.Sprintf("%s: %v", u, err))
			_ = os.Remove(zipPath)
			_ = os.Remove(zipPath + ".partial")
			continue
		}
		downloaded = true
		break
	}
	if !downloaded {
		return "", fmt.Errorf("all chrome zip mirrors failed: %s", strings.Join(dlErrs, " | "))
	}

	if err := unzip(zipPath, destDir); err != nil {
		_ = os.Remove(zipPath)
		return "", fmt.Errorf("unzip chrome: %v", err)
	}
	_ = os.Remove(zipPath)

	bin := filepath.Join(destDir, rel)
	_ = os.Chmod(bin, 0o755)
	if !looksLikeBrowser(bin) {
		_ = filepath.Walk(destDir, func(path string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() {
				return err
			}
			name := strings.ToLower(info.Name())
			if strings.Contains(name, "chrome") {
				_ = os.Chmod(path, 0o755)
			}
			return nil
		})
	}
	if !looksLikeBrowser(bin) {
		return "", fmt.Errorf("chrome binary missing after extract: %s", bin)
	}
	_ = exec.CommandContext(ctx, bin, "--version").Run()
	return bin, nil
}

func fetchCFTMeta(ctx context.Context, client *http.Client, versionsURL string) (cftResponse, error) {
	var meta cftResponse
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, versionsURL, nil)
	if err != nil {
		return meta, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return meta, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return meta, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(&meta); err != nil {
		return meta, err
	}
	return meta, nil
}

func downloadFile(ctx context.Context, client *http.Client, url, dest string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	tmp := dest + ".partial"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(f, resp.Body)
	closeErr := f.Close()
	if copyErr != nil {
		_ = os.Remove(tmp)
		return copyErr
	}
	if closeErr != nil {
		_ = os.Remove(tmp)
		return closeErr
	}
	return os.Rename(tmp, dest)
}

func unzip(zipPath, destDir string) error {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer r.Close()
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return err
	}
	for _, f := range r.File {
		target := filepath.Join(destDir, f.Name)
		cleanDest := filepath.Clean(destDir) + string(os.PathSeparator)
		if !strings.HasPrefix(filepath.Clean(target)+string(os.PathSeparator), cleanDest) &&
			filepath.Clean(target) != filepath.Clean(destDir) {
			return fmt.Errorf("illegal zip path: %s", f.Name)
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, f.Mode())
		if err != nil {
			rc.Close()
			return err
		}
		_, err = io.Copy(out, rc)
		rc.Close()
		closeErr := out.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}
