package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yujinping/md2x/internal/pdf"
)

func TestCLIPDFJSON(t *testing.T) {
	if _, err := pdf.FindBrowser(""); err != nil {
		t.Skipf("no Chromium browser: %v", err)
	}
	root := t.TempDir()
	input := filepath.Join(root, "a.md")
	body := "# 导出验收 🚀\n\n正文。\n\n## 第一章 环境准备\n\n内容\n\n## 第二章 验收\n\n内容\n"
	if err := os.WriteFile(input, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(root, "a.pdf")
	stdout, code := captureRun(t, "pdf", input, "-o", out, "--json")
	if code != 0 {
		t.Fatalf("exit = %d, output = %s", code, stdout)
	}
	var payload struct {
		OK       bool     `json:"ok"`
		Command  string   `json:"command"`
		Output   string   `json:"output"`
		Pages    int      `json:"pages"`
		Browser  string   `json:"browser"`
		Paper    string   `json:"paper"`
		Outline  bool     `json:"outline"`
		Tagged   bool     `json:"tagged"`
		Warnings []string `json:"warnings"`
	}
	if err := json.Unmarshal([]byte(stdout), &payload); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout)
	}
	if !payload.OK || payload.Command != "pdf" {
		t.Fatalf("unexpected payload: %+v", payload)
	}
	if payload.Output != out || payload.Pages < 1 || payload.Browser == "" {
		t.Fatalf("unexpected payload: %+v", payload)
	}
	if !payload.Outline || !payload.Tagged || payload.Paper != "210mm 297mm" {
		t.Fatalf("outline/tagged/paper = %+v", payload)
	}
	if payload.Warnings == nil {
		t.Fatal("warnings must be an array, not null")
	}
	info, err := os.Stat(out)
	if err != nil || info.Size() == 0 {
		t.Fatalf("output missing: %v", err)
	}
}

func TestCLIPDFNoBrowser(t *testing.T) {
	t.Setenv(pdf.EnvBrowser, filepath.Join(t.TempDir(), "no-chrome-here"))
	root := t.TempDir()
	input := filepath.Join(root, "a.md")
	if err := os.WriteFile(input, []byte("# hi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout, code := captureRun(t, "pdf", input, "--json")
	if code != 1 {
		t.Fatalf("exit = %d, want 1 (%s)", code, stdout)
	}
	var payload struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal([]byte(stdout), &payload); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout)
	}
	if payload.OK || !strings.Contains(payload.Error, "browser") {
		t.Fatalf("unexpected payload: %+v", payload)
	}
}

func TestCLIPDFCheckNoBrowser(t *testing.T) {
	t.Setenv(pdf.EnvBrowser, filepath.Join(t.TempDir(), "no-chrome-here"))
	stdout, code := captureRun(t, "pdf", "--check", "--json")
	if code != 1 {
		t.Fatalf("exit = %d, want 1 (%s)", code, stdout)
	}
	if !strings.Contains(stdout, `"ok":false`) {
		t.Fatalf("unexpected output: %s", stdout)
	}
}

func TestDefaultPDFOutput(t *testing.T) {
	cases := map[string]string{
		"a.md":           "a.pdf",
		"docs/readme.md": "docs/readme.pdf",
		"schema.dbml":    "schema.pdf",
		"noext":          "noext.pdf",
		"-":              "-",
	}
	for input, want := range cases {
		if got := defaultPDFOutput(input); got != want {
			t.Fatalf("defaultPDFOutput(%q) = %q, want %q", input, got, want)
		}
	}
}
