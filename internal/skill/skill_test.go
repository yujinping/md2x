package skill

import (
	"strings"
	"testing"
)

const sample = `---
name: md2x
description: render markdown
---

# Body
`

func TestWithVersionAddsMetadata(t *testing.T) {
	got := string(WithVersion([]byte(sample), "1.7.6"))
	want := "---\nname: md2x\ndescription: render markdown\nmetadata:\n  version: \"1.7.6\"\n---\n\n# Body\n"
	if got != want {
		t.Fatalf("WithVersion mismatch:\n got %q\nwant %q", got, want)
	}
	if v := VersionOf([]byte(got)); v != "1.7.6" {
		t.Fatalf("VersionOf = %q, want 1.7.6", v)
	}
}

func TestWithVersionReplacesExisting(t *testing.T) {
	in := "---\nname: md2x\nmetadata:\n  version: \"1.7.2\"\n  other: keep\n---\nbody\n"
	got := string(WithVersion([]byte(in), "1.7.6"))
	if strings.Count(got, "version:") != 1 {
		t.Fatalf("expected exactly one version line, got:\n%s", got)
	}
	if !strings.Contains(got, "version: \"1.7.6\"") || !strings.Contains(got, "other: keep") {
		t.Fatalf("unexpected result:\n%s", got)
	}
	if v := VersionOf([]byte(got)); v != "1.7.6" {
		t.Fatalf("VersionOf = %q", v)
	}
}

func TestWithVersionWithoutFrontmatter(t *testing.T) {
	in := []byte("# no frontmatter\n")
	if got := string(WithVersion(in, "1.0.0")); got != string(in) {
		t.Fatalf("WithVersion changed a file without frontmatter: %q", got)
	}
	if v := VersionOf(in); v != "" {
		t.Fatalf("VersionOf = %q, want empty", v)
	}
}

func TestCompare(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"1.7.6", "1.7.6", 0},
		{"1.7.10", "1.7.9", 1},
		{"v1.7.6", "1.7.5", 1},
		{"1.7.2", "1.7.6", -1},
		{"1.8", "1.7.99", 1},
		{"1.7.6", "1.7.6-rc1", 0},
	}
	for _, c := range cases {
		if got := Compare(c.a, c.b); got != c.want {
			t.Errorf("Compare(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}
