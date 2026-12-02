//go:build windows

package pdf

// platformFlags is empty on Windows: Chrome starts unprivileged there.
func platformFlags() []string { return nil }
