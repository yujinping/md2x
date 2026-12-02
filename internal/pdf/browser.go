// Package pdf prints md2x HTML to PDF through a locally installed
// Chromium-based browser.
//
// The browser is the renderer: md2x generates the same self-contained HTML it
// ships for readers, and this package drives that HTML through the DevTools
// protocol so the PDF keeps the HTML layout, the coloured emoji, the in-page
// TOC links, a heading-based document outline, and a tagged (accessible) PDF.
//
// There is intentionally no fallback path. Safari and Firefox expose no
// automatable print-to-PDF entry point, so a platform without Chrome, Edge,
// Brave or Chromium reports an error instead of degrading.
package pdf

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// EnvBrowser overrides browser discovery, mirroring the --chrome flag.
const EnvBrowser = "MD2X_CHROME"

// ErrNoBrowser reports that no automatable Chromium build was found.
var ErrNoBrowser = errors.New("no Chromium-based browser found")

// FindBrowser returns the browser to drive. An explicit path (flag or
// MD2X_CHROME) is used as-is and must exist; otherwise the platform's usual
// install locations are probed, then PATH.
func FindBrowser(explicit string) (string, error) {
	if strings.TrimSpace(explicit) == "" {
		explicit = strings.TrimSpace(os.Getenv(EnvBrowser))
	}
	if explicit != "" {
		abs, err := filepath.Abs(explicit)
		if err != nil {
			return "", fmt.Errorf("resolve browser %q: %w", explicit, err)
		}
		info, err := os.Stat(abs)
		if err != nil {
			return "", fmt.Errorf("browser not found at %s: %w", abs, err)
		}
		if info.IsDir() {
			return "", fmt.Errorf("browser path %s is a directory, want the executable", abs)
		}
		return abs, nil
	}
	for _, candidate := range candidates() {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate, nil
		}
	}
	for _, name := range pathNames() {
		if resolved, err := exec.LookPath(name); err == nil {
			return resolved, nil
		}
	}
	return "", fmt.Errorf(`%w: install Google Chrome, Microsoft Edge, Brave or Chromium, or pass --chrome <path> (Safari and Firefox cannot print PDF unattended)`, ErrNoBrowser)
}

func candidates() []string {
	switch runtime.GOOS {
	case "darwin":
		apps := []string{
			"Google Chrome.app/Contents/MacOS/Google Chrome",
			"Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
			"Brave Browser.app/Contents/MacOS/Brave Browser",
			"Chromium.app/Contents/MacOS/Chromium",
			"Google Chrome Canary.app/Contents/MacOS/Google Chrome Canary",
		}
		dirs := []string{"/Applications"}
		if home, err := os.UserHomeDir(); err == nil {
			dirs = append(dirs, filepath.Join(home, "Applications"))
		}
		out := make([]string, 0, len(apps)*len(dirs))
		for _, dir := range dirs {
			for _, app := range apps {
				out = append(out, filepath.Join(dir, app))
			}
		}
		return out
	case "windows":
		var out []string
		for _, env := range []string{"ProgramFiles", "ProgramFiles(x86)", "LocalAppData"} {
			base := os.Getenv(env)
			if base == "" {
				continue
			}
			out = append(out,
				filepath.Join(base, `Google\Chrome\Application\chrome.exe`),
				filepath.Join(base, `Microsoft\Edge\Application\msedge.exe`),
				filepath.Join(base, `BraveSoftware\Brave-Browser\Application\brave.exe`),
			)
		}
		return out
	default:
		return []string{
			"/usr/bin/google-chrome",
			"/usr/bin/google-chrome-stable",
			"/usr/bin/chromium",
			"/usr/bin/chromium-browser",
			"/usr/bin/microsoft-edge",
			"/usr/bin/microsoft-edge-stable",
			"/usr/bin/brave-browser",
			"/snap/bin/chromium",
		}
	}
}

func pathNames() []string {
	switch runtime.GOOS {
	case "windows":
		return []string{"chrome.exe", "msedge.exe", "brave.exe"}
	case "darwin":
		return []string{"google-chrome", "chromium", "brave-browser", "microsoft-edge"}
	default:
		return []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "microsoft-edge", "brave-browser"}
	}
}
