// Command md2x renders Markdown and DBML into self-contained HTML.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	md2x "github.com/yujinping/md2x"
	"github.com/yujinping/md2x/internal/config"
	"github.com/yujinping/md2x/internal/preview"
	"github.com/yujinping/md2x/internal/render"
	"github.com/yujinping/md2x/internal/skill"
)

const usageText = `md2x — Markdown / DBML to self-contained HTML

Usage:
  md2x render <file|dir> [flags]
  md2x pdf <file|dir> [flags]
  md2x preview <file|dir> [flags]
  md2x templates [--json]
  md2x capabilities [--json]
  md2x config [--json]
  md2x skill <show|install> [flags]
  md2x version [--json]
  md2x help

Run "md2x <command> -h" for command flags.

Examples:
  md2x render README.md
  md2x render schema.dbml -o schema.html --theme dark
  md2x render docs/ -o docs.html
  md2x pdf docs/ -o docs.pdf
  md2x pdf README.md --paper A4 --json
  md2x preview docs/ --json --no-open
  md2x preview README.md
  md2x capabilities --json
  md2x render doc.md -o - --embed --theme dark --meta=stderr --no-config --root .
  md2x config --json
`

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) == 0 {
		fmt.Fprint(os.Stderr, usageText)
		return 2
	}
	switch args[0] {
	case "render":
		return cmdRender(args[1:])
	case "pdf":
		return cmdPDF(args[1:])
	case "preview":
		return cmdPreview(args[1:])
	case "templates":
		return cmdTemplates(args[1:])
	case "capabilities":
		return cmdCapabilities(args[1:])
	case "config":
		return cmdConfig(args[1:])
	case "skill":
		return cmdSkill(args[1:])
	case "version", "--version", "-v":
		return cmdVersion(args[1:])
	case "help", "-h", "--help":
		fmt.Print(usageText)
		return 0
	default:
		fmt.Fprintf(os.Stderr, "md2x: unknown command %q\n\n%s", args[0], usageText)
		return 2
	}
}

// kvFlag collects repeatable --var key=value pairs.
// stringList collects repeatable flags such as --exclude.
type stringList []string

func (l *stringList) String() string {
	if l == nil {
		return ""
	}
	return strings.Join(*l, ",")
}

func (l *stringList) Set(s string) error {
	value := strings.TrimSpace(s)
	if value == "" {
		return errors.New("expected a path or glob")
	}
	*l = append(*l, value)
	return nil
}

type kvFlag map[string]string

func (k *kvFlag) String() string {
	if k == nil || len(*k) == 0 {
		return ""
	}
	parts := make([]string, 0, len(*k))
	for key, value := range *k {
		parts = append(parts, key+"="+value)
	}
	return strings.Join(parts, ",")
}

func (k *kvFlag) Set(s string) error {
	key, value, ok := strings.Cut(s, "=")
	key = strings.TrimSpace(key)
	if !ok || key == "" {
		return errors.New("expected key=value")
	}
	if *k == nil {
		*k = map[string]string{}
	}
	(*k)[key] = value
	return nil
}

func newFlagSet(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	return fs
}

// errorPayload keeps the historical {ok,command,error} shape and appends the
// stable code/details fields when the renderer classified the failure.
func errorPayload(command string, err error) map[string]any {
	payload := map[string]any{"ok": false, "command": command, "error": err.Error()}
	code, details := render.ErrorInfo(err)
	if code != "" {
		payload["code"] = code
	}
	if len(details) > 0 {
		payload["details"] = details
	}
	return payload
}

func flagError(command string, jsonMode bool, err error) int {
	if jsonMode {
		emitJSON(errorPayload(command, err))
	} else {
		fmt.Fprintf(os.Stderr, "md2x %s: %v\n", command, err)
	}
	return 2
}

func fail(command string, jsonMode bool, err error) int {
	if jsonMode {
		emitJSON(errorPayload(command, err))
	} else {
		fmt.Fprintf(os.Stderr, "md2x %s: %v\n", command, err)
	}
	return 1
}

// emitStderrJSON writes one JSON line to stderr, used by --meta=stderr.
func emitStderrJSON(v any) {
	enc := json.NewEncoder(os.Stderr)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func emitJSON(v any) {
	enc := json.NewEncoder(os.Stdout)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

// parseFlags accepts flags before or after positional arguments. The standard
// flag package stops at the first positional, which makes "md2x render a.md -o
// a.html" fail; this wrapper reorders known flags while preserving values.
func parseFlags(fs *flag.FlagSet, args []string) ([]string, error) {
	var flags, positional []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			positional = append(positional, args[i+1:]...)
			break
		}
		if len(arg) < 2 || arg[0] != '-' || arg == "-" {
			positional = append(positional, arg)
			continue
		}
		flags = append(flags, arg)
		name := strings.TrimLeft(arg, "-")
		if eq := strings.IndexByte(name, '='); eq >= 0 {
			continue
		}
		spec := fs.Lookup(name)
		if spec == nil {
			continue // let flag.Parse report the unknown flag
		}
		if boolFlag, ok := spec.Value.(interface{ IsBoolFlag() bool }); ok && boolFlag.IsBoolFlag() {
			continue
		}
		if i+1 < len(args) {
			i++
			flags = append(flags, args[i])
		}
	}
	if err := fs.Parse(flags); err != nil {
		return nil, err
	}
	return positional, nil
}

func jsonRequested(args []string) bool {
	for _, arg := range args {
		if arg == "--json" || arg == "-json" || arg == "--json=true" || arg == "-json=true" {
			return true
		}
	}
	return false
}

// applyConfigDefaults fills --template/--theme from the user config only when
// the flag was not given on the command line. Flags always win.
func applyConfigDefaults(fs *flag.FlagSet, template, theme, diagram *string) error {
	needTemplate := !flagWasSet(fs, "template")
	needTheme := !flagWasSet(fs, "theme")
	needDiagram := !flagWasSet(fs, "diagram")
	if !needTemplate && !needTheme && !needDiagram {
		return nil
	}
	cfg, _, err := config.Load()
	if err != nil {
		return err
	}
	if needTemplate && strings.TrimSpace(cfg.Template) != "" {
		*template = strings.TrimSpace(cfg.Template)
	}
	if needTheme && strings.TrimSpace(cfg.Theme) != "" {
		*theme = strings.TrimSpace(cfg.Theme)
	}
	if needDiagram && strings.TrimSpace(cfg.Diagram) != "" {
		*diagram = strings.TrimSpace(cfg.Diagram)
	}
	return nil
}

func flagWasSet(fs *flag.FlagSet, name string) bool {
	set := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == name {
			set = true
		}
	})
	return set
}

func normalizedDiagram(mode string) (string, error) {
	return render.NormalizeDiagramMode(mode)
}

func normalizedTheme(theme string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(theme)) {
	case "", "auto":
		return "auto", nil
	case "light", "dark":
		return strings.ToLower(strings.TrimSpace(theme)), nil
	default:
		return "", fmt.Errorf("invalid theme %q (want auto, light or dark)", theme)
	}
}

func readInput(input string, sourceType string) ([]byte, string, error) {
	if input == "-" {
		data, err := io.ReadAll(os.Stdin)
		if err != nil {
			return nil, "", err
		}
		name := "stdin.md"
		if sourceType == "dbml" {
			name = "stdin.dbml"
		}
		return data, name, nil
	}
	data, err := os.ReadFile(input)
	if err != nil {
		return nil, "", err
	}
	return data, input, nil
}

func detectKind(input, sourceType string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(sourceType)) {
	case "", "auto":
		if render.IsDBML(input) {
			return "dbml", nil
		}
		return "markdown", nil
	case "md", "markdown":
		return "markdown", nil
	case "dbml":
		return "dbml", nil
	default:
		return "", fmt.Errorf("invalid --type %q (want auto, markdown or dbml)", sourceType)
	}
}

func defaultOutput(input, kind string) string {
	if input == "-" {
		return "-"
	}
	ext := filepath.Ext(input)
	if kind == "dbml" {
		ext = ".dbml"
	}
	if ext == "" {
		return input + ".html"
	}
	return strings.TrimSuffix(input, ext) + ".html"
}

type renderPayload struct {
	OK         bool     `json:"ok"`
	Command    string   `json:"command"`
	Input      string   `json:"input"`
	Output     string   `json:"output"`
	Kind       string   `json:"kind"`
	Title      string   `json:"title"`
	Bytes      int      `json:"bytes"`
	Docs       int      `json:"docs,omitempty"`
	Headings   int      `json:"headings,omitempty"`
	Tables     int      `json:"tables,omitempty"`
	Refs       int      `json:"refs,omitempty"`
	HasMermaid bool     `json:"has_mermaid,omitempty"`
	Warnings   []string `json:"warnings"`
	Embed      bool     `json:"embed,omitempty"`
	LinkMode   string   `json:"link_mode,omitempty"`
}

// metaDiagram mirrors the diagram block of --meta=stderr.
type metaDiagram struct {
	Mode     string `json:"mode"`
	Baked    bool   `json:"baked"`
	Fallback bool   `json:"fallback"`
}

// metaPayload is the single-line JSON written to stderr by --meta=stderr.
type metaPayload struct {
	OK         bool        `json:"ok"`
	Command    string      `json:"command"`
	Version    string      `json:"version"`
	Kind       string      `json:"kind"`
	Title      string      `json:"title"`
	Bytes      int         `json:"bytes"`
	SHA256     string      `json:"sha256"`
	Warnings   []string    `json:"warnings"`
	HasMermaid bool        `json:"has_mermaid"`
	Headings   int         `json:"headings"`
	Tables     int         `json:"tables"`
	Docs       int         `json:"docs,omitempty"`
	Diagram    metaDiagram `json:"diagram"`
	Embed      bool        `json:"embed"`
	LinkMode   string      `json:"link_mode"`
	ElapsedMS  int64       `json:"elapsed_ms"`
}

func newMetaPayload(res *render.Result, embed bool, linkMode string, elapsed time.Duration) metaPayload {
	sum := sha256.Sum256(res.HTML)
	mode := res.DiagramMode
	if res.Kind == "dbml" {
		mode = "none"
	} else if mode == "" {
		mode = "auto"
	}
	return metaPayload{
		OK:         true,
		Command:    "render",
		Version:    md2x.Version,
		Kind:       res.Kind,
		Title:      res.Title,
		Bytes:      len(res.HTML),
		SHA256:     hex.EncodeToString(sum[:]),
		Warnings:   nonNil(res.Warnings),
		HasMermaid: res.HasMermaid,
		Headings:   res.Headings,
		Tables:     res.Tables,
		Diagram: metaDiagram{
			Mode:     mode,
			Baked:    res.DiagramBaked,
			Fallback: res.DiagramFallback,
		},
		Embed:     embed,
		LinkMode:  linkMode,
		ElapsedMS: elapsed.Milliseconds(),
	}
}

// parseByteSize accepts raw bytes or a binary/decimal unit suffix:
// "1048576", "512KiB", "8MiB", "16MB". Case-insensitive.
func parseByteSize(s string) (int64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, nil
	}
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i == 0 {
		return 0, fmt.Errorf("invalid size %q (want bytes or a KiB/MiB/GiB suffix)", s)
	}
	n, err := strconv.ParseInt(s[:i], 10, 64)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("invalid size %q", s)
	}
	var mult int64 = 1
	switch strings.ToLower(strings.TrimSpace(s[i:])) {
	case "", "b":
	case "kib":
		mult = 1 << 10
	case "mib":
		mult = 1 << 20
	case "gib":
		mult = 1 << 30
	case "tib":
		mult = 1 << 40
	case "kb":
		mult = 1000
	case "mb":
		mult = 1000 * 1000
	case "gb":
		mult = 1000 * 1000 * 1000
	case "tb":
		mult = 1000 * 1000 * 1000 * 1000
	default:
		return 0, fmt.Errorf("invalid size unit in %q (want B, KiB/MiB/GiB or KB/MB/GB)", s)
	}
	if n > math.MaxInt64/mult {
		return 0, fmt.Errorf("size %q is too large", s)
	}
	return n * mult, nil
}

// metaStderrRequested scans raw args so usage errors also honor --meta=stderr.
func metaStderrRequested(args []string) bool {
	for i, arg := range args {
		if arg == "--meta=stderr" || arg == "-meta=stderr" {
			return true
		}
		if (arg == "--meta" || arg == "-meta") && i+1 < len(args) && args[i+1] == "stderr" {
			return true
		}
	}
	return false
}

func cmdRender(args []string) int {
	start := time.Now()
	fs := newFlagSet("render")
	var (
		output    string
		theme     string
		template  string
		diagram   string
		title     string
		fullWidth bool
		jsonMode  bool
		sourceTyp string
		vars      kvFlag
		excludes  stringList

		embed      bool
		fragment   bool
		metaMode   string
		noConfig   bool
		rootDir    string
		strictRoot bool
		maxSize    string
		noNetwork  bool
		linkMode   string
	)
	fs.StringVar(&output, "o", "", "output HTML path, or - for stdout")
	fs.StringVar(&output, "output", "", "output HTML path, or - for stdout")
	fs.StringVar(&theme, "theme", "auto", "auto, light or dark")
	fs.StringVar(&template, "template", "", "template id or path (default: config or sample)")
	fs.StringVar(&diagram, "diagram", "auto", "auto, d2, svg or mermaid")
	fs.StringVar(&title, "title", "", "override the document title")
	fs.BoolVar(&fullWidth, "full-width", false, "remove the reading-width cap")
	fs.BoolVar(&jsonMode, "json", false, "print one JSON object")
	fs.StringVar(&sourceTyp, "type", "auto", "auto, markdown or dbml")
	fs.Var(&vars, "var", "template CSS variable override, key=value (repeatable)")
	fs.Var(&excludes, "exclude", "skip a file or directory when rendering a folder (repeatable)")
	fs.BoolVar(&embed, "embed", false, "render the host-embed page (no site chrome, bridge injected)")
	fs.BoolVar(&fragment, "fragment", false, "reserved for a later release")
	fs.StringVar(&metaMode, "meta", "off", "stderr: write one JSON metadata line to stderr, HTML to stdout")
	fs.BoolVar(&noConfig, "no-config", false, "ignore the user config file")
	fs.StringVar(&rootDir, "root", "", "bound local image and link resolution to this directory")
	fs.BoolVar(&strictRoot, "strict-root", false, "fail instead of warn on resources outside --root")
	fs.StringVar(&maxSize, "max-output", "", "output size cap (bytes, KiB/MiB/GiB, KB/MB/GB); 0 = unlimited")
	fs.BoolVar(&noNetwork, "no-network", false, "never fetch external resources")
	fs.StringVar(&linkMode, "link-mode", "", "html, or message for host-bridged local links")
	fs.Usage = func() {
		fmt.Fprintln(os.Stderr, `Usage: md2x render <file|dir> [flags]

A file renders to one HTML page. A directory is merged into a single
self-contained HTML file; the default output is <dir>.html.

Flags:
  -o, --output <path>   output path; "-" writes HTML to stdout
      --theme <name>    auto (default), light, dark
      --template <name> docs, catalog, paper, embed, or a path (default: config or sample)
      --diagram <mode>  auto (default), d2, svg or mermaid
      --title <text>    override the title
      --full-width      remove the reading-width cap
      --type <kind>     auto (default), markdown, dbml
      --var key=value   template CSS variable override (repeatable)
      --exclude <path>  skip a file/folder (or glob) when rendering a folder;
                        repeatable, relative to the input folder ("drafts/", "*.dbml")
      --json            print one JSON object

Embedded preview (for iframes):
      --embed           no top bar/brand/TOC/theme button; forced theme; postMessage bridge;
                        defaults to --link-mode=message and a 16 MiB output cap
      --meta stderr     keep stdout pure HTML, write one JSON metadata line to stderr
      --no-config       ignore ~/.config/md2x/config.toml and $MD2X_CONFIG
      --root <dir>      only read images/links inside dir; escapes are warnings
      --strict-root     turn root escapes into a root_escape error
      --max-output <n>  output cap ("0" = unlimited; 8MiB, 16MB, 1048576 also accepted)
      --no-network      never fetch external resources (URLs stay untouched)
      --link-mode <m>   html (default), or message to bridge local .md/.dbml links

Default output is the input path with a .html extension.
Defaults for --template/--theme come from ~/.config/md2x/config.toml; flags win.`)
	}
	metaStderr := metaStderrRequested(args)
	report := func(code int, err error) int {
		if metaStderr {
			emitStderrJSON(errorPayload("render", err))
			return code
		}
		if code == 2 {
			return flagError("render", jsonRequested(args), err)
		}
		return fail("render", jsonMode, err)
	}

	positional, err := parseFlags(fs, args)
	if err != nil {
		return report(2, err)
	}
	if len(positional) != 1 {
		return report(2, errors.New("exactly one input file is required"))
	}
	if fragment {
		return report(2, render.NewError(render.CodeUnsupported, "--fragment is not implemented in v1", nil))
	}
	switch strings.ToLower(strings.TrimSpace(metaMode)) {
	case "", "off":
		metaMode = "off"
	case "stderr":
		metaMode = "stderr"
	default:
		return report(2, fmt.Errorf("invalid --meta value %q (want stderr or off)", metaMode))
	}
	if metaMode == "stderr" && jsonMode {
		return report(2, errors.New("--meta=stderr cannot be combined with --json"))
	}
	if strictRoot && strings.TrimSpace(rootDir) == "" {
		return report(2, errors.New("--strict-root requires --root"))
	}
	if !noConfig {
		if err := applyConfigDefaults(fs, &template, &theme, &diagram); err != nil {
			return report(1, err)
		}
	}
	theme, err = normalizedTheme(theme)
	if err != nil {
		return report(2, err)
	}
	if embed {
		// An embedded page must look the same everywhere; auto resolves to light.
		if theme == "auto" {
			theme = "light"
		}
	}
	diagram, err = normalizedDiagram(diagram)
	if err != nil {
		return report(2, err)
	}
	mode, err := render.NormalizeLinkMode(linkMode)
	if err != nil {
		return report(2, err)
	}
	if embed && !flagWasSet(fs, "link-mode") {
		mode = render.LinkModeMessage
	}
	limit, err := parseByteSize(maxSize)
	if err != nil {
		return report(2, err)
	}
	if limit == 0 && embed && strings.TrimSpace(maxSize) == "" {
		limit = render.DefaultEmbedMaxSize
	}

	input := positional[0]
	if input != "-" {
		if info, statErr := os.Stat(input); statErr == nil && info.IsDir() {
			if embed {
				return report(2, errors.New("--embed requires a single file, not a directory"))
			}
			if strings.TrimSpace(rootDir) != "" || strictRoot {
				return report(2, errors.New("--root/--strict-root apply to single-file renders"))
			}
			if flagWasSet(fs, "link-mode") && mode == render.LinkModeMessage {
				return report(2, errors.New("--link-mode=message applies to single-file renders"))
			}
			return cmdAggregate(input, output, template, theme, diagram, title, fullWidth, jsonMode, vars, excludes, metaMode, limit)
		}
	}
	kind, err := detectKind(input, sourceTyp)
	if err != nil {
		return report(2, err)
	}
	if embed && kind == "dbml" {
		return report(1, render.NewError(render.CodeUnsupported, "--embed is not supported for DBML yet", map[string]string{"kind": "dbml"}))
	}
	if output == "" {
		if metaMode == "stderr" {
			output = "-"
		} else {
			output = defaultOutput(input, kind)
		}
	}
	if jsonMode && output == "-" {
		return report(2, errors.New("--json cannot be combined with stdout output"))
	}
	data, name, err := readInput(input, kind)
	if err != nil {
		return report(1, err)
	}
	opts := render.Options{
		Template:   template,
		Theme:      theme,
		Vars:       map[string]string(vars),
		FullWidth:  fullWidth,
		Title:      title,
		Diagram:    diagram,
		Embed:      embed,
		Fragment:   fragment,
		Root:       rootDir,
		StrictRoot: strictRoot,
		LinkMode:   mode,
		MaxOutput:  limit,
		NoNetwork:  noNetwork,
	}
	if input != "-" {
		opts.BaseDir = filepath.Dir(input)
	}
	res, err := render.Bytes(data, name, opts)
	if err != nil {
		return report(1, err)
	}
	if limit > 0 && int64(len(res.HTML)) > limit {
		return report(1, render.NewError(render.CodeOutputTooLarge,
			fmt.Sprintf("output is %d bytes, over the %d-byte limit", len(res.HTML), limit),
			map[string]string{"bytes": strconv.Itoa(len(res.HTML)), "limit": strconv.FormatInt(limit, 10)}))
	}
	if output == "-" {
		if _, err := os.Stdout.Write(res.HTML); err != nil {
			return report(1, err)
		}
	}
	if output != "-" {
		if err := writeHTML(output, res.HTML); err != nil {
			return report(1, err)
		}
	}
	absOutput := output
	if output != "-" {
		absOutput, _ = filepath.Abs(output)
	}
	if metaMode == "stderr" {
		emitStderrJSON(newMetaPayload(res, embed, mode, time.Since(start)))
		return 0
	}
	if jsonMode {
		payload := renderPayload{
			OK:         true,
			Command:    "render",
			Input:      inputLabel(input),
			Output:     absOutput,
			Kind:       res.Kind,
			Title:      res.Title,
			Bytes:      len(res.HTML),
			Headings:   res.Headings,
			Tables:     res.Tables,
			Refs:       res.Refs,
			HasMermaid: res.HasMermaid,
			Warnings:   nonNil(res.Warnings),
			Embed:      embed,
		}
		if embed {
			payload.LinkMode = mode
		}
		emitJSON(payload)
	} else if output != "-" {
		fmt.Println(absOutput)
	}
	return 0
}

func writeHTML(path string, data []byte) error {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return os.WriteFile(path, data, 0o644)
}

func nonNil(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

func inputLabel(input string) string {
	if input == "-" {
		return "<stdin>"
	}
	abs, err := filepath.Abs(input)
	if err != nil {
		return input
	}
	return abs
}

func cmdPreview(args []string) int {
	fs := newFlagSet("preview")
	var (
		theme     string
		template  string
		diagram   string
		title     string
		fullWidth bool
		jsonMode  bool
		noOpen    bool
		bundle    bool
		noBundle  bool
		vars      kvFlag
		excludes  stringList
	)
	fs.StringVar(&theme, "theme", "auto", "auto, light or dark")
	fs.StringVar(&template, "template", "", "template id or path (default: config or sample)")
	fs.StringVar(&diagram, "diagram", "auto", "auto, d2, svg or mermaid")
	fs.StringVar(&title, "title", "", "override the folder homepage title")
	fs.BoolVar(&fullWidth, "full-width", false, "remove the reading-width cap")
	fs.BoolVar(&jsonMode, "json", false, "print one JSON object")
	fs.BoolVar(&noOpen, "no-open", false, "do not launch the browser")
	fs.BoolVar(&bundle, "bundle", true, "merge a folder into one HTML page (default: config or true)")
	fs.BoolVar(&noBundle, "no-bundle", false, "render one HTML page per file instead of one bundle")
	fs.Var(&vars, "var", "template CSS variable override, key=value (repeatable)")
	fs.Var(&excludes, "exclude", "skip a file or directory when rendering a folder (repeatable)")
	fs.Usage = func() {
		fmt.Fprintln(os.Stderr, `Usage: md2x preview <file|dir> [flags]

Renders into a stable cache directory and opens the result in the browser.
A directory is merged into one self-contained index.html by default; pass
--no-bundle (or set bundle = false in the config) for one page per document.

Flags:
      --theme <name>    auto (default), light, dark
      --template <name> docs, catalog, paper, or a path (default: config or sample)
      --diagram <mode>  auto (default), d2, svg or mermaid
      --title <text>    override the folder homepage / page title
      --full-width      remove the reading-width cap
      --var key=value   template CSS variable override (repeatable)
      --exclude <path>  skip a file/folder (or glob); repeatable, relative to
                        the input folder ("drafts/", "*.dbml")
      --no-bundle       one page per document instead of one bundled page
      --no-open         render only; print the output path
      --json            print one JSON object (paths, pages, warnings)

Defaults for --template/--theme come from ~/.config/md2x/config.toml; flags win.`)
	}
	positional, err := parseFlags(fs, args)
	if err != nil {
		return flagError("preview", jsonRequested(args), err)
	}
	if len(positional) != 1 {
		return flagError("preview", jsonMode, errors.New("exactly one file or directory is required"))
	}
	if err := applyConfigDefaults(fs, &template, &theme, &diagram); err != nil {
		return fail("preview", jsonMode, err)
	}
	theme, err = normalizedTheme(theme)
	if err != nil {
		return flagError("preview", jsonMode, err)
	}
	diagram, err = normalizedDiagram(diagram)
	if err != nil {
		return flagError("preview", jsonMode, err)
	}
	if !flagWasSet(fs, "bundle") && !noBundle {
		cfg, _, err := config.Load()
		if err != nil {
			return fail("preview", jsonMode, err)
		}
		bundle = cfg.Bundle
	}
	bundle = bundle && !noBundle
	res, err := preview.Run(positional[0], preview.Options{
		Open:      !noOpen,
		Theme:     theme,
		Template:  template,
		Vars:      map[string]string(vars),
		FullWidth: fullWidth,
		Title:     title,
		Diagram:   diagram,
		Bundle:    bundle,
		Exclude:   excludes,
	})
	if err != nil {
		return fail("preview", jsonMode, err)
	}
	if jsonMode {
		payload := map[string]any{
			"ok":       true,
			"command":  "preview",
			"kind":     res.Kind,
			"input":    res.Input,
			"root":     res.Root,
			"output":   res.Output,
			"opened":   res.Opened,
			"pages":    res.Pages,
			"warnings": nonNil(res.Warnings),
		}
		if res.Kind == "bundle" {
			payload["docs"] = res.Docs
			payload["bytes"] = res.Bytes
		}
		emitJSON(payload)
		return 0
	}
	fmt.Println(res.Output)
	for _, warning := range res.Warnings {
		fmt.Fprintln(os.Stderr, "md2x preview: warning:", warning)
	}
	return 0
}

// cmdAggregate merges a folder into one self-contained HTML file. It reuses the
// render command's flags so "md2x render docs/ -o docs.html" is the obvious entry.
// aggregateMeta is the --meta=stderr payload for a folder bundle.
func aggregateMeta(res *render.AggregateResult, diagram string) metaPayload {
	sum := sha256.Sum256(res.HTML)
	fallback := res.HasMermaid
	mode := diagram
	if mode == "" {
		mode = "auto"
	}
	return metaPayload{
		OK: true, Command: "render", Version: md2x.Version, Kind: "bundle",
		Title: res.Title, Bytes: len(res.HTML), SHA256: hex.EncodeToString(sum[:]),
		Warnings: nonNil(res.Warnings), HasMermaid: res.HasMermaid,
		Headings: res.Headings, Docs: res.Docs,
		Diagram:  metaDiagram{Mode: mode, Fallback: fallback},
		LinkMode: render.LinkModeHTML,
	}
}

func cmdAggregate(input, output, template, theme, diagram, title string, fullWidth, jsonMode bool, vars kvFlag, excludes stringList, metaMode string, maxOutput int64) int {
	if output == "" {
		if metaMode == "stderr" {
			output = "-"
		} else {
			output = defaultBundleOutput(input)
		}
	}
	if jsonMode && output == "-" {
		return flagError("render", true, errors.New("--json cannot be combined with stdout output"))
	}
	res, err := render.Aggregate(input, render.AggregateOptions{
		Template:  template,
		Theme:     theme,
		Vars:      map[string]string(vars),
		FullWidth: fullWidth,
		Title:     title,
		Diagram:   diagram,
		Exclude:   excludes,
	})
	if err != nil {
		return fail("render", jsonMode, err)
	}
	if maxOutput > 0 && int64(len(res.HTML)) > maxOutput {
		return fail("render", jsonMode, render.NewError(render.CodeOutputTooLarge,
			fmt.Sprintf("output is %d bytes, over the %d-byte limit", len(res.HTML), maxOutput),
			map[string]string{"bytes": strconv.Itoa(len(res.HTML)), "limit": strconv.FormatInt(maxOutput, 10)}))
	}
	if output == "-" {
		if _, err := os.Stdout.Write(res.HTML); err != nil {
			return fail("render", jsonMode, err)
		}
		if metaMode == "stderr" {
			emitStderrJSON(aggregateMeta(res, diagram))
			return 0
		}
		if !jsonMode {
			return 0
		}
	}
	absOutput := output
	if output != "-" {
		if err := writeHTML(output, res.HTML); err != nil {
			return fail("render", jsonMode, err)
		}
		absOutput, _ = filepath.Abs(output)
	}
	if metaMode == "stderr" {
		emitStderrJSON(aggregateMeta(res, diagram))
		return 0
	}
	if jsonMode {
		emitJSON(renderPayload{
			OK:         true,
			Command:    "render",
			Input:      inputLabel(input),
			Output:     absOutput,
			Kind:       "bundle",
			Title:      res.Title,
			Bytes:      len(res.HTML),
			Docs:       res.Docs,
			Headings:   res.Headings,
			HasMermaid: res.HasMermaid,
			Warnings:   nonNil(res.Warnings),
		})
		return 0
	}
	if output != "-" {
		fmt.Println(absOutput)
	}
	return 0
}

func defaultBundleOutput(input string) string {
	clean := filepath.Clean(input)
	if clean == "." || clean == string(filepath.Separator) {
		return "bundle.html"
	}
	return clean + ".html"
}

// configCandidate is one search-order entry in the `config --json` payload.
type configCandidate struct {
	Path   string `json:"path"`
	Exists bool   `json:"exists"`
	Used   bool   `json:"used"`
}

func cmdConfig(args []string) int {
	fs := newFlagSet("config")
	jsonMode := fs.Bool("json", false, "print one JSON object")
	fs.Usage = func() {
		fmt.Fprintln(os.Stderr, `Usage: md2x config [--json]

Shows which config file md2x reads, the value of every supported key, whether
each value came from the file or the built-in default, and the search order.
--json prints one machine-readable object.`)
	}
	positional, err := parseFlags(fs, args)
	if err != nil {
		return flagError("config", jsonRequested(args), err)
	}
	if len(positional) > 0 {
		return flagError("config", *jsonMode, errors.New("config takes no arguments"))
	}

	report, err := config.Inspect()
	if err != nil {
		return fail("config", *jsonMode, err)
	}
	cfg := report.Config

	template := strings.TrimSpace(cfg.Template)
	theme := strings.TrimSpace(cfg.Theme)
	if theme == "" {
		theme = "auto"
	}
	diagram := strings.TrimSpace(cfg.Diagram)
	if diagram == "" {
		diagram = "auto"
	}
	source := func(key string) string {
		if cfg.Present[key] {
			return "file"
		}
		return "default"
	}

	if *jsonMode {
		candidates := make([]configCandidate, 0, len(report.Candidates))
		for _, c := range report.Candidates {
			candidates = append(candidates, configCandidate{Path: c.Path, Exists: c.Exists, Used: c.Path == report.Path})
		}
		emitJSON(map[string]any{
			"ok":      true,
			"command": "config",
			"file":    report.Path,
			"found":   report.Path != "",
			"values": map[string]any{
				"template": template,
				"theme":    theme,
				"diagram":  diagram,
				"bundle":   cfg.Bundle,
			},
			"sources": map[string]string{
				"template": source("template"),
				"theme":    source("theme"),
				"diagram":  source("diagram"),
				"bundle":   source("bundle"),
			},
			"candidates": candidates,
		})
		return 0
	}

	if report.Path != "" {
		fmt.Printf("config file: %s\n", report.Path)
	} else {
		fmt.Println("config file: (none; built-in defaults)")
	}
	if template == "" {
		fmt.Printf("  %-8s = (unset: sample for a file, catalog for a folder)  [%s]\n", "template", source("template"))
	} else {
		fmt.Printf("  %-8s = %-12q [%s]\n", "template", template, source("template"))
	}
	fmt.Printf("  %-8s = %-12q [%s]\n", "theme", theme, source("theme"))
	fmt.Printf("  %-8s = %-12q [%s]\n", "diagram", diagram, source("diagram"))
	fmt.Printf("  %-8s = %-12v [%s]\n", "bundle", cfg.Bundle, source("bundle"))

	fmt.Println("\nsearch order (first existing file wins):")
	for _, c := range report.Candidates {
		mark := " "
		if c.Path == report.Path {
			mark = "*"
		}
		state := ""
		if !c.Exists {
			state = "  (missing)"
		}
		fmt.Printf("  %s %s%s\n", mark, c.Path, state)
	}
	fmt.Println("\nCommand-line flags still override these values.")
	return 0
}

func cmdTemplates(args []string) int {
	fs := newFlagSet("templates")
	jsonMode := fs.Bool("json", false, "print one JSON object")
	fs.Usage = func() {
		fmt.Fprintln(os.Stderr, "Usage: md2x templates [--json]")
	}
	if _, err := parseFlags(fs, args); err != nil {
		return flagError("templates", jsonRequested(args), err)
	}
	list, err := render.ListTemplates()
	if err != nil {
		return fail("templates", *jsonMode, err)
	}
	if *jsonMode {
		emitJSON(map[string]any{"ok": true, "command": "templates", "templates": list})
		return 0
	}
	fmt.Printf("%-10s %-18s %s\n", "ID", "NAME", "DESCRIPTION")
	for _, t := range list {
		fmt.Printf("%-10s %-18s %s\n", t.ID, t.Name, t.Description)
	}
	return 0
}

func cmdCapabilities(args []string) int {
	fs := newFlagSet("capabilities")
	jsonMode := fs.Bool("json", false, "print one JSON object")
	fs.Usage = func() {
		fmt.Fprintln(os.Stderr, `Usage: md2x capabilities [--json]

Reports the features, built-in templates, protocol version and built-in limits
of this binary so a host can probe capabilities instead of parsing versions.
Does not read the user config or render anything.`)
	}
	positional, err := parseFlags(fs, args)
	if err != nil {
		return flagError("capabilities", jsonRequested(args), err)
	}
	if len(positional) > 0 {
		return flagError("capabilities", *jsonMode, errors.New("capabilities takes no arguments"))
	}
	features := map[string]bool{
		"render":            true,
		"preview":           true,
		"pdf":               true,
		"dbml":              true,
		"embed":             true,
		"meta_stderr":       true,
		"no_config":         true,
		"root":              true,
		"strict_root":       true,
		"max_output":        true,
		"no_network":        true,
		"link_mode_message": true,
		"fragment":          false,
		"sanitize":          false,
		"serve":             false,
	}
	limits := map[string]int64{
		"max_image_bytes":  render.MaxImageBytes,
		"max_output_bytes": render.DefaultEmbedMaxSize,
	}
	if *jsonMode {
		emitJSON(map[string]any{
			"ok":             true,
			"command":        "capabilities",
			"version":        md2x.Version,
			"go":             runtime.Version(),
			"platform":       runtime.GOOS + "/" + runtime.GOARCH,
			"bridge_version": render.BridgeVersion,
			"features":       features,
			"templates":      render.BuiltinTemplates(),
			"diagram_modes":  []string{"auto", "d2", "svg", "mermaid"},
			"limits":         limits,
		})
		return 0
	}
	fmt.Printf("md2x %s (%s %s)\n", md2x.Version, runtime.GOOS, runtime.GOARCH)
	fmt.Printf("bridge protocol: v%d\n", render.BridgeVersion)
	fmt.Println("templates:", strings.Join(render.BuiltinTemplates(), ", "))
	fmt.Println("diagram modes: auto, d2, svg, mermaid")
	fmt.Printf("limits: image %d bytes, embed output %d bytes\n", render.MaxImageBytes, render.DefaultEmbedMaxSize)
	fmt.Println("features:")
	for _, name := range []string{"render", "preview", "pdf", "dbml", "embed", "meta_stderr", "no_config", "root", "strict_root", "max_output", "no_network", "link_mode_message", "fragment", "sanitize", "serve"} {
		fmt.Printf("  %-18s %v\n", name, features[name])
	}
	return 0
}

func cmdVersion(args []string) int {
	fs := newFlagSet("version")
	jsonMode := fs.Bool("json", false, "print one JSON object")
	if _, err := parseFlags(fs, args); err != nil {
		return flagError("version", jsonRequested(args), err)
	}
	if *jsonMode {
		emitJSON(map[string]any{"ok": true, "version": md2x.Version, "goos": runtime.GOOS, "goarch": runtime.GOARCH})
		return 0
	}
	fmt.Println("md2x " + md2x.Version)
	return 0
}

func cmdSkill(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, `Usage: md2x skill <show|install> [flags]

  show      print the embedded SKILL.md
  install   install it under <skills-root>/mdx (default ~/.agents/skills)`)
		return 2
	}
	sub := args[0]
	switch sub {
	case "show":
		return skillShow(args[1:])
	case "install":
		return skillInstall(args[1:])
	default:
		fmt.Fprintf(os.Stderr, "md2x skill: unknown subcommand %q (want show or install)\n", sub)
		return 2
	}
}

func skillShow(args []string) int {
	fs := newFlagSet("skill show")
	jsonMode := fs.Bool("json", false, "print one JSON object")
	fs.Usage = func() { fmt.Fprintln(os.Stderr, "Usage: md2x skill show [--json]") }
	if _, err := parseFlags(fs, args); err != nil {
		return flagError("skill", jsonRequested(args), err)
	}
	data, err := skillArtifact()
	if err != nil {
		return fail("skill", *jsonMode, err)
	}
	if *jsonMode {
		emitJSON(map[string]any{"ok": true, "command": "skill", "content": string(data), "version": md2x.Version})
		return 0
	}
	_, _ = os.Stdout.Write(data)
	return 0
}

// skillArtifact is the embedded skill with the running version written into
// its frontmatter metadata, so the installed copy records which md2x made it.
func skillArtifact() ([]byte, error) {
	data, err := md2x.Assets.ReadFile("skills/mdx/SKILL.md")
	if err != nil {
		return nil, err
	}
	return skill.WithVersion(data, md2x.Version), nil
}

// installSkillFile writes the skill under dir unless the installed copy is
// newer than this binary. It returns the installed path, the version found in
// the existing copy, and whether the write was skipped to protect it.
func installSkillFile(dir string, force bool) (string, string, bool, error) {
	data, err := skillArtifact()
	if err != nil {
		return "", "", false, err
	}
	path := filepath.Join(dir, "mdx", "SKILL.md")
	if existing, readErr := os.ReadFile(path); readErr == nil && !force {
		if installed := skill.VersionOf(existing); installed != "" && skill.Compare(installed, md2x.Version) > 0 {
			return path, installed, true, nil
		}
	}
	if err := writeHTML(path, data); err != nil {
		return path, "", false, err
	}
	return path, "", false, nil
}

func skillInstall(args []string) int {
	fs := newFlagSet("skill install")
	var dir string
	jsonMode := fs.Bool("json", false, "print one JSON object")
	force := fs.Bool("force", false, "overwrite an installed skill from a newer md2x")
	fs.StringVar(&dir, "dir", "", "skills root (default ~/.agents/skills)")
	fs.Usage = func() {
		fmt.Fprintln(os.Stderr, "Usage: md2x skill install [--dir <skills-root>] [--force] [--json]")
	}
	if _, err := parseFlags(fs, args); err != nil {
		return flagError("skill", jsonRequested(args), err)
	}
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return fail("skill", *jsonMode, err)
		}
		dir = filepath.Join(home, ".agents", "skills")
	}
	path, installed, skipped, err := installSkillFile(dir, *force)
	if err != nil {
		return fail("skill", *jsonMode, err)
	}
	abs, _ := filepath.Abs(path)
	if skipped {
		if *jsonMode {
			emitJSON(map[string]any{
				"ok":                true,
				"command":           "skill",
				"installed":         abs,
				"skipped":           true,
				"installed_version": installed,
				"version":           md2x.Version,
			})
			return 0
		}
		fmt.Fprintf(os.Stderr, "md2x skill: %s is v%s, newer than this md2x (v%s); pass --force to overwrite\n", abs, installed, md2x.Version)
		return 0
	}
	if *jsonMode {
		emitJSON(map[string]any{"ok": true, "command": "skill", "installed": abs, "version": md2x.Version})
		return 0
	}
	fmt.Println(abs)
	return 0
}
