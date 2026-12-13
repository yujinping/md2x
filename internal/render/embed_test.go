package render

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEmbedContract(t *testing.T) {
	src := []byte("# Title\n\nText with [guide](guide.md) and [site](https://example.com) and [top](#title).\n")
	res, err := Markdown(src, "doc.md", Options{Embed: true, Theme: "auto"})
	if err != nil {
		t.Fatalf("embed render: %v", err)
	}
	doc := string(res.HTML)

	for _, want := range []string{
		`data-md2x-embed="1"`,
		`data-md2x-version="`,
		`data-md2x-body`,
		`data-theme="light"`, // --theme=auto resolves to light in embed
		`md2x:ready`,
		`md2x:height`,
		`md2x:theme`,
		`md2x:link`,
		`data-md2x-href="guide.md"`,
		`target="_blank"`,
		`rel="noopener noreferrer"`,
		`<a href="#title">`,
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("embed output missing %q", want)
		}
	}
	for _, banned := range []string{
		"localStorage",
		"md2x.theme",
		"themeToggle",
		`class="topbar"`,
		`class="toc-box"`,
		"og:title",
		"og:description",
		"application/ld+json",
		`rel="help"`,
	} {
		if strings.Contains(doc, banned) {
			t.Errorf("embed output contains %q", banned)
		}
	}
	if res.Kind != "markdown" {
		t.Errorf("kind = %q", res.Kind)
	}
}

func TestEmbedLinkModeHTML(t *testing.T) {
	src := []byte("[guide](guide.md) [site](https://example.com)\n")
	res, err := Markdown(src, "doc.md", Options{Embed: true, LinkMode: LinkModeHTML})
	if err != nil {
		t.Fatalf("embed render: %v", err)
	}
	doc := string(res.HTML)
	if strings.Contains(doc, `data-md2x-href="guide.md"`) {
		t.Error("link-mode=html must not add data-md2x-href")
	}
	if strings.Contains(doc, `target="_blank"`) {
		t.Error("link-mode=html must not add target=_blank")
	}
}

func TestEmbedNoConfigTemplatePlaceholder(t *testing.T) {
	// A user template without {{MD2X_BRIDGE}} still gets the bridge before </body>.
	dir := t.TempDir()
	tpl := filepath.Join(dir, "template.html")
	if err := os.WriteFile(tpl, []byte("<!DOCTYPE html><html><head><title>{{TITLE}}</title></head><body>{{BODY}}</body></html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := Markdown([]byte("# Hi\n\ntext\n"), "x.md", Options{Embed: true, Template: tpl})
	if err != nil {
		t.Fatalf("embed render: %v", err)
	}
	doc := string(res.HTML)
	if !strings.Contains(doc, "md2x:ready") {
		t.Error("bridge not injected into a template without the placeholder")
	}
	if strings.Index(doc, "md2x:ready") > strings.Index(doc, "</body>") {
		t.Error("bridge must be injected before </body>")
	}
	if strings.Contains(doc, "og:title") {
		t.Error("embed must skip SEO metadata")
	}
}

func TestEmbedRootBoundary(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "root")
	docs := filepath.Join(root, "docs")
	if err := os.MkdirAll(docs, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(docs, "inside.png"), pngBytes(t))
	writeFile(t, filepath.Join(base, "secret.png"), pngBytes(t))

	src := []byte("![in](inside.png)\n\n![out](../../secret.png)\n")
	res, err := Markdown(src, "doc.md", Options{BaseDir: docs, Root: root})
	if err != nil {
		t.Fatalf("root render: %v", err)
	}
	doc := string(res.HTML)
	if !strings.Contains(doc, "data:image/png;base64,") {
		t.Error("image inside the root was not inlined")
	}
	if !containsString(res.Warnings, "asset outside root: ../../secret.png") {
		t.Errorf("missing root warning, got %v", res.Warnings)
	}

	_, err = Markdown(src, "doc.md", Options{BaseDir: docs, Root: root, StrictRoot: true})
	code, details := ErrorInfo(err)
	if code != CodeRootEscape {
		t.Fatalf("strict root code = %q err=%v", code, err)
	}
	if details["path"] != "../../secret.png" {
		t.Errorf("details = %v", details)
	}
}

func TestEmbedRootSymlinkEscape(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	target := filepath.Join(outside, "secret.png")
	writeFile(t, target, pngBytes(t))
	link := filepath.Join(root, "link.png")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	src := []byte("![x](link.png)\n")
	_, err := Markdown(src, "doc.md", Options{BaseDir: root, Root: root, StrictRoot: true})
	if code, _ := ErrorInfo(err); code != CodeRootEscape {
		t.Fatalf("symlink escape code = %q err=%v", code, err)
	}
}

func TestEmbedMissingRoot(t *testing.T) {
	_, err := Markdown([]byte("x\n"), "doc.md", Options{Root: filepath.Join(t.TempDir(), "nope")})
	if code, _ := ErrorInfo(err); code != CodeInput {
		t.Fatalf("missing root code = %q err=%v", code, err)
	}
}

func TestEmbedDBMLUnsupported(t *testing.T) {
	_, err := DBML([]byte("Table users {\n  id int\n}\n"), "s.dbml", Options{Embed: true})
	if code, _ := ErrorInfo(err); code != CodeUnsupported {
		t.Fatalf("dbml embed code = %q err=%v", code, err)
	}
}

func TestEmbedDiagramMetadata(t *testing.T) {
	src := []byte("```mermaid\ngraph TD\nA-->B\n```\n")
	res, err := Markdown(src, "doc.md", Options{Embed: true, Diagram: "mermaid"})
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if res.DiagramMode != "mermaid" || !res.DiagramFallback {
		t.Errorf("diagram = %q fallback=%v", res.DiagramMode, res.DiagramFallback)
	}
}

func writeFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// pngBytes returns a 1x1 PNG so the inline image path stays on the fast path.
func pngBytes(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile("testdata/assets.png")
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func containsString(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}

func TestNoNetworkLeavesExternalImages(t *testing.T) {
	src := []byte("![remote](https://example.com/x.png)\n")
	res, err := Markdown(src, "doc.md", Options{Embed: true, NoNetwork: true})
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	doc := string(res.HTML)
	if strings.Contains(doc, "data:image/png;base64,") {
		t.Error("external image must not be fetched or inlined")
	}
	if !strings.Contains(doc, "https://example.com/x.png") {
		t.Error("external image URL must stay untouched")
	}
}
