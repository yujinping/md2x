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
	"github.com/yujinping/md2x/internal/preview"
	"github.com/yujinping/md2x/internal/render"
)

const usageText = `md2x — Markdown / DBML to self-contained HTML

Usage:
  md2x render <input> [flags]
  md2x preview <file|dir> [flags]
  md2x templates [--json]
  md2x skill <show|install> [flags]
  md2x version [--json]
  md2x help

Run "md2x <command> -h" for command flags.

Examples:
  md2x render README.md
  md2x render schema.dbml -o schema.html --theme dark
  md2x preview docs/ --json --no-open
  md2x preview README.md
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
	case "preview":
		return cmdPreview(args[1:])
	case "templates":
		return cmdTemplates(args[1:])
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
		title     string
		fullWidth bool
		jsonMode  bool
		sourceTyp string
		vars      kvFlag
	)
	fs.StringVar(&output, "o", "", "output HTML path, or - for stdout")
	fs.StringVar(&output, "output", "", "output HTML path, or - for stdout")
	fs.StringVar(&theme, "theme", "auto", "auto, light or dark")
	fs.StringVar(&template, "template", "", "sample, docs, paper, or a template path")
	fs.StringVar(&title, "title", "", "override the document title")
	fs.BoolVar(&fullWidth, "full-width", false, "remove the reading-width cap")
	fs.BoolVar(&jsonMode, "json", false, "print one JSON object")
	fs.StringVar(&sourceTyp, "type", "auto", "auto, markdown or dbml")
	fs.Var(&vars, "var", "template CSS variable override, key=value (repeatable)")
	fs.Usage = func() {
		fmt.Fprintln(os.Stderr, `Usage: md2x render <input> [flags]

Flags:
  -o, --output <path>   output path; "-" writes HTML to stdout
      --theme <name>    auto (default), light, dark
      --template <name> sample (default), docs, paper, or a path
      --title <text>    override the title
      --full-width      remove the reading-width cap
      --type <kind>     auto (default), markdown, dbml
      --var key=value   template CSS variable override (repeatable)
      --json            print one JSON object

Default output is the input path with a .html extension.`)
	}
	positional, err := parseFlags(fs, args)
	if err != nil {
		return flagError("render", jsonRequested(args), err)
	}
	if len(positional) != 1 {
		return flagError("render", jsonMode, errors.New("exactly one input file is required"))
	}
	theme, err = normalizedTheme(theme)
	if err != nil {
		return flagError("render", jsonMode, err)
	}
	input := positional[0]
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
		title     string
		fullWidth bool
		jsonMode  bool
		noOpen    bool
		vars      kvFlag
	)
	fs.StringVar(&theme, "theme", "auto", "auto, light or dark")
	fs.StringVar(&template, "template", "", "sample, docs, paper, or a template path")
	fs.StringVar(&title, "title", "", "override the folder homepage title")
	fs.BoolVar(&fullWidth, "full-width", false, "remove the reading-width cap")
	fs.BoolVar(&jsonMode, "json", false, "print one JSON object")
	fs.BoolVar(&noOpen, "no-open", false, "do not launch the browser")
	fs.Var(&vars, "var", "template CSS variable override, key=value (repeatable)")
	fs.Usage = func() {
		fmt.Fprintln(os.Stderr, `Usage: md2x preview <file|dir> [flags]

Renders into a stable cache directory and opens the result in the browser.
A directory gets a static index.html listing every .md and .dbml page, or the
rendered README.md when one sits at the directory root.

Flags:
      --theme <name>    auto (default), light, dark
      --template <name> sample (default), docs, paper, or a path
      --title <text>    override the folder homepage / page title
      --full-width      remove the reading-width cap
      --var key=value   template CSS variable override (repeatable)
      --no-open         render only; print the output path
      --json            print one JSON object (paths, pages, warnings)`)
	}
	positional, err := parseFlags(fs, args)
	if err != nil {
		return flagError("preview", jsonRequested(args), err)
	}
	if len(positional) != 1 {
		return flagError("preview", jsonMode, errors.New("exactly one file or directory is required"))
	}
	theme, err = normalizedTheme(theme)
	if err != nil {
		return flagError("preview", jsonMode, err)
	}
	res, err := preview.Run(positional[0], preview.Options{
		Open:      !noOpen,
		Theme:     theme,
		Template:  template,
		Vars:      map[string]string(vars),
		FullWidth: fullWidth,
		Title:     title,
	})
	if err != nil {
		return fail("preview", jsonMode, err)
	}
	if jsonMode {
		emitJSON(map[string]any{
			"ok":       true,
			"command":  "preview",
			"kind":     res.Kind,
			"input":    res.Input,
			"root":     res.Root,
			"output":   res.Output,
			"opened":   res.Opened,
			"pages":    res.Pages,
			"warnings": nonNil(res.Warnings),
		})
		return 0
	}
	fmt.Println(res.Output)
	for _, warning := range res.Warnings {
		fmt.Fprintln(os.Stderr, "md2x preview: warning:", warning)
	}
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
  install   install it under <skills-root>/md2x (default ~/.agents/skills)`)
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
	data, err := md2x.Assets.ReadFile("skills/md2x/SKILL.md")
	if err != nil {
		return fail("skill", *jsonMode, err)
	}
	if *jsonMode {
		emitJSON(map[string]any{"ok": true, "command": "skill", "content": string(data)})
		return 0
	}
	_, _ = os.Stdout.Write(data)
	return 0
}

func skillInstall(args []string) int {
	fs := newFlagSet("skill install")
	var dir string
	jsonMode := fs.Bool("json", false, "print one JSON object")
	fs.StringVar(&dir, "dir", "", "skills root (default ~/.agents/skills)")
	fs.Usage = func() {
		fmt.Fprintln(os.Stderr, "Usage: md2x skill install [--dir <skills-root>] [--json]")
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
	data, err := md2x.Assets.ReadFile("skills/md2x/SKILL.md")
	if err != nil {
		return fail("skill", *jsonMode, err)
	}
	path := filepath.Join(dir, "md2x", "SKILL.md")
	if err := writeHTML(path, data); err != nil {
		return fail("skill", *jsonMode, err)
	}
	abs, _ := filepath.Abs(path)
	if *jsonMode {
		emitJSON(map[string]any{"ok": true, "command": "skill", "installed": abs})
		return 0
	}
	fmt.Println(abs)
	return 0
}
