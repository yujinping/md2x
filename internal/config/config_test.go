package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	cfg, err := Parse([]byte(`
# md2x 默认值
template = "catalog"   # 目录册
theme = 'dark'
diagram = "d2"
unknown = "ignored"
[section]
`))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Template != "catalog" || cfg.Theme != "dark" || cfg.Diagram != "d2" {
		t.Fatalf("unexpected config: %+v", cfg)
	}
}

func TestParseBundle(t *testing.T) {
	cfg, err := Parse([]byte("template = catalog\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Bundle {
		t.Fatal("bundle should default to true")
	}
	for _, input := range []string{"bundle = false", "bundle = off", "bundle = 0", "bundle = no"} {
		cfg, err := Parse([]byte(input + "\n"))
		if err != nil {
			t.Fatalf("%s: %v", input, err)
		}
		if cfg.Bundle {
			t.Fatalf("%s: bundle stayed true", input)
		}
	}
	cfg, err = Parse([]byte("bundle = true\n"))
	if err != nil || !cfg.Bundle {
		t.Fatalf("bundle = true: %+v %v", cfg, err)
	}
}

func TestParseBareAndComments(t *testing.T) {
	cfg, err := Parse([]byte("template = catalog # comment\ntheme = dark\n"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Template != "catalog" || cfg.Theme != "dark" || cfg.Diagram != "" {
		t.Fatalf("unexpected config: %+v", cfg)
	}
}

func TestParseErrors(t *testing.T) {
	for _, input := range []string{
		"template catalog\n",
		"template = \"catalog\n",
		"template = two words\n",
	} {
		if _, err := Parse([]byte(input)); err == nil {
			t.Fatalf("expected an error for %q", input)
		}
	}
}

func TestLoadExplicitPath(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(path, []byte("template = \"catalog\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MD2X_CONFIG", path)
	cfg, used, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if used != path || cfg.Template != "catalog" {
		t.Fatalf("used=%q cfg=%+v", used, cfg)
	}
}

func TestLoadMissingExplicitPath(t *testing.T) {
	t.Setenv("MD2X_CONFIG", filepath.Join(t.TempDir(), "missing.toml"))
	if _, _, err := Load(); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("expected a not-found error, got %v", err)
	}
}

func TestLoadXDG(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "md2x"), 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "md2x", "config.toml")
	if err := os.WriteFile(path, []byte("theme = dark\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MD2X_CONFIG", "")
	t.Setenv("XDG_CONFIG_HOME", dir)
	cfg, used, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if used != path || cfg.Theme != "dark" {
		t.Fatalf("used=%q cfg=%+v", used, cfg)
	}
}

func TestLoadNoFileUsesDefaults(t *testing.T) {
	t.Setenv("MD2X_CONFIG", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("HOME", t.TempDir())
	cfg, path, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if path != "" {
		t.Fatalf("path = %q, want no file", path)
	}
	if !cfg.Bundle {
		t.Fatal("bundle must default to true when no config file exists")
	}
	if cfg.Theme != "" || cfg.Diagram != "" || cfg.Template != "" {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
}

func TestInspect(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte("template = catalog\nbundle = false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MD2X_CONFIG", path)

	report, err := Inspect()
	if err != nil {
		t.Fatal(err)
	}
	if report.Path != path {
		t.Fatalf("path = %q, want %q", report.Path, path)
	}
	if !report.Config.Present["template"] || !report.Config.Present["bundle"] {
		t.Fatalf("present = %v", report.Config.Present)
	}
	if report.Config.Present["theme"] || report.Config.Present["diagram"] {
		t.Fatalf("absent keys reported as present: %v", report.Config.Present)
	}
	if report.Config.Bundle {
		t.Fatal("bundle = true, want false from file")
	}
	if len(report.Candidates) != 1 || report.Candidates[0].Path != path || !report.Candidates[0].Exists {
		t.Fatalf("candidates = %+v", report.Candidates)
	}
}
