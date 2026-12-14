package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	md2x "github.com/yujinping/md2x"
	"github.com/yujinping/md2x/internal/skill"
)

// Keep tests hermetic: never pick up the developer's real user config.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "md2x-config")
	if err != nil {
		panic(err)
	}
	path := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		panic(err)
	}
	os.Setenv("MD2X_CONFIG", path)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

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

func TestCLIConfigDefaults(t *testing.T) {
	root := t.TempDir()
	cfg := filepath.Join(root, "config.toml")
	if err := os.WriteFile(cfg, []byte("template = \"catalog\"\ntheme = \"dark\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MD2X_CONFIG", cfg)

	input := filepath.Join(root, "a.md")
	if err := os.WriteFile(input, []byte("# Hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(root, "a.html")
	if _, code := captureRun(t, "render", input, "-o", out, "--json"); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	html := string(data)
	for _, want := range []string{`aria-label="文档导航"`, `data-theme="dark"`} {
		if !strings.Contains(html, want) {
			t.Errorf("config default not applied: missing %q", want)
		}
	}
}

func TestCLIFlagOverridesConfig(t *testing.T) {
	root := t.TempDir()
	cfg := filepath.Join(root, "config.toml")
	if err := os.WriteFile(cfg, []byte("template = \"catalog\"\ntheme = \"dark\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MD2X_CONFIG", cfg)

	input := filepath.Join(root, "a.md")
	if err := os.WriteFile(input, []byte("# Hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(root, "a.html")
	if _, code := captureRun(t, "render", input, "-o", out, "--template", "sample", "--theme", "light", "--json"); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	html := string(data)
	if strings.Contains(html, `aria-label="文档导航"`) {
		t.Error("flag did not override the config template")
	}
	if !strings.Contains(html, `data-theme="light"`) {
		t.Error("flag did not override the config theme")
	}
}

func TestCLIRenderDirectory(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "README.md"), []byte("# Home\n\n[a](a.md)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "a.md"), []byte("# A\n\n## Section\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(root, "bundle.html")
	stdout, code := captureRun(t, "render", root, "-o", out, "--json")
	if code != 0 {
		t.Fatalf("exit = %d, output = %s", code, stdout)
	}
	var payload struct {
		OK     bool   `json:"ok"`
		Kind   string `json:"kind"`
		Output string `json:"output"`
		Docs   int    `json:"docs"`
	}
	if err := json.Unmarshal([]byte(stdout), &payload); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout)
	}
	if !payload.OK || payload.Kind != "bundle" || payload.Docs != 2 {
		t.Fatalf("unexpected payload: %+v", payload)
	}
	if payload.Output != out {
		t.Fatalf("output = %q, want %q", payload.Output, out)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	html := string(data)
	for _, want := range []string{`class="doc-section"`, `href="#doc-1"`, `aria-label="文档导航"`} {
		if !strings.Contains(html, want) {
			t.Errorf("bundle missing %q", want)
		}
	}
}

func TestDefaultBundleOutput(t *testing.T) {
	if got := defaultBundleOutput("docs/"); got != "docs.html" {
		t.Fatalf("output = %q", got)
	}
}

func TestInstallSkillProtectsNewerCopy(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "mdx", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	newer := "---\nname: mdx\ndescription: hand edited\nmetadata:\n  version: \"9.9.9\"\n---\n"
	if err := os.WriteFile(path, []byte(newer), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, installed, skipped, err := installSkillFile(dir, false); err != nil || !skipped || installed != "9.9.9" {
		t.Fatalf("installSkillFile = skipped %v installed %q err %v, want skip of 9.9.9", skipped, installed, err)
	}
	if data, _ := os.ReadFile(path); string(data) != newer {
		t.Fatal("newer installed skill was overwritten without --force")
	}

	if _, installed, skipped, err := installSkillFile(dir, true); err != nil || skipped || installed != "" {
		t.Fatalf("forced install = skipped %v installed %q err %v", skipped, installed, err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if v := skill.VersionOf(data); v != md2x.Version {
		t.Fatalf("installed skill version = %q, want %q", v, md2x.Version)
	}
	if !strings.Contains(string(data), "name: mdx") {
		t.Fatalf("installed skill looks wrong:\n%s", data)
	}
}

func TestCLIConfigJSON(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "config.toml")
	if err := os.WriteFile(path, []byte("template = \"catalog\"\ntheme = \"dark\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MD2X_CONFIG", path)

	stdout, code := captureRun(t, "config", "--json")
	if code != 0 {
		t.Fatalf("exit = %d, output = %s", code, stdout)
	}
	var payload struct {
		OK     bool   `json:"ok"`
		File   string `json:"file"`
		Found  bool   `json:"found"`
		Values struct {
			Template string `json:"template"`
			Theme    string `json:"theme"`
			Diagram  string `json:"diagram"`
			Bundle   bool   `json:"bundle"`
		} `json:"values"`
		Sources    map[string]string `json:"sources"`
		Candidates []struct {
			Path   string `json:"path"`
			Exists bool   `json:"exists"`
			Used   bool   `json:"used"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal([]byte(stdout), &payload); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout)
	}
	if !payload.OK || !payload.Found || payload.File != path {
		t.Fatalf("unexpected payload: %+v", payload)
	}
	if payload.Values.Template != "catalog" || payload.Values.Theme != "dark" {
		t.Fatalf("values = %+v", payload.Values)
	}
	if payload.Values.Diagram != "auto" || !payload.Values.Bundle {
		t.Fatalf("defaults = %+v", payload.Values)
	}
	wantSources := map[string]string{"template": "file", "theme": "file", "diagram": "default", "bundle": "default"}
	for key, want := range wantSources {
		if got := payload.Sources[key]; got != want {
			t.Errorf("source[%s] = %q, want %q", key, got, want)
		}
	}
	if len(payload.Candidates) != 1 || payload.Candidates[0].Path != path || !payload.Candidates[0].Used {
		t.Fatalf("candidates = %+v", payload.Candidates)
	}
}

func TestCLIConfigText(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "config.toml")
	if err := os.WriteFile(path, []byte("theme = \"dark\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MD2X_CONFIG", path)

	stdout, code := captureRun(t, "config")
	if code != 0 {
		t.Fatalf("exit = %d, output = %s", code, stdout)
	}
	for _, want := range []string{
		"config file: " + path,
		`theme    = "dark"`,
		`diagram  = "auto"`,
		"bundle   = true",
		"[default]",
		"[file]",
		"* " + path,
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("output missing %q\n%s", want, stdout)
		}
	}
}

func TestCLIConfigNoFile(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("MD2X_CONFIG", "")
	t.Setenv("XDG_CONFIG_HOME", "")

	stdout, code := captureRun(t, "config", "--json")
	if code != 0 {
		t.Fatalf("exit = %d, output = %s", code, stdout)
	}
	var payload struct {
		OK     bool   `json:"ok"`
		File   string `json:"file"`
		Found  bool   `json:"found"`
		Values struct {
			Theme  string `json:"theme"`
			Bundle bool   `json:"bundle"`
		} `json:"values"`
		Sources map[string]string `json:"sources"`
	}
	if err := json.Unmarshal([]byte(stdout), &payload); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout)
	}
	if !payload.OK || payload.Found || payload.File != "" {
		t.Fatalf("unexpected payload: %+v", payload)
	}
	if payload.Values.Theme != "auto" || !payload.Values.Bundle {
		t.Fatalf("defaults = %+v", payload.Values)
	}
	if payload.Sources["theme"] != "default" || payload.Sources["bundle"] != "default" {
		t.Fatalf("sources = %v", payload.Sources)
	}
}

func TestCLIConfigMissingExplicitPath(t *testing.T) {
	t.Setenv("MD2X_CONFIG", filepath.Join(t.TempDir(), "missing.toml"))
	stdout, code := captureRun(t, "config", "--json")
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
	if payload.OK || !strings.Contains(payload.Error, "not found") {
		t.Fatalf("unexpected payload: %+v", payload)
	}
}

// A missing config file must still bundle folder previews: Load used to return
// a zero Config (Bundle=false), which only stayed invisible because most
// machines happen to have a config file.
func TestCLIPreviewBundlesWithoutConfig(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("MD2X_CONFIG", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("MD2X_CACHE_DIR", t.TempDir())

	root := t.TempDir()
	for _, name := range []string{"a.md", "b.md"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("# "+name+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	stdout, code := captureRun(t, "preview", root, "--no-open", "--json")
	if code != 0 {
		t.Fatalf("exit = %d, output = %s", code, stdout)
	}
	var payload struct {
		Kind string `json:"kind"`
	}
	if err := json.Unmarshal([]byte(stdout), &payload); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout)
	}
	if payload.Kind != "bundle" {
		t.Fatalf("kind = %q, want bundle", payload.Kind)
	}
}

func TestParseByteSize(t *testing.T) {
	cases := []struct {
		in   string
		want int64
		ok   bool
	}{
		{"", 0, true},
		{"0", 0, true},
		{"1024", 1024, true},
		{"8KiB", 8 << 10, true},
		{"16MiB", 16 << 20, true},
		{"1giB", 1 << 30, true},
		{"2KB", 2000, true},
		{"3MB", 3000000, true},
		{"1.5MiB", 0, false},
		{"-1", 0, false},
		{"8XiB", 0, false},
		{"MiB", 0, false},
	}
	for _, c := range cases {
		got, err := parseByteSize(c.in)
		if c.ok && err != nil {
			t.Errorf("parseByteSize(%q) error: %v", c.in, err)
			continue
		}
		if !c.ok {
			if err == nil {
				t.Errorf("parseByteSize(%q) = %d, want error", c.in, got)
			}
			continue
		}
		if got != c.want {
			t.Errorf("parseByteSize(%q) = %d, want %d", c.in, got, c.want)
		}
	}
}

func captureRunBoth(t *testing.T, args ...string) (string, string, int) {
	t.Helper()
	oldOut, oldErr := os.Stdout, os.Stderr
	outR, outW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	errR, errW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	var outBuf, errBuf bytes.Buffer
	outDone, errDone := make(chan struct{}), make(chan struct{})
	go func() { _, _ = io.Copy(&outBuf, outR); close(outDone) }()
	go func() { _, _ = io.Copy(&errBuf, errR); close(errDone) }()
	os.Stdout, os.Stderr = outW, errW
	code := run(args)
	_ = outW.Close()
	_ = errW.Close()
	os.Stdout, os.Stderr = oldOut, oldErr
	<-outDone
	<-errDone
	return outBuf.String(), errBuf.String(), code
}

func TestCLIEmbedThemeScopedVar(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "a.md")
	if err := os.WriteFile(input, []byte("# Hi\n\ntext\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code := captureRunBoth(t, "render", input, "-o", "-", "--embed",
		"--theme", "dark", "--var", "dark.code_bg=#393942", "--no-config")
	if code != 0 {
		t.Fatalf("exit = %d, stderr=%s", code, stderr)
	}
	if strings.Count(stdout, "#393942") != 1 {
		t.Fatalf("scoped value appears %d times, want 1", strings.Count(stdout, "#393942"))
	}
	i := strings.Index(stdout, "/* 用户自定义变量 */")
	if i < 0 || !strings.Contains(stdout[i:], `html[data-theme="dark"] {`) || strings.Contains(stdout[i:], ":root {") {
		t.Fatalf("override block is not dark-scoped: %q", stdout[max(0, i):])
	}

	// An unsafe value is reported through --json warnings and never emitted.
	out := filepath.Join(dir, "out.html")
	stdout, stderr, code = captureRunBoth(t, "render", input, "-o", out, "--embed",
		"--theme", "dark", "--var", "dark.border=red;}body{display:none", "--json", "--no-config")
	if code != 0 {
		t.Fatalf("exit = %d, stderr=%s", code, stderr)
	}
	if !strings.HasPrefix(strings.TrimSpace(stdout), "{") {
		t.Fatalf("stdout is not a JSON object: %.80q", stdout)
	}
	var payload struct {
		Warnings []string `json:"warnings"`
	}
	if err := json.Unmarshal([]byte(stdout), &payload); err != nil {
		t.Fatalf("stdout is not JSON: %v (%q)", err, stdout)
	}
	if len(payload.Warnings) != 1 || !strings.Contains(payload.Warnings[0], "rejected") {
		t.Fatalf("warnings = %v", payload.Warnings)
	}
	html, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(html), "body{display:none") {
		t.Error("unsafe value reached the output file")
	}
}

func TestCLIEmbedMetaStderr(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "a.md")
	if err := os.WriteFile(input, []byte("# Hi\n\n[guide](guide.md)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code := captureRunBoth(t, "render", input, "-o", "-", "--embed", "--meta=stderr", "--no-config")
	if code != 0 {
		t.Fatalf("exit = %d, stderr=%s", code, stderr)
	}
	if !strings.HasPrefix(stdout, "<!DOCTYPE html>") {
		t.Fatalf("stdout is not HTML: %.80q", stdout)
	}
	if strings.Contains(stdout, `"ok":true`) {
		t.Error("metadata leaked into stdout")
	}
	var meta struct {
		OK       bool   `json:"ok"`
		Kind     string `json:"kind"`
		Bytes    int    `json:"bytes"`
		SHA256   string `json:"sha256"`
		Embed    bool   `json:"embed"`
		LinkMode string `json:"link_mode"`
	}
	if err := json.Unmarshal([]byte(stderr), &meta); err != nil {
		t.Fatalf("stderr is not JSON: %v (%q)", err, stderr)
	}
	if !meta.OK || meta.Kind != "markdown" || !meta.Embed || meta.LinkMode != "message" {
		t.Fatalf("meta = %+v", meta)
	}
	if meta.Bytes != len(stdout) {
		t.Errorf("bytes = %d, stdout is %d", meta.Bytes, len(stdout))
	}
	sum := sha256.Sum256([]byte(stdout))
	if meta.SHA256 != hex.EncodeToString(sum[:]) {
		t.Errorf("sha256 mismatch")
	}
	if strings.Contains(stdout, `data-md2x-href="guide.md"`) == false {
		t.Error("message link mode not applied")
	}
}

func TestCLIEmbedNoConfig(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "a.md")
	if err := os.WriteFile(input, []byte("# Hi\n\ntext\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(cfg, []byte("template = \"docs\"\ntheme = \"dark\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	old, had := os.LookupEnv("MD2X_CONFIG")
	os.Setenv("MD2X_CONFIG", cfg)
	t.Cleanup(func() {
		if had {
			os.Setenv("MD2X_CONFIG", old)
		} else {
			os.Unsetenv("MD2X_CONFIG")
		}
	})

	stdout, stderr, code := captureRunBoth(t, "render", input, "-o", "-", "--embed", "--no-config")
	if code != 0 {
		t.Fatalf("exit = %d, stderr=%s", code, stderr)
	}
	if !strings.Contains(stdout, `data-md2x-embed="1"`) {
		t.Error("--no-config did not pick the embed template")
	}

	stdout, _, code = captureRunBoth(t, "render", input, "-o", "-", "--embed")
	if code != 0 {
		t.Fatal("config render failed")
	}
	if !strings.Contains(stdout, `class="sidebar"`) {
		t.Error("user config template was not applied without --no-config")
	}
	if !strings.Contains(stdout, `data-theme="dark"`) {
		t.Error("user config theme was not applied")
	}
}

func TestCLICapabilitiesJSON(t *testing.T) {
	stdout, _, code := captureRunBoth(t, "capabilities", "--json")
	if code != 0 {
		t.Fatalf("exit = %d", code)
	}
	var caps struct {
		OK            bool            `json:"ok"`
		Command       string          `json:"command"`
		Version       string          `json:"version"`
		BridgeVersion int             `json:"bridge_version"`
		Features      map[string]bool `json:"features"`
		Templates     []string        `json:"templates"`
		Limits        map[string]int64
	}
	if err := json.Unmarshal([]byte(stdout), &caps); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if !caps.OK || caps.Command != "capabilities" || caps.BridgeVersion != 1 {
		t.Fatalf("caps = %+v", caps)
	}
	if !caps.Features["embed"] || caps.Features["fragment"] {
		t.Errorf("features = %v", caps.Features)
	}
	if caps.Limits["max_output_bytes"] != 16<<20 {
		t.Errorf("limits = %v", caps.Limits)
	}
	found := false
	for _, id := range caps.Templates {
		if id == "embed" {
			found = true
		}
	}
	if !found {
		t.Errorf("embed template missing from %v", caps.Templates)
	}
}

func TestCLIMaxOutputJSON(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "a.md")
	if err := os.WriteFile(input, []byte("# Hi\n\ntext\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(dir, "a.html")
	stdout, _, code := captureRunBoth(t, "render", input, "-o", output, "--json", "--max-output", "100")
	if code != 1 {
		t.Fatalf("exit = %d", code)
	}
	var payload struct {
		OK    bool   `json:"ok"`
		Code  string `json:"code"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal([]byte(stdout), &payload); err != nil {
		t.Fatalf("invalid JSON %q: %v", stdout, err)
	}
	if payload.OK || payload.Code != "output_too_large" {
		t.Fatalf("payload = %+v", payload)
	}
	if _, err := os.Stat(output); err == nil {
		t.Error("output file must not be written when the cap is exceeded")
	}
}
