package render

import (
	"path"
	"strings"
)

// NormalizeExcludes cleans up --exclude values: surrounding space, leading
// "./" and trailing "/" are dropped so "drafts/" and "drafts" behave alike.
// Empty values are ignored and duplicates collapse.
func NormalizeExcludes(patterns []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(patterns))
	for _, raw := range patterns {
		pattern := strings.TrimSpace(strings.ReplaceAll(raw, "\\", "/"))
		pattern = strings.TrimPrefix(pattern, "./")
		pattern = strings.TrimLeft(pattern, "/")
		pattern = strings.TrimRight(pattern, "/")
		if pattern == "" || pattern == "." || seen[pattern] {
			continue
		}
		seen[pattern] = true
		out = append(out, pattern)
	}
	return out
}

// Excluded reports whether the root-relative path rel (forward slashes, no
// leading slash) matches one of the normalized --exclude patterns.
//
// A pattern matches the whole relative path ("sub/a.md"), a directory and its
// subtree ("drafts" or "drafts/"), or, when it has no slash, the base name at
// any depth ("CHANGELOG.md", "*.dbml").
func Excluded(rel string, patterns []string) bool {
	if len(patterns) == 0 {
		return false
	}
	rel = strings.TrimPrefix(path.Clean(strings.ReplaceAll(rel, "\\", "/")), "./")
	if rel == "" || rel == "." {
		return false
	}
	base := path.Base(rel)
	for _, pattern := range patterns {
		if rel == pattern || strings.HasPrefix(rel, pattern+"/") {
			return true
		}
		if ok, err := path.Match(pattern, rel); err == nil && ok {
			return true
		}
		// A pattern without a slash matches any path segment, so "CHANGELOG.md"
		// or "drafts" also catches nested occurrences.
		if !strings.Contains(pattern, "/") {
			if ok, err := path.Match(pattern, base); err == nil && ok {
				return true
			}
			for _, segment := range strings.Split(rel, "/") {
				if ok, err := path.Match(pattern, segment); err == nil && ok {
					return true
				}
			}
		}
	}
	return false
}
