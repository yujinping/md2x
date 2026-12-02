package render

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeAggregateFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestAggregateBundle(t *testing.T) {
	root := t.TempDir()
	writeAggregateFile(t, filepath.Join(root, "README.md"), "# 首页\n\n- [设计](a.md)\n- [深层](sub/c.md#detail)\n- [库表](schema.dbml)\n")
	writeAggregateFile(t, filepath.Join(root, "a.md"), "# A 文档\n\n## 第一节\n\n见 [首页](README.md)。\n")
	writeAggregateFile(t, filepath.Join(root, "sub", "c.md"), "# C 文档\n\n## Detail\n\n[回首页](../README.md)\n")
	writeAggregateFile(t, filepath.Join(root, "schema.dbml"), `Project demo {
  database_type: "PostgreSQL"
}
Table users {
  id integer [pk]
  name varchar [note: "用户名"]
}
`)

	res, err := Aggregate(root, AggregateOptions{Template: "catalog"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Docs != 4 {
		t.Fatalf("docs = %d, want 4", res.Docs)
	}
	html := string(res.HTML)
	for _, want := range []string{
		`<section class="doc-section" id="doc-0"`,
		`id="doc-1-heading"`,
		`id="doc-3-detail"`,
		`href="#doc-1"`,
		`href="#doc-3-detail"`,
		`href="#doc-0"`,
		`data-doc="doc-1"`,
		`class="is-aggregate"`,
		`用户名`,
		`varchar`,
		`aria-label="文档导航"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("bundle missing %q", want)
		}
	}
	for _, unwanted := range []string{`href="a.md"`, `href="sub/c.md"`, DocTreeMarker} {
		if strings.Contains(html, unwanted) {
			t.Errorf("bundle still contains %q", unwanted)
		}
	}
	if len(res.Warnings) != 0 {
		t.Fatalf("warnings = %v", res.Warnings)
	}
}

func TestAggregateRejectsFileAndEmptyFolder(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "a.md")
	writeAggregateFile(t, file, "# A\n")
	if _, err := Aggregate(file, AggregateOptions{}); err == nil {
		t.Fatal("expected an error for a file input")
	}
	empty := t.TempDir()
	if _, err := Aggregate(empty, AggregateOptions{}); err == nil {
		t.Fatal("expected an error for a folder without documents")
	}
}

func TestAggregateOrderPutsReadmeFirst(t *testing.T) {
	root := t.TempDir()
	writeAggregateFile(t, filepath.Join(root, "b.md"), "# B\n")
	writeAggregateFile(t, filepath.Join(root, "README.md"), "# Home\n")
	writeAggregateFile(t, filepath.Join(root, "a.md"), "# A\n")

	res, err := Aggregate(root, AggregateOptions{Template: "catalog"})
	if err != nil {
		t.Fatal(err)
	}
	html := string(res.HTML)
	home := strings.Index(html, `<span class="doc-title">Home</span>`)
	a := strings.Index(html, `<span class="doc-title">A</span>`)
	b := strings.Index(html, `<span class="doc-title">B</span>`)
	if home < 0 || a < 0 || b < 0 || !(home < a && a < b) {
		t.Fatalf("unexpected document order: home=%d a=%d b=%d", home, a, b)
	}
}

func TestAggregateNumberedOrderAfterReadme(t *testing.T) {
	root := t.TempDir()
	writeAggregateFile(t, filepath.Join(root, "README.md"), "# Home\n")
	writeAggregateFile(t, filepath.Join(root, "01-a.md"), "# First\n")
	writeAggregateFile(t, filepath.Join(root, "02-b.md"), "# Second\n")

	res, err := Aggregate(root, AggregateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	html := string(res.HTML)
	first := strings.Index(html, `<h1 class="doc-banner-title">First</h1>`)
	second := strings.Index(html, `<h1 class="doc-banner-title">Second</h1>`)
	if first < 0 || second < 0 || first > second {
		t.Fatalf("numbered documents out of order: first=%d second=%d", first, second)
	}
	if !strings.Contains(html, `id="doc-1"`) || !strings.Contains(html, `id="doc-2"`) {
		t.Fatal("section ids missing")
	}
}

func TestAggregateExclude(t *testing.T) {
	root := t.TempDir()
	writeAggregateFile(t, filepath.Join(root, "README.md"), "# 首页\n")
	writeAggregateFile(t, filepath.Join(root, "a.md"), "# A\n")
	writeAggregateFile(t, filepath.Join(root, "CHANGELOG.md"), "# 变更\n")
	writeAggregateFile(t, filepath.Join(root, "drafts", "wip.md"), "# 草稿\n")
	writeAggregateFile(t, filepath.Join(root, "sub", "b.md"), "# B\n")
	writeAggregateFile(t, filepath.Join(root, "sub", "schema.dbml"), "Table users {\n  id integer [pk]\n}\n")

	res, err := Aggregate(root, AggregateOptions{
		Template: "catalog",
		Exclude:  []string{"drafts/", "CHANGELOG.md", "*.dbml"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Docs != 3 {
		t.Fatalf("docs = %d, want 3", res.Docs)
	}
	html := string(res.HTML)
	for _, unwanted := range []string{"变更", "草稿", "schema.dbml"} {
		if strings.Contains(html, unwanted) {
			t.Errorf("excluded content %q leaked into the bundle", unwanted)
		}
	}
	for _, want := range []string{"首页", "A", "B"} {
		if !strings.Contains(html, want) {
			t.Errorf("bundle missing %q", want)
		}
	}
}

// The bundle's tab title has to follow the document being read. The behaviour is
// browser-side, so this only pins the wiring: the template title, the banner
// class the script reads, the separator, and the print/PDF guard. Actual
// switching was verified in Chrome (screen media: scroll/click/hash; print
// media: title stays the bundle name).
func TestBundleTitleTracksCurrentDoc(t *testing.T) {
	root := t.TempDir()
	writeAggregateFile(t, filepath.Join(root, "README.md"), "# 概览\n")
	writeAggregateFile(t, filepath.Join(root, "a.md"), "# A 文档\n")

	res, err := Aggregate(root, AggregateOptions{Template: "catalog", Title: "演示合集"})
	if err != nil {
		t.Fatal(err)
	}
	html := string(res.HTML)
	for _, want := range []string{
		`<title>演示合集</title>`,
		`<h1 class="doc-banner-title">概览</h1>`,
		`<h1 class="doc-banner-title">A 文档</h1>`,
		`querySelector('.doc-banner-title')`,
		`docTitle + ' · ' + baseTitle`,
		`document.title = next`,
		`matchMedia('print')`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("bundle missing %q", want)
		}
	}
}

func TestAggregateTitleDefaultsToFolderName(t *testing.T) {
	root := t.TempDir()
	writeAggregateFile(t, filepath.Join(root, "README.md"), "# 概览\n")

	res, err := Aggregate(root, AggregateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Base(root)
	if res.Title != want {
		t.Fatalf("title = %q, want folder name %q", res.Title, want)
	}
	if !strings.Contains(string(res.HTML), `<title>`+want+`</title>`) {
		t.Fatalf("bundle <title> is not the folder name")
	}
}
