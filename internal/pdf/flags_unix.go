//go:build !windows

package pdf

import (
	"os"
	"runtime"
)

// platformFlags adapts the browser to container and root environments, where
// Chrome refuses to start with its sandbox enabled.
func platformFlags() []string {
	var flags []string
	if runtime.GOOS == "linux" {
		flags = append(flags, "--disable-dev-shm-usage")
	}
	if os.Geteuid() == 0 {
		flags = append(flags, "--no-sandbox")
	}
	return flags
}
