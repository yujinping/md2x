package render

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDiagramD2Rendering(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("MD2X_CACHE_DIR", dir)
	script := filepath.Join(dir, "d2")
	content := `#!/bin/sh
out=""
for arg in "$@"; do out="$arg"; done
printf '%s' '<svg xmlns="http://www.w3.org/2000/svg"><rect width="10" height="10"/></svg>' > "$out"
`
	if err := os.WriteFile(script, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MD2X_D2", script)

	res, err := Markdown([]byte("# T\n\n```mermaid\nflowchart LR\n  A[\"甲\"] --> B[\"乙\"]\n```\n"), "a.md", Options{Template: "catalog", Diagram: "d2"})
	if err != nil {
		t.Fatal(err)
	}
	html := string(res.HTML)
	if strings.Contains(html, `<div class="mermaid">`) {
		t.Error("flowchart should be baked with D2, not left as a runtime block")
	}
	if !strings.Contains(html, `class="md2x-diagram"`) || !strings.Contains(html, `<rect width="10"`) {
		t.Error("D2 SVG was not embedded")
	}
	for _, want := range []string{
		`class="md2x-diagram-frame"`,
		`data-md2x-zoom="out"`,
		`data-md2x-zoom="fit"`,
		`data-md2x-zoom="in"`,
		`class="md2x-zoom-label"`,
		`.md2x-diagram.is-zoomed .md2x-diagram-frame{overflow:auto`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("diagram zoom controls missing %q", want)
		}
	}
	if strings.Contains(html, `.md2x-diagram{margin:1.4em 0;overflow-x:auto`) {
		t.Error("diagrams should fit the column by default instead of scrolling")
	}
	if res.HasMermaid {
		t.Error("baked D2 diagram should not require the Mermaid runtime")
	}
	if strings.Contains(html, "{{") {
		t.Error("unfilled placeholder remains")
	}
}

func TestDiagramRuntimeMode(t *testing.T) {
	res, err := Markdown([]byte("# T\n\n```mermaid\nflowchart LR\n  A --> B\n```\n"), "a.md", Options{Diagram: "mermaid"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(res.HTML), `<div class="mermaid">`) {
		t.Error("mermaid mode should keep the runtime block")
	}
	if !res.HasMermaid {
		t.Error("runtime block should mark HasMermaid")
	}
}

func TestDiagramFallsBackWhenToolsMissing(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("MD2X_CACHE_DIR", dir)
	t.Setenv("MD2X_D2", filepath.Join(dir, "missing-d2"))
	t.Setenv("MD2X_CHROME", filepath.Join(dir, "missing-chrome"))

	res, err := Markdown([]byte("# T\n\n```mermaid\nflowchart LR\n  A --> B\n```\n"), "a.md", Options{Diagram: "d2"})
	if err != nil {
		t.Fatal(err)
	}
	html := string(res.HTML)
	if !strings.Contains(html, `<div class="mermaid">`) {
		t.Error("missing tools should fall back to runtime Mermaid")
	}
	if res.HasMermaid != true {
		t.Error("fallback should mark HasMermaid")
	}
	if len(res.Warnings) == 0 {
		t.Error("explicit d2 mode should warn when the CLI is missing")
	}
}
