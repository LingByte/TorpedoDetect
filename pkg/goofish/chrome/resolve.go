package chrome

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/LingByte/TorpedoDetect/pkg/goofish"
)

// Resolve finds a usable Chrome/Chromium binary without downloading.
// Order: explicit path → GOOFISH_CHROME_PATH → CHROME_PATH → common install paths.
// Prefer Ensure when auto-install is desired.
func Resolve(explicit string) (string, error) {
	if p := strings.TrimSpace(explicit); p != "" {
		if looksLikeBrowser(p) {
			return p, nil
		}
		return "", fmt.Errorf("%w: chrome path not usable: %s", goofish.ErrChromeRequired, p)
	}
	if p := strings.TrimSpace(os.Getenv("GOOFISH_CHROME_PATH")); p != "" && looksLikeBrowser(p) {
		return p, nil
	}
	if p := strings.TrimSpace(os.Getenv("CHROME_PATH")); p != "" && looksLikeBrowser(p) {
		return p, nil
	}
	for _, cand := range commonChromePaths() {
		if looksLikeBrowser(cand) {
			return cand, nil
		}
	}
	return "", fmt.Errorf("%w: set ChromePath / GOOFISH_CHROME_PATH or use Ensure(AutoDownload)", goofish.ErrChromeRequired)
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

func commonChromePaths() []string {
	switch runtime.GOOS {
	case "windows":
		var out []string
		for _, root := range []string{
			os.Getenv("ProgramFiles"),
			os.Getenv("ProgramFiles(x86)"),
			os.Getenv("LOCALAPPDATA"),
		} {
			if root == "" {
				continue
			}
			out = append(out,
				filepath.Join(root, "Google", "Chrome", "Application", "chrome.exe"),
				filepath.Join(root, "Chromium", "Application", "chrome.exe"),
				filepath.Join(root, "Microsoft", "Edge", "Application", "msedge.exe"),
			)
		}
		return out
	case "darwin":
		return []string{
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Chromium.app/Contents/MacOS/Chromium",
			"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
		}
	default:
		return []string{
			"/usr/bin/google-chrome",
			"/usr/bin/google-chrome-stable",
			"/usr/bin/chromium",
			"/usr/bin/chromium-browser",
			"/snap/bin/chromium",
		}
	}
}

