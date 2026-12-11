package session

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

func clearProfileLocks(dir string) {
	for _, name := range []string{
		"SingletonLock", "SingletonSocket", "SingletonCookie",
		"DevToolsActivePort", "lockfile",
	} {
		_ = os.Remove(filepath.Join(dir, name))
	}
}

// releaseProfile clears lock files and kills orphaned Chrome processes
// that still hold this user-data-dir (common after crashed clawer runs).
func releaseProfile(dir string) {
	clearProfileLocks(dir)
	killChromeUsingProfile(dir)
	time.Sleep(400 * time.Millisecond)
	clearProfileLocks(dir)
}

func killChromeUsingProfile(dir string) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		abs = dir
	}
	switch runtime.GOOS {
	case "windows":
		// PowerShell -like treats \ as literal; do not double-escape path separators.
		patSlash := strings.ReplaceAll(abs, `\`, `/`)
		ps := fmt.Sprintf(
			`Get-CimInstance Win32_Process -Filter "Name='chrome.exe'" | Where-Object { $_.CommandLine -like '*%s*' -or $_.CommandLine -like '*%s*' } | ForEach-Object { Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue }`,
			escapePS(abs), escapePS(patSlash),
		)
		_ = exec.Command("powershell", "-NoProfile", "-Command", ps).Run()
	default:
		_ = exec.Command("pkill", "-f", abs).Run()
	}
}

func escapePS(s string) string {
	return strings.ReplaceAll(s, "'", "''")
}
