package render

import (
	"encoding/json"
	"os"
	"os/exec"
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

// embedPaletteDefaults is the palette the embed template shipped in 1.8.11.
// Adding template vars must not move a single byte of these declarations.
var embedPaletteDefaults = []string{
	"  :root {\n    --fg: #1f2328;\n    --fg-dim: #59636e;\n    --border: #d1d9e0;\n    --accent: #0969da;\n    --doc-font-size: 15.5px;\n    --code-bg: #f6f8fa;\n  }",
	"  html[data-theme=\"dark\"] {\n    --fg: #e6edf3;\n    --fg-dim: #9198a1;\n    --border: #30363d;\n    --accent: #4493f8;\n    --code-bg: #161b22;\n  }",
}

func TestEmbedPaletteDefaultsUnchanged(t *testing.T) {
	for _, theme := range []string{"light", "dark"} {
		res, err := Markdown([]byte("# Hi\n\ntext\n"), "doc.md", Options{Embed: true, Theme: theme})
		if err != nil {
			t.Fatalf("%s render: %v", theme, err)
		}
		doc := string(res.HTML)
		for _, want := range embedPaletteDefaults {
			if !strings.Contains(doc, want) {
				t.Errorf("%s: palette block missing %q", theme, want)
			}
		}
		if strings.Contains(doc, "用户自定义变量") {
			t.Errorf("%s: no --var passed but override CSS was emitted", theme)
		}
	}
}

func TestEmbedThemeScopedVar(t *testing.T) {
	res, err := Markdown([]byte("text\n"), "doc.md", Options{
		Embed: true,
		Theme: "dark",
		Vars:  map[string]string{"dark.code_bg": "#393942"},
	})
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	doc := string(res.HTML)
	if strings.Count(doc, "#393942") != 1 {
		t.Fatalf("scoped value appears %d times, want 1", strings.Count(doc, "#393942"))
	}
	block := cssOverrideBlock(t, doc)
	if !strings.Contains(block, "html[data-theme=\"dark\"] {") {
		t.Errorf("override block missing dark selector: %q", block)
	}
	if strings.Contains(block, ":root {") {
		t.Errorf("scoped override leaked into :root: %q", block)
	}
	if !strings.Contains(doc, "--code-bg: #f6f8fa;") {
		t.Error("light default code background changed")
	}
}

func TestEmbedUnscopedVarKeepsLegacyBothThemes(t *testing.T) {
	res, err := Markdown([]byte("text\n"), "doc.md", Options{
		Embed: true,
		Theme: "dark",
		Vars:  map[string]string{"code_bg": "#eeeeee"},
	})
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	block := cssOverrideBlock(t, string(res.HTML))
	if !strings.Contains(block, ":root {") || !strings.Contains(block, "html[data-theme=\"dark\"] {") {
		t.Fatalf("unscoped override must land in both blocks: %q", block)
	}
}

func TestEmbedVarUnsafeValueRejected(t *testing.T) {
	res, err := Markdown([]byte("text\n"), "doc.md", Options{
		Embed: true,
		Theme: "dark",
		Vars:  map[string]string{"dark.border": "red;}body{display:none"},
	})
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	doc := string(res.HTML)
	if strings.Contains(doc, "red;}") || strings.Contains(doc, "body{display:none") {
		t.Error("unsafe value reached the stylesheet")
	}
	if !strings.Contains(doc, "--border: #30363d;") {
		t.Error("dark border default was not kept")
	}
	if !containsSubstring(res.Warnings, `"dark.border" rejected`) {
		t.Errorf("warnings = %v", res.Warnings)
	}
}

func TestEmbedVarUnknownWarning(t *testing.T) {
	res, err := Markdown([]byte("text\n"), "doc.md", Options{
		Embed: true,
		Vars:  map[string]string{"dark.nope": "#fff"},
	})
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if !containsSubstring(res.Warnings, "unknown template variable \"dark.nope\"") {
		t.Errorf("warnings = %v", res.Warnings)
	}
	if strings.Contains(string(res.HTML), "#fff;") {
		t.Error("unknown variable was written to the stylesheet")
	}
}

// cssOverrideBlock returns the text between the override marker and </style>.
func cssOverrideBlock(t *testing.T, doc string) string {
	t.Helper()
	i := strings.Index(doc, "/* 用户自定义变量 */")
	if i < 0 {
		t.Fatalf("override block missing")
	}
	j := strings.Index(doc[i:], "</style>")
	if j < 0 {
		t.Fatalf("unterminated override block")
	}
	return doc[i : i+j]
}

func containsSubstring(list []string, want string) bool {
	for _, item := range list {
		if strings.Contains(item, want) {
			return true
		}
	}
	return false
}

// TestEmbedBridgeThemeVars runs the real bridge script under node against a
// minimal DOM stub: vars apply inline, unsafe names/values are dropped, and a
// light switch removes them again.
func TestEmbedBridgeThemeVars(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	script := bridgeScript("test", "dark", LinkModeMessage)
	start := strings.Index(script, "<script>")
	end := strings.LastIndex(script, "</script>")
	if start < 0 || end < 0 {
		t.Fatal("bridge script markers missing")
	}
	bridge := script[start+len("<script>") : end]

	probe := `
const props = {};
const listeners = {};
const root = {
  attrs: { 'data-theme': 'dark' },
  style: {
    setProperty: function (n, v) { props[n] = v; },
    removeProperty: function (n) { delete props[n]; }
  },
  setAttribute: function (k, v) { this.attrs[k] = v; },
  getAttribute: function (k) { return this.attrs[k] || null; },
  scrollHeight: 100
};
const document = {
  documentElement: root,
  readyState: 'complete',
  body: { getBoundingClientRect: function () { return { height: 10 }; } },
  fonts: { ready: Promise.resolve() },
  addEventListener: function (t, f) { (listeners[t] = listeners[t] || []).push(f); }
};
const window = {
  parent: { postMessage: function () {} },
  addEventListener: function (t, f) { (listeners[t] = listeners[t] || []).push(f); }
};
function send(data) { (listeners.message || []).forEach(function (f) { f({ data: data }); }); }
` + bridge + `
const out = {};
send({ type: 'md2x:theme', theme: 'dark', vars: {
  '--code-bg': '#393942', '--border': '#4d4d58', '--fg': 'red;}x{',
  'bad-name': '#fff', '--FG': '#fff', '--x': '' } });
out.applied = Object.assign({}, props);
out.darkTheme = root.getAttribute('data-theme');
send({ type: 'md2x:theme', theme: 'light' });
out.afterLight = Object.assign({}, props);
out.lightTheme = root.getAttribute('data-theme');
send({ type: 'md2x:theme', theme: 'light' });
send({ type: 'md2x:theme', theme: 'sepia' });
out.invalidTheme = root.getAttribute('data-theme');
console.log(JSON.stringify(out));
`
	dir := t.TempDir()
	path := filepath.Join(dir, "probe.js")
	if err := os.WriteFile(path, []byte(probe), 0o644); err != nil {
		t.Fatal(err)
	}
	raw, err := exec.Command(node, path).CombinedOutput()
	if err != nil {
		t.Fatalf("node probe: %v\n%s", err, raw)
	}
	var out struct {
		Applied      map[string]string `json:"applied"`
		AfterLight   map[string]string `json:"afterLight"`
		DarkTheme    string            `json:"darkTheme"`
		LightTheme   string            `json:"lightTheme"`
		InvalidTheme string            `json:"invalidTheme"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("probe output %q: %v", raw, err)
	}
	want := map[string]string{"--code-bg": "#393942", "--border": "#4d4d58"}
	if len(out.Applied) != len(want) {
		t.Fatalf("applied = %v, want %v", out.Applied, want)
	}
	for k, v := range want {
		if out.Applied[k] != v {
			t.Errorf("applied[%s] = %q, want %q", k, out.Applied[k], v)
		}
	}
	if len(out.AfterLight) != 0 {
		t.Errorf("vars not cleared on light: %v", out.AfterLight)
	}
	if out.DarkTheme != "dark" || out.LightTheme != "light" || out.InvalidTheme != "light" {
		t.Errorf("theme attrs dark=%q light=%q invalid=%q", out.DarkTheme, out.LightTheme, out.InvalidTheme)
	}
}
