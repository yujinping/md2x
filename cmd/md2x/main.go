// Command md2x renders Markdown and DBML into self-contained HTML.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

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

func flagError(command string, jsonMode bool, err error) int {
	if jsonMode {
		emitJSON(map[string]any{"ok": false, "command": command, "error": err.Error()})
	} else {
		fmt.Fprintf(os.Stderr, "md2x %s: %v\n", command, err)
	}
	return 2
}

func fail(command string, jsonMode bool, err error) int {
	if jsonMode {
		emitJSON(map[string]any{"ok": false, "command": command, "error": err.Error()})
	} else {
		fmt.Fprintf(os.Stderr, "md2x %s: %v\n", command, err)
	}
	return 1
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
}

func cmdRender(args []string) int {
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
	fs.Usage = func() {
		fmt.Fprintln(os.Stderr, `Usage: md2x render <file|dir> [flags]

A file renders to one HTML page. A directory is merged into a single
self-contained HTML file; the default output is <dir>.html.

Flags:
  -o, --output <path>   output path; "-" writes HTML to stdout
      --theme <name>    auto (default), light, dark
      --template <name> docs, catalog, paper, or a path (default: config or sample)
      --diagram <mode>  auto (default), d2, svg or mermaid
      --title <text>    override the title
      --full-width      remove the reading-width cap
      --type <kind>     auto (default), markdown, dbml
      --var key=value   template CSS variable override (repeatable)
      --exclude <path>  skip a file/folder (or glob) when rendering a folder;
                        repeatable, relative to the input folder ("drafts/", "*.dbml")
      --json            print one JSON object

Default output is the input path with a .html extension.
Defaults for --template/--theme come from ~/.config/md2x/config.toml; flags win.`)
	}
	positional, err := parseFlags(fs, args)
	if err != nil {
		return flagError("render", jsonRequested(args), err)
	}
	if len(positional) != 1 {
		return flagError("render", jsonMode, errors.New("exactly one input file is required"))
	}
	if err := applyConfigDefaults(fs, &template, &theme, &diagram); err != nil {
		return fail("render", jsonMode, err)
	}
	theme, err = normalizedTheme(theme)
	if err != nil {
		return flagError("render", jsonMode, err)
	}
	diagram, err = normalizedDiagram(diagram)
	if err != nil {
		return flagError("render", jsonMode, err)
	}
	input := positional[0]
	if input != "-" {
		if info, statErr := os.Stat(input); statErr == nil && info.IsDir() {
			return cmdAggregate(input, output, template, theme, diagram, title, fullWidth, jsonMode, vars, excludes)
		}
	}
	kind, err := detectKind(input, sourceTyp)
	if err != nil {
		return flagError("render", jsonMode, err)
	}
	if output == "" {
		output = defaultOutput(input, kind)
	}
	if jsonMode && output == "-" {
		return flagError("render", true, errors.New("--json cannot be combined with stdout output"))
	}
	data, name, err := readInput(input, kind)
	if err != nil {
		return fail("render", jsonMode, err)
	}
	opts := render.Options{
		Template:  template,
		Theme:     theme,
		Vars:      map[string]string(vars),
		FullWidth: fullWidth,
		Title:     title,
		Diagram:   diagram,
	}
	if input != "-" {
		opts.BaseDir = filepath.Dir(input)
	}
	res, err := render.Bytes(data, name, opts)
	if err != nil {
		return fail("render", jsonMode, err)
	}
	if output == "-" {
		if _, err := os.Stdout.Write(res.HTML); err != nil {
			return fail("render", jsonMode, err)
		}
		if !jsonMode {
			return 0
		}
	}
	if output != "-" {
		if err := writeHTML(output, res.HTML); err != nil {
			return fail("render", jsonMode, err)
		}
	}
	absOutput := output
	if output != "-" {
		absOutput, _ = filepath.Abs(output)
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
func cmdAggregate(input, output, template, theme, diagram, title string, fullWidth, jsonMode bool, vars kvFlag, excludes stringList) int {
	if output == "" {
		output = defaultBundleOutput(input)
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
	if output == "-" {
		if _, err := os.Stdout.Write(res.HTML); err != nil {
			return fail("render", jsonMode, err)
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
