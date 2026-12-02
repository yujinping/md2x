// Package skill manipulates the md2x skill's YAML frontmatter so an installed
// copy can carry the md2x version that produced it.
package skill

import (
	"strconv"
	"strings"
)

// WithVersion returns data with metadata.version set to version in the
// frontmatter, adding the metadata block when it is missing. A file without
// frontmatter is returned unchanged.
func WithVersion(data []byte, version string) []byte {
	lines := strings.Split(string(data), "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return data
	}
	end := -1
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			end = i
			break
		}
	}
	if end < 0 {
		return data
	}
	versionLine := "  version: " + quote(version)

	meta := -1
	for i := 1; i < end; i++ {
		if strings.TrimSpace(lines[i]) == "metadata:" {
			meta = i
			break
		}
	}
	if meta < 0 {
		block := []string{"metadata:", versionLine}
		lines = append(lines[:end], append(block, lines[end:]...)...)
		return []byte(strings.Join(lines, "\n"))
	}

	// Replace an existing version right under metadata:, otherwise insert one.
	if meta+1 < end && strings.HasPrefix(strings.TrimSpace(lines[meta+1]), "version:") {
		lines[meta+1] = versionLine
		return []byte(strings.Join(lines, "\n"))
	}
	lines = append(lines[:meta+1], append([]string{versionLine}, lines[meta+1:]...)...)
	return []byte(strings.Join(lines, "\n"))
}

// VersionOf reads metadata.version from the frontmatter. It also accepts a
// top-level version: line so hand-edited copies keep working. An empty string
// means the file predates the versioned install (or had no frontmatter).
func VersionOf(data []byte) string {
	lines := strings.Split(string(data), "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return ""
	}
	for i := 1; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		if trimmed == "---" {
			return ""
		}
		if strings.HasPrefix(trimmed, "version:") {
			value := strings.TrimSpace(strings.TrimPrefix(trimmed, "version:"))
			return strings.Trim(value, `"'`)
		}
	}
	return ""
}

// Compare orders two dotted versions ("1.7.10" > "1.7.9"). A leading "v" and
// trailing pre-release suffixes are ignored; non-numeric segments fall back to
// string order. Returns -1, 0 or 1.
func Compare(a, b string) int {
	as := versionParts(a)
	bs := versionParts(b)
	for i := 0; i < len(as) || i < len(bs); i++ {
		var ap, bp string
		if i < len(as) {
			ap = as[i]
		}
		if i < len(bs) {
			bp = bs[i]
		}
		an, aErr := strconv.Atoi(ap)
		bn, bErr := strconv.Atoi(bp)
		switch {
		case aErr == nil && bErr == nil:
			if an != bn {
				if an < bn {
					return -1
				}
				return 1
			}
		case ap != bp:
			return strings.Compare(ap, bp)
		}
	}
	return 0
}

func versionParts(v string) []string {
	v = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(v), "v"))
	if cut := strings.IndexAny(v, "-+"); cut >= 0 {
		v = v[:cut]
	}
	if v == "" {
		return nil
	}
	return strings.Split(v, ".")
}

func quote(v string) string {
	return `"` + strings.ReplaceAll(v, `"`, "") + `"`
}
