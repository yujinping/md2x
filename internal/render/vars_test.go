package render

import (
	"strings"
	"testing"
)

func TestParseVarKey(t *testing.T) {
	cases := []struct {
		in          string
		theme, name string
	}{
		{"accent", "", "accent"},
		{"dark.code_bg", "dark", "code_bg"},
		{"light.fg", "light", "fg"},
		{"code_bg@dark", "dark", "code_bg"},
		{"fg@light", "light", "fg"},
		{" dark.border ", "dark", "border"},
	}
	for _, c := range cases {
		got := parseVarKey(c.in)
		if got.Theme != c.theme || got.Name != c.name {
			t.Errorf("parseVarKey(%q) = %+v, want theme=%q name=%q", c.in, got, c.theme, c.name)
		}
	}
}

func TestVarsCSSUnscopedShapeUnchanged(t *testing.T) {
	meta := TemplateMeta{Vars: map[string]TemplateVar{
		"accent":   {Default: "#0969da"},
		"code_bg":  {Default: "#f6f8fa"},
		"doc_size": {Default: "15px"},
	}}
	css, warnings := varsCSS(meta, map[string]string{"accent": "#2f6feb", "doc_size": "17px"}, nil)
	if len(warnings) != 0 {
		t.Fatalf("warnings = %v", warnings)
	}
	want := "\n/* 用户自定义变量 */\n:root {\n  --accent: #2f6feb;\n  --doc-size: 17px;\n}\nhtml[data-theme=\"dark\"] {\n  --accent: #2f6feb;\n  --doc-size: 17px;\n}\n"
	if css != want {
		t.Fatalf("varsCSS =\n%q\nwant\n%q", css, want)
	}
}

func TestVarsCSSThemeScoped(t *testing.T) {
	meta := TemplateMeta{Vars: map[string]TemplateVar{
		"border":  {Default: "#d1d9e0"},
		"code_bg": {Default: "#f6f8fa"},
	}}
	css, warnings := varsCSS(meta, map[string]string{
		"dark.code_bg": "#393942",
		"border@light": "#cccccc",
	}, nil)
	if len(warnings) != 0 {
		t.Fatalf("warnings = %v", warnings)
	}
	want := "\n/* 用户自定义变量 */\n:root {\n  --border: #cccccc;\n}\nhtml[data-theme=\"dark\"] {\n  --code-bg: #393942;\n}\n"
	if css != want {
		t.Fatalf("varsCSS =\n%q\nwant\n%q", css, want)
	}
}

func TestVarsCSSRejectsUnsafeAndUnknown(t *testing.T) {
	meta := TemplateMeta{Vars: map[string]TemplateVar{"border": {Default: "#d1d9e0"}}}
	css, warnings := varsCSS(meta, map[string]string{
		"dark.border": "red;}body{display:none",
		"dark.nope":   "#fff",
		"dark.fg":     "#fff",
	}, nil)
	if css != "" {
		t.Fatalf("unsafe vars produced CSS: %q", css)
	}
	if len(warnings) != 3 {
		t.Fatalf("warnings = %v", warnings)
	}
	joined := strings.Join(warnings, "\n")
	for _, want := range []string{`"dark.border" rejected`, `"dark.nope" ignored`, `"dark.fg" ignored`} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing warning %q in %q", want, joined)
		}
	}
}

func TestVarsCSSSkipsConsumedKeys(t *testing.T) {
	meta := TemplateMeta{Vars: map[string]TemplateVar{"fg": {Default: "#1f2328"}}}
	css, warnings := varsCSS(meta, map[string]string{"fg": "#ffffff"}, map[string]bool{"fg": true})
	if css != "" || len(warnings) != 0 {
		t.Fatalf("consumed key emitted css=%q warnings=%v", css, warnings)
	}
	// A theme-scoped override for the same key must still be emitted.
	css, _ = varsCSS(meta, map[string]string{"dark.fg": "#eeeeee"}, map[string]bool{"fg": true})
	if !strings.Contains(css, "--fg: #eeeeee;") || strings.Contains(css, ":root {") {
		t.Fatalf("theme-scoped override css = %q", css)
	}
}
