package render

import (
	"strings"
	"testing"
)

func TestDocTreeHTML(t *testing.T) {
	items := []NavItem{
		{Href: "sub/c.md.html", Title: "Gamma", Path: "sub/c.md", Kind: "markdown"},
		{Href: "b.md.html", Title: "Beta & Co", Path: "b.md", Kind: "markdown"},
		{Href: "a.md.html", Title: "Alpha", Path: "a.md", Kind: "markdown"},
	}
	out := DocTreeHTML(items, "b.md.html")
	for _, want := range []string{
		`<div class="doc-group-label">根目录</div>`,
		`<div class="doc-group-label">sub</div>`,
		`href="a.md.html"`,
		`aria-current="page" href="b.md.html"`,
		`Beta &amp; Co`,
		`class="doc-link is-current"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, `href="sub/c.md.html" aria-current`) {
		t.Error("wrong page marked as current")
	}
	if got := DocTreeHTML(nil, ""); got != "" {
		t.Errorf("empty items should render nothing, got %q", got)
	}
}

func TestMarkdownDocTreeSlot(t *testing.T) {
	res, err := Markdown([]byte("# Title\n\n## Section\n"), "a.md", Options{
		Template:   "catalog",
		SourcePath: "docs/a.md",
		DocTree:    DocTreeMarker,
	})
	if err != nil {
		t.Fatal(err)
	}
	html := string(res.HTML)
	if !res.UsesDocTree {
		t.Fatal("catalog template should report a doc-tree slot")
	}
	for _, want := range []string{DocTreeMarker, "docs/a.md", `<nav class="files"`} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %q", want)
		}
	}
}
