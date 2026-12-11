package chrome

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestEnsureExplicit(t *testing.T) {
	ResetCache()
	dir := t.TempDir()
	bin := filepath.Join(dir, "chrome.exe")
	if err := os.WriteFile(bin, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := Ensure(context.Background(), ChromeEnsureOptions{Path: bin})
	if err != nil || got != bin {
		t.Fatal(err, got)
	}
}

func TestEnsureNoDownloadMissing(t *testing.T) {
	ResetCache()
	t.Setenv("GOOFISH_CHROME_PATH", "")
	t.Setenv("CHROME_PATH", "")
	_, err := Ensure(context.Background(), ChromeEnsureOptions{
		Path:         filepath.Join(t.TempDir(), "missing-chrome"),
		AutoDownload: false,
		CacheDir:     t.TempDir(),
	})
	if err == nil {
		t.Fatal("expected error for missing explicit path")
	}
}

