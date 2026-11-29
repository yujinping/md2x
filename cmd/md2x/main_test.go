package main

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestParseFlagsInterspersed(t *testing.T) {
	fs := newFlagSet("test")
	var output, theme string
	var jsonMode bool
	fs.StringVar(&output, "o", "", "")
	fs.StringVar(&theme, "theme", "auto", "")
	fs.BoolVar(&jsonMode, "json", false, "")

	pos, err := parseFlags(fs, []string{"input.md", "-o", "out.html", "--theme", "dark", "--json"})
	if err != nil {
		t.Fatal(err)
	}
	if len(pos) != 1 || pos[0] != "input.md" {
		t.Fatalf("positionals = %v", pos)
	}
	if output != "out.html" || theme != "dark" || !jsonMode {
		t.Fatalf("flags not parsed: output=%q theme=%q json=%v", output, theme, jsonMode)
	}
}

func TestParseFlagsDoubleDash(t *testing.T) {
	fs := newFlagSet("test")
	pos, err := parseFlags(fs, []string{"--", "-not-a-flag.md"})
	if err != nil {
		t.Fatal(err)
	}
	if len(pos) != 1 || pos[0] != "-not-a-flag.md" {
		t.Fatalf("positionals = %v", pos)
	}
}

func TestDetectKind(t *testing.T) {
	cases := []struct {
		input, typ, want string
	}{
		{"a.md", "auto", "markdown"},
		{"a.DBML", "auto", "dbml"},
		{"a.txt", "dbml", "dbml"},
		{"-", "auto", "markdown"},
	}
	for _, c := range cases {
		got, err := detectKind(c.input, c.typ)
		if err != nil {
			t.Fatal(err)
		}
		if got != c.want {
			t.Fatalf("detectKind(%q, %q) = %q, want %q", c.input, c.typ, got, c.want)
		}
	}
	if _, err := detectKind("a.md", "pdf"); err == nil {
		t.Fatal("expected an error for an unsupported type")
	}
}

func TestDefaultOutput(t *testing.T) {
	if got := defaultOutput("docs/a.md", "markdown"); got != "docs/a.html" {
		t.Fatalf("output = %q", got)
	}
	if got := defaultOutput("schema.dbml", "dbml"); got != "schema.html" {
		t.Fatalf("output = %q", got)
	}
	if got := defaultOutput("-", "markdown"); got != "-" {
		t.Fatalf("stdin output = %q", got)
	}
}

func captureRun(t *testing.T, args ...string) (string, int) {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	code := run(args)
	_ = w.Close()
	os.Stdout = old
	data, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return string(data), code
}

func TestCLIRenderJSON(t *testing.T) {
	root := t.TempDir()
	input := filepath.Join(root, "a.md")
	if err := os.WriteFile(input, []byte("# Hello\n\nworld\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(root, "a.html")
	stdout, code := captureRun(t, "render", input, "-o", out, "--json")
	if code != 0 {
		t.Fatalf("exit = %d, output = %s", code, stdout)
	}
	var payload struct {
		OK       bool     `json:"ok"`
		Output   string   `json:"output"`
		Kind     string   `json:"kind"`
		Title    string   `json:"title"`
		Warnings []string `json:"warnings"`
	}
	if err := json.Unmarshal([]byte(stdout), &payload); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout)
	}
	if !payload.OK || payload.Kind != "markdown" || payload.Title != "Hello" {
		t.Fatalf("unexpected payload: %+v", payload)
	}
	if payload.Output != out {
		t.Fatalf("output = %q, want %q", payload.Output, out)
	}
	if payload.Warnings == nil {
		t.Fatal("warnings must be an array, not null")
	}
	if _, err := os.Stat(out); err != nil {
		t.Fatal(err)
	}
}

func TestCLIErrorJSON(t *testing.T) {
	root := t.TempDir()
	stdout, code := captureRun(t, "render", filepath.Join(root, "missing.md"), "--json")
	if code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	var payload struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal([]byte(stdout), &payload); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout)
	}
	if payload.OK || payload.Error == "" {
		t.Fatalf("unexpected payload: %+v", payload)
	}
}
