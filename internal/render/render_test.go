package render

import (
	"os"
	"strings"
	"testing"

	md2x "github.com/yujinping/md2x"
)

func TestMarkdownBaseline(t *testing.T) {
	path := "testdata/a.md"
	res, err := MarkdownFile(path, Options{Theme: "light", Diagram: "mermaid"})
	if err != nil {
		t.Fatalf("render baseline: %v", err)
	}
	html := string(res.HTML)
	if res.Title == "" {
		t.Fatal("empty title")
	}
	if !res.HasMermaid {
		t.Fatal("mermaid not detected")
	}
	if !strings.Contains(html, `<div class="mermaid">`) {
		t.Error("mermaid div missing")
	}
	if !strings.Contains(html, "data:image/png;base64,") {
		t.Error("local image was not inlined")
	}
	for _, ph := range []string{"{{BODY}}", "{{TITLE}}", "{{TOC}}", "{{VARS_CSS}}", "{{GITHUB_MD_CSS}}", "{{THEME_LOCK}}", "{{PRINT_TOC}}", "{{WIDTH_VARS}}", "{{HIGHLIGHT_JS}}", "{{ATOM_ONE_DARK_CSS}}"} {
		if strings.Contains(html, ph) {
			t.Errorf("unfilled template placeholder %s remains", ph)
		}
	}
	if !strings.Contains(html, `class="toc"`) && !strings.Contains(html, "toc") {
		t.Error("toc missing")
	}
	if len(html) < 3_000_000 {
		t.Errorf("mermaid runtime not inlined, output is %d bytes", len(html))
	}
	if path := os.Getenv("MD2X_DUMP"); path != "" {
		if err := os.WriteFile(path, res.HTML, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRewriteLinks(t *testing.T) {
	out := rewriteMarkdownLinks(`<a href="guide.md">g</a><a href="x/y.markdown#top">y</a><a href="dbml/schema.dbml">d</a><a href="./a.MD">m</a><a href="https://a/b.md">u</a><a href="#local">l</a><a href="keep.md.html">k</a>`)
	for _, want := range []string{`href="guide.md.html"`, `href="x/y.markdown.html#top"`, `href="dbml/schema.dbml.html"`, `href="./a.MD.html"`, `href="https://a/b.md"`, `href="#local"`, `href="keep.md.html"`} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in %s", want, out)
		}
	}
}

func TestTemplatesRender(t *testing.T) {
	for _, id := range []string{"sample", "docs", "catalog", "paper", "embed"} {
		tpl, err := LoadTemplate(id)
		if err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		res, err := Markdown([]byte("# Hi\n\nHello **world**.\n"), "x.md", Options{Template: id})
		if err != nil {
			t.Fatalf("%s render: %v", id, err)
		}
		if !strings.Contains(string(res.HTML), "<strong>world</strong>") {
			t.Errorf("%s: body missing", id)
		}
		for _, ph := range []string{"{{BODY}}", "{{TITLE}}", "{{TOC}}"} {
			if strings.Contains(string(res.HTML), ph) {
				t.Errorf("%s: placeholder %s left", id, ph)
			}
		}
		if tpl.Meta.Name == "" {
			t.Errorf("%s: empty template metadata", id)
		}
	}
}

func TestCatalogShowsRendererVersion(t *testing.T) {
	res, err := Markdown([]byte("# Hi\n\nHello **world**.\n"), "x.md", Options{Template: "catalog"})
	if err != nil {
		t.Fatalf("catalog render: %v", err)
	}
	html := string(res.HTML)
	if strings.Contains(html, "{{VERSION}}") {
		t.Error("unfilled template placeholder {{VERSION}} remains")
	}
	if !strings.Contains(html, "v"+md2x.Version) {
		t.Errorf("renderer version v%s missing from catalog", md2x.Version)
	}
}

func TestTemplateMissingBody(t *testing.T) {
	dir := t.TempDir()
	file := dir + "/template.html"
	if err := os.WriteFile(file, []byte("<html>no body</html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadTemplate(file); err == nil {
		t.Fatal("expected missing {{BODY}} error")
	}
}
