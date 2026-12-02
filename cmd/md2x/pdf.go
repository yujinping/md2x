package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/yujinping/md2x/internal/pdf"
	"github.com/yujinping/md2x/internal/render"
)

// pdfDoc is one rendered document waiting to be printed.
type pdfDoc struct {
	HTML       []byte
	Title      string
	Kind       string
	Docs       int
	Headings   int
	Tables     int
	Refs       int
	HasMermaid bool
	Warnings   []string
}

func cmdPDF(args []string) int {
	fs := newFlagSet("pdf")
	var (
		output    string
		theme     string
		template  string
		diagram   string
		title     string
		sourceTyp string
		paper     string
		chrome    string
		timeout   int
		fullWidth bool
		landscape bool
		noOutline bool
		noTagged  bool
		jsonMode  bool
		check     bool
		vars      kvFlag
		excludes  stringList
	)
	fs.StringVar(&output, "o", "", "output PDF path, or - for stdout")
	fs.StringVar(&output, "output", "", "output PDF path, or - for stdout")
	fs.StringVar(&theme, "theme", "auto", "auto, light or dark")
	fs.StringVar(&template, "template", "", "template id or path (default: config or sample)")
	fs.StringVar(&diagram, "diagram", "auto", "auto, d2, svg or mermaid")
	fs.StringVar(&title, "title", "", "override the document title")
	fs.StringVar(&sourceTyp, "type", "auto", "auto, markdown or dbml")
	fs.StringVar(&paper, "paper", "auto", "auto, A3, A4, A5, B5, Letter, Legal, Tabloid or 210x297 (mm)")
	fs.StringVar(&chrome, "chrome", "", "path to a Chromium-based browser (default: auto-detect)")
	fs.IntVar(&timeout, "timeout", 90, "conversion timeout in seconds")
	fs.BoolVar(&fullWidth, "full-width", false, "remove the reading-width cap")
	fs.BoolVar(&landscape, "landscape", false, "print in landscape orientation")
	fs.BoolVar(&noOutline, "no-outline", false, "do not embed the heading tree as PDF bookmarks")
	fs.BoolVar(&noTagged, "no-tagged", false, "do not tag the PDF for accessibility")
	fs.BoolVar(&check, "check", false, "only report the browser that would be used")
	fs.BoolVar(&jsonMode, "json", false, "print one JSON object")
	fs.Var(&vars, "var", "template CSS variable override, key=value (repeatable)")
	fs.Var(&excludes, "exclude", "skip a file or directory when rendering a folder (repeatable)")
	fs.Usage = func() {
		fmt.Fprintln(os.Stderr, `Usage: md2x pdf <file|dir> [flags]

Prints the rendered document to PDF with a locally installed Chromium-based
browser (Chrome, Edge, Brave or Chromium). The PDF keeps the HTML layout,
coloured emoji, clickable in-page TOC links, a document outline built from the
heading tree, and accessibility tags. A directory is merged into one PDF.

Flags:
  -o, --output <path>   output path; "-" writes the PDF to stdout
      --paper <name>    auto (default -> A4), A3, A4, A5, B5, Letter, Legal,
                        Tabloid, or an explicit 210x297 in millimetres
      --landscape       landscape orientation
      --no-outline      skip the PDF bookmarks
      --no-tagged       skip the accessibility structure tree
      --chrome <path>   browser executable (default: auto-detect, or MD2X_CHROME)
      --timeout <sec>   overall timeout (default 90)
      --theme <name>    auto (default), light, dark
      --template <name> docs, catalog, paper, or a path (default: config or sample)
      --diagram <mode>  auto (default), d2, svg or mermaid
      --title <text>    override the document title
      --full-width      remove the reading-width cap
      --type <kind>     auto (default), markdown, dbml
      --var key=value   template CSS variable override (repeatable)
      --exclude <path>  skip a file/folder (or glob) when rendering a folder;
                        repeatable, relative to the input folder
      --check           print the detected browser and exit
      --json            print one JSON object

Safari and Firefox cannot print PDF unattended; installing Chrome, Edge, Brave
or Chromium is required. Default output is the input path with a .pdf extension.`)
	}
	positional, err := parseFlags(fs, args)
	if err != nil {
		return flagError("pdf", jsonRequested(args), err)
	}
	if check {
		return pdfCheck(chrome, jsonMode)
	}
	if len(positional) != 1 {
		return flagError("pdf", jsonMode, errors.New("exactly one input file or directory is required"))
	}
	if err := applyConfigDefaults(fs, &template, &theme, &diagram); err != nil {
		return fail("pdf", jsonMode, err)
	}
	theme, err = normalizedTheme(theme)
	if err != nil {
		return flagError("pdf", jsonMode, err)
	}
	diagram, err = normalizedDiagram(diagram)
	if err != nil {
		return flagError("pdf", jsonMode, err)
	}
	if timeout <= 0 {
		return flagError("pdf", jsonMode, errors.New("--timeout must be positive"))
	}

	input := positional[0]
	doc, err := buildPDFDoc(input, sourceTyp, template, theme, diagram, title, fullWidth, vars, excludes)
	if err != nil {
		return fail("pdf", jsonMode, err)
	}

	paperName := paper
	if strings.EqualFold(strings.TrimSpace(paperName), "auto") {
		paperName = pdf.DefaultPaper
	}
	if _, err := pdf.ParsePaper(paperName, landscape); err != nil {
		return flagError("pdf", jsonMode, err)
	}

	absOutput := "-"
	if output == "" {
		output = defaultPDFOutput(input)
	}
	if jsonMode && output == "-" {
		return flagError("pdf", true, errors.New("--json cannot be combined with stdout output"))
	}

	res, err := pdf.Convert(context.Background(), doc.HTML, pdf.Options{
		Browser:   chrome,
		Paper:     paperName,
		Landscape: landscape,
		Outline:   !noOutline,
		Tagged:    !noTagged,
		Timeout:   time.Duration(timeout) * time.Second,
	})
	if err != nil {
		return fail("pdf", jsonMode, err)
	}

	if output == "-" {
		if _, err := os.Stdout.Write(res.Bytes); err != nil {
			return fail("pdf", jsonMode, err)
		}
	} else if err := writeFile(output, res.Bytes); err != nil {
		return fail("pdf", jsonMode, err)
	} else {
		absOutput, _ = filepath.Abs(output)
	}

	warnings := append(append([]string{}, doc.Warnings...), res.Warnings...)
	if jsonMode {
		payload := map[string]any{
			"ok":          true,
			"command":     "pdf",
			"input":       inputLabel(input),
			"output":      absOutput,
			"kind":        doc.Kind,
			"title":       doc.Title,
			"bytes":       len(res.Bytes),
			"pages":       res.Pages,
			"browser":     res.Browser,
			"paper":       res.Paper.CSS(),
			"outline":     res.Outline,
			"tagged":      res.Tagged,
			"headings":    doc.Headings,
			"has_mermaid": doc.HasMermaid,
			"seconds":     roundSeconds(res.Duration),
			"warnings":    nonNil(warnings),
		}
		if doc.Docs > 0 {
			payload["docs"] = doc.Docs
		}
		emitJSON(payload)
		return 0
	}
	for _, warning := range warnings {
		fmt.Fprintln(os.Stderr, "md2x pdf: warning:", warning)
	}
	if output != "-" {
		fmt.Println(absOutput)
	}
	return 0
}

func pdfCheck(chrome string, jsonMode bool) int {
	browser, err := pdf.FindBrowser(chrome)
	if err != nil {
		if jsonMode {
			emitJSON(map[string]any{"ok": false, "command": "pdf", "error": err.Error()})
			return 1
		}
		fmt.Fprintf(os.Stderr, "md2x pdf: %v\n", err)
		return 1
	}
	if jsonMode {
		emitJSON(map[string]any{"ok": true, "command": "pdf", "browser": browser})
		return 0
	}
	fmt.Println(browser)
	return 0
}

// buildPDFDoc runs the same render pipeline as "md2x render" without writing
// the intermediate HTML.
func buildPDFDoc(input, sourceTyp, template, theme, diagram, title string, fullWidth bool, vars kvFlag, excludes stringList) (*pdfDoc, error) {
	if input != "-" {
		if info, err := os.Stat(input); err == nil && info.IsDir() {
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
				return nil, err
			}
			return &pdfDoc{
				HTML:       res.HTML,
				Title:      res.Title,
				Kind:       "bundle",
				Docs:       res.Docs,
				Headings:   res.Headings,
				HasMermaid: res.HasMermaid,
				Warnings:   res.Warnings,
			}, nil
		}
	}
	kind, err := detectKind(input, sourceTyp)
	if err != nil {
		return nil, err
	}
	data, name, err := readInput(input, kind)
	if err != nil {
		return nil, err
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
		return nil, err
	}
	return &pdfDoc{
		HTML:       res.HTML,
		Title:      res.Title,
		Kind:       res.Kind,
		Headings:   res.Headings,
		Tables:     res.Tables,
		Refs:       res.Refs,
		HasMermaid: res.HasMermaid,
		Warnings:   res.Warnings,
	}, nil
}

func defaultPDFOutput(input string) string {
	if input == "-" {
		return "-"
	}
	ext := filepath.Ext(input)
	if ext == "" {
		return input + ".pdf"
	}
	return strings.TrimSuffix(input, ext) + ".pdf"
}

func writeFile(path string, data []byte) error {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return os.WriteFile(path, data, 0o644)
}

func roundSeconds(d time.Duration) float64 {
	return float64(d.Round(time.Millisecond)) / float64(time.Second)
}
