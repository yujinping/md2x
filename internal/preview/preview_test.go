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
	writeTestFile(t, filepath.Join(root, "README.md"), "# Home\n\n[a](a.md) [schema](schema.dbml) [c](sub/c.md)\n")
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
	if len(res.Pages) != 5 {
		t.Fatalf("pages = %d, want 5", len(res.Pages))
	}
	if res.Opened {
		t.Fatal("opened = true with Open disabled")
	}
	if filepath.Base(res.Output) != "index.html" {
		t.Fatalf("output = %q, want index.html", res.Output)
	}
	if _, err := os.Stat(res.Output); err != nil {
		t.Fatalf("missing output %s: %v", res.Output, err)
	}

	pages := map[string]Page{}
	for _, p := range res.Pages {
		pages[p.Rel] = p
		if strings.HasPrefix(p.Rel, ".git") {
			t.Fatalf("walked into .git: %s", p.Rel)
		}
	}
	home, ok := pages["README.md"]
	if !ok {
		t.Fatal("README.md was not rendered")
	}
	homeHTML, err := os.ReadFile(home.Output)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`href="a.md.html"`, `href="schema.dbml.html"`, `href="sub/c.md.html"`, "Home"} {
		if !strings.Contains(string(homeHTML), want) {
			t.Fatalf("README page does not contain %q:\n%s", want, snippet(string(homeHTML), "href=", 300))
		}
	}

	// The folder homepage is the README render.
	index, err := os.ReadFile(res.Output)
	if err != nil {
		t.Fatal(err)
	}
	if string(index) != string(homeHTML) {
		t.Fatal("index.html is not the README render")
	}

	aPage := pages["a.md"]
	aHTML, err := os.ReadFile(aPage.Output)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(aHTML), `href="b.md.html"`) {
		t.Fatalf("relative .md link was not rewritten:\n%s", snippet(string(aHTML), "href=", 300))
	}
}

func TestRunFolderBundle(t *testing.T) {
	t.Setenv("MD2X_CACHE_DIR", t.TempDir())
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "README.md"), "# Home\n\n[a](a.md)\n")
	writeTestFile(t, filepath.Join(root, "a.md"), "# Alpha\n")
	writeTestFile(t, filepath.Join(root, "sub", "b.md"), "# Beta\n")

	res, err := Run(root, Options{Bundle: true})
	if err != nil {
		t.Fatal(err)
	}
	if res.Kind != "bundle" {
		t.Fatalf("kind = %q, want bundle", res.Kind)
	}
	if res.Docs != 3 {
		t.Fatalf("docs = %d, want 3", res.Docs)
	}
	if len(res.Pages) != 0 {
		t.Fatalf("pages = %d, want none in bundle mode", len(res.Pages))
	}
	if filepath.Base(res.Output) != "index.html" {
		t.Fatalf("output = %q, want index.html", res.Output)
	}
	entries, err := os.ReadDir(res.Root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "index.html" {
		t.Fatalf("cache dir = %v, want only index.html", entries)
	}
	data, err := os.ReadFile(res.Output)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Alpha", "Beta", "doc-section"} {
		if !strings.Contains(string(data), want) {
			t.Fatalf("bundle missing %q", want)
		}
	}
}

func TestRunFolderWithoutReadmeUsesIndex(t *testing.T) {
	t.Setenv("MD2X_CACHE_DIR", t.TempDir())
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "a.md"), "# Alpha\n")
	writeTestFile(t, filepath.Join(root, "schema.dbml"), "Table users {\n  id integer [pk]\n}\n")
	writeTestFile(t, filepath.Join(root, "sub", "c.md"), "# Gamma\n")

	res, err := Run(root, Options{})
	if err != nil {
		t.Fatal(err)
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

func TestRunFolderLowercaseReadme(t *testing.T) {
	t.Setenv("MD2X_CACHE_DIR", t.TempDir())
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "readme.md"), "# Lower\n")
	writeTestFile(t, filepath.Join(root, "a.md"), "# Alpha\n")

	res, err := Run(root, Options{})
	if err != nil {
		t.Fatal(err)
	}
	index, err := os.ReadFile(res.Output)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(index), "Lower") {
		t.Fatal("lowercase readme.md did not become the folder homepage")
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

func TestRunFolderCatalogNavigation(t *testing.T) {
	t.Setenv("MD2X_CACHE_DIR", t.TempDir())
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "README.md"), "# Home\n\n## Start\n")
	writeTestFile(t, filepath.Join(root, "guide.md"), "# Guide\n")
	writeTestFile(t, filepath.Join(root, "sub", "deep.md"), "# Deep\n")

	res, err := Run(root, Options{Template: "catalog"})
	if err != nil {
		t.Fatal(err)
	}
	pages := map[string]Page{}
	for _, p := range res.Pages {
		pages[p.Rel] = p
	}
	read := func(rel string) string {
		t.Helper()
		p, ok := pages[rel]
		if !ok {
			t.Fatalf("%s was not rendered", rel)
		}
		data, err := os.ReadFile(p.Output)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}

	home := read("README.md")
	for _, want := range []string{
		`href="guide.md.html"`,
		`href="sub/deep.md.html"`,
		`aria-current="page" href="README.md.html"`,
	} {
		if !strings.Contains(home, want) {
			t.Errorf("README navigation missing %q", want)
		}
	}
	indexHTML, err := os.ReadFile(res.Output)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(indexHTML), `href="guide.md.html"`) {
		t.Error("homepage copy lost the injected file navigation")
	}
	if strings.Contains(home, "<!--md2x:doc-tree-->") {
		t.Error("doc-tree marker was not replaced")
	}
	deep := read("sub/deep.md")
	if !strings.Contains(deep, `href="../README.md.html"`) {
		t.Errorf("nested page cannot link back to the folder root")
	}
	if !strings.Contains(deep, `aria-current="page" href="deep.md.html"`) {
		t.Errorf("current nested page is not marked")
	}
}

func TestRunSingleFileCatalogHasNoFileNavigation(t *testing.T) {
	t.Setenv("MD2X_CACHE_DIR", t.TempDir())
	root := t.TempDir()
	file := filepath.Join(root, "solo.md")
	writeTestFile(t, file, "# Solo\n\n## One\n")

	res, err := Run(file, Options{Template: "catalog"})
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(res.Output)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "<!--md2x:doc-tree-->") {
		t.Error("single-file preview left the doc-tree marker behind")
	}
	if strings.Contains(string(data), `class="doc-link`) {
		t.Error("single-file preview should not render a file list")
	}
}

func TestRunFolderExclude(t *testing.T) {
	t.Setenv("MD2X_CACHE_DIR", t.TempDir())
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "README.md"), "# Home\n")
	writeTestFile(t, filepath.Join(root, "a.md"), "# Alpha\n")
	writeTestFile(t, filepath.Join(root, "drafts", "wip.md"), "# Draft\n")
	writeTestFile(t, filepath.Join(root, "sub", "b.md"), "# Beta\n")

	res, err := Run(root, Options{Bundle: true, Exclude: []string{"drafts/"}})
	if err != nil {
		t.Fatal(err)
	}
	if res.Kind != "bundle" || res.Docs != 3 {
		t.Fatalf("bundle kind/docs = %q/%d, want bundle/3", res.Kind, res.Docs)
	}
	data, err := os.ReadFile(res.Output)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "Draft") {
		t.Fatal("excluded drafts leaked into the bundle")
	}

	res, err = Run(root, Options{Exclude: []string{"drafts", "sub"}})
	if err != nil {
		t.Fatal(err)
	}
	if res.Kind != "folder" {
		t.Fatalf("kind = %q, want folder", res.Kind)
	}
	rels := []string{}
	for _, p := range res.Pages {
		rels = append(rels, p.Rel)
	}
	if len(rels) != 2 || rels[0] != "README.md" || rels[1] != "a.md" {
		t.Fatalf("pages = %v, want [README.md a.md]", rels)
	}
}
