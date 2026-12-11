package chrome

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveExplicit(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "chrome.exe")
	if err := os.WriteFile(bin, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := Resolve(bin)
	if err != nil || got != bin {
		t.Fatal(err, got)
	}
}

func TestResolveBadExplicit(t *testing.T) {
	_, err := Resolve(filepath.Join(t.TempDir(), "missing"))
	if err == nil {
		t.Fatal("expected error")
	}
}

