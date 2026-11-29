package preview

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRunFolder(t *testing.T) {
	t.Setenv("MD2X_CACHE_DIR", t.TempDir())
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "a.md"), "# Alpha\n\n[b](b.md)\n")
	writeTestFile(t, filepath.Join(root, "b.md"), "# Beta\n")
	writeTestFile(t, filepath.Join(root, "schema.dbml"), "Table users {\n  id integer [pk]\n}\n")
	writeTestFile(t, filepath.Join(root, "sub", "c.md"), "# Gamma\n")
	writeTestFile(t, filepath.Join(root, ".git", "ignored.md"), "# ignored\n")
	writeTestFile(t, filepath.Join(root, "notes.txt"), "not markdown\n")

	res, err := Run(root, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Kind != "folder" {
		t.Fatalf("kind = %q, want folder", res.Kind)
	}
	if len(res.Pages) != 4 {
		t.Fatalf("pages = %d, want 4", len(res.Pages))
	}
	if res.Opened {
		t.Fatal("opened = true with Open disabled")
	}
	for _, path := range []string{res.Output} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("missing output %s: %v", path, err)
		}
	}
	var aPage Page
	for _, p := range res.Pages {
		if p.Rel == "a.md" {
			aPage = p
		}
		if strings.HasPrefix(p.Rel, ".git") {
			t.Fatalf("walked into .git: %s", p.Rel)
		}
	}
	if aPage.Output == "" {
		t.Fatal("a.md was not rendered")
	}
	aHTML, err := os.ReadFile(aPage.Output)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(aHTML), `href="b.md.html"`) {
		t.Fatalf("relative .md link was not rewritten:\n%s", snippet(string(aHTML), "href=", 300))
	}
	index, err := os.ReadFile(res.Output)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"a.md.html", "schema.dbml.html", "sub/c.md.html"} {
		if !strings.Contains(string(index), want) {
			t.Fatalf("index does not link %s", want)
		}
	}
}

func TestRunSingleFile(t *testing.T) {
	t.Setenv("MD2X_CACHE_DIR", t.TempDir())
	root := t.TempDir()
	file := filepath.Join(root, "doc.md")
	writeTestFile(t, file, "# Doc\n\nhello\n")

	first, err := Run(file, Options{Title: "Custom"})
	if err != nil {
		t.Fatal(err)
	}
	if first.Kind != "file" || len(first.Pages) != 1 {
		t.Fatalf("unexpected result: kind=%q pages=%d", first.Kind, len(first.Pages))
	}
	if !strings.HasSuffix(first.Output, "doc.md.html") {
		t.Fatalf("output = %q, want doc.md.html", first.Output)
	}
	if first.Pages[0].Title != "Custom" {
		t.Fatalf("title = %q, want Custom", first.Pages[0].Title)
	}
	second, err := Run(file, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if first.Output != second.Output {
		t.Fatalf("preview path is not stable: %q vs %q", first.Output, second.Output)
	}
}

func TestRunFolderWithoutSupportedFiles(t *testing.T) {
	t.Setenv("MD2X_CACHE_DIR", t.TempDir())
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "notes.txt"), "nothing here\n")
	if _, err := Run(root, Options{}); err == nil {
		t.Fatal("expected an error for a folder without markdown/dbml files")
	}
}

func snippet(s, needle string, n int) string {
	i := strings.Index(s, needle)
	if i < 0 {
		if len(s) > n {
			return s[:n]
		}
		return s
	}
	end := i + n
	if end > len(s) {
		end = len(s)
	}
	return s[i:end]
}
