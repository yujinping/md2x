package render

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"fmt"
	"html"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	cjkfriendly "github.com/tats-u/goldmark-cjk-friendly"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	ghtml "github.com/yuin/goldmark/renderer/html"
	md2x "github.com/yujinping/md2x"
	"gopkg.in/yaml.v3"
)

var (
	frontMatterRE = regexp.MustCompile(`(?s)\A---\r?\n(.*?)\r?\n---\r?\n?`)
	mermaidRE     = regexp.MustCompile(`(?s)<pre><code class="language-mermaid">(.*?)</code></pre>`)
	mermaidDivRE  = regexp.MustCompile(`(?s)<div class="mermaid">(.*?)</div>`)
	imgRE         = regexp.MustCompile(`(?s)<img\b([^>]*?)\bsrc=(["'])(.*?)["']([^>]*)>`)
	mdLinkRE      = regexp.MustCompile(`(?i)(<a\b[^>]*?\bhref=["'])([^"'#?]+)(\.(?:md|markdown|dbml))((?:[?#][^"']*)?)(["'])`)
	leadingH1RE   = regexp.MustCompile(`(?s)\A\s*<h1[^>]*>(.*?)</h1>`)
)

// bodyResult is the document body before it is placed into a template. The
// folder aggregator uses it directly; single-file rendering wraps it next.
type bodyResult struct {
	HTML            string
	Title           string
	HasMermaid      bool
	HasBakedDiagram bool
	Warnings        []string
	LeadingText     string
	LeadingEnd      int
	Source          string
}

// Markdown renders Markdown bytes into a complete, self-contained HTML file.
// name is used for the title fallback and, when BaseDir is empty, to resolve
// relative assets.
func Markdown(src []byte, name string, opts Options) (*Result, error) {
	linkMode, err := effectiveLinkMode(opts)
	if err != nil {
		return nil, err
	}
	doc, err := convertBody(src, name, opts)
	if err != nil {
		return nil, err
	}
	out := doc.HTML
	title := doc.Title
	hasMermaid := doc.HasMermaid
	warnings := doc.Warnings

	templateSpec := opts.Template
	if opts.Embed && strings.TrimSpace(templateSpec) == "" {
		templateSpec = "embed"
	}
	tpl, err := LoadTemplate(templateSpec)
	if err != nil {
		return nil, err
	}
	// The built-in templates print {{TITLE}} above the body. Drop a leading H1
	// that merely repeats it, otherwise the page shows the same title twice.
	if !opts.Embed && doc.LeadingEnd > 0 && strings.Contains(tpl.HTML, "{{TITLE}}") && sameHeading(doc.LeadingText, title) {
		out = strings.TrimLeft(out[doc.LeadingEnd:], "\r\n\t ")
	}
	if doc.HasBakedDiagram {
		out = diagramCSS + out
	}

	out, toc, headings := buildTOC(out)

	docPath := opts.SourcePath
	if docPath == "" && name != "" && name != "-" {
		docPath = filepath.Base(name)
	}

	theme := opts.Theme
	if opts.Embed {
		theme = embedTheme(opts.Theme)
	}
	to := TemplateOptions{
		Title:      title,
		DocPath:    docPath,
		Theme:      theme,
		FullWidth:  opts.FullWidth,
		Vars:       opts.Vars,
		TOC:        toc,
		DocTree:    opts.DocTree,
		HasMermaid: hasMermaid,
		Embed:      opts.Embed,
	}
	if opts.Embed {
		to.Bridge = bridgeScript(md2x.Version, theme, linkMode)
	}
	if hasMermaid {
		js, elk, err := mermaidJS(doc.Source)
		if err != nil {
			warnings = append(warnings, "mermaid runtime unavailable: "+err.Error())
			// Leave the original fenced block visible rather than a blank div.
			out = mermaidDivRE.ReplaceAllString(out, `<pre><code class="language-mermaid">$1</code></pre>`)
			to.HasMermaid = false
		} else {
			to.MermaidJS = js
			to.MermaidELK = elk
		}
	}

	full, fillWarnings, err := FillTemplate(tpl, out, to)
	if err != nil {
		return nil, err
	}
	warnings = append(warnings, fillWarnings...)
	return &Result{
		HTML:            []byte(full),
		Title:           title,
		Kind:            "markdown",
		Warnings:        warnings,
		HasMermaid:      hasMermaid,
		Headings:        headings,
		UsesDocTree:     strings.Contains(tpl.HTML, "{{DOC_TREE}}"),
		DiagramMode:     diagramModeOrAuto(opts.Diagram),
		DiagramBaked:    doc.HasBakedDiagram,
		DiagramFallback: hasMermaid,
	}, nil
}

// convertBody turns Markdown bytes into an HTML body plus the metadata both the
// single-file renderer and the folder aggregator need.
func convertBody(src []byte, name string, opts Options) (*bodyResult, error) {
	src = bytes.TrimPrefix(src, []byte("\xef\xbb\xbf"))

	front, body := splitFrontMatter(src)
	title := strings.TrimSpace(opts.Title)
	if title == "" {
		if v, ok := front["title"]; ok {
			title = strings.TrimSpace(fmt.Sprint(v))
		}
	}

	baseDir := opts.BaseDir
	if baseDir == "" {
		if name == "-" || name == "" {
			baseDir = "."
		} else {
			baseDir = filepath.Dir(name)
		}
	}

	md := goldmark.New(
		goldmark.WithExtensions(
			extension.GFM,
			extension.Footnote,
			cjkfriendly.CJKFriendlyEmphasis,
		),
		goldmark.WithParserOptions(parser.WithAutoHeadingID()),
		goldmark.WithRendererOptions(ghtml.WithUnsafe()),
	)
	var buf bytes.Buffer
	if err := md.Convert(body, &buf); err != nil {
		return nil, fmt.Errorf("markdown: %w", err)
	}
	out := buf.String()

	checker, err := newRootChecker(opts.Root, opts.StrictRoot)
	if err != nil {
		return nil, err
	}

	linkMode, err := effectiveLinkMode(opts)
	if err != nil {
		return nil, err
	}

	warnings := make([]string, 0, 4)
	out, warnings, err = inlineImages(out, baseDir, checker, warnings)
	if err != nil {
		return nil, err
	}
	if linkMode == LinkModeMessage {
		var linkWarnings []string
		out, linkWarnings, err = markMessageLinks(out, baseDir, checker)
		if err != nil {
			return nil, err
		}
		warnings = append(warnings, linkWarnings...)
	} else if opts.RewriteLinks {
		out = rewriteMarkdownLinks(out)
	}

	out, hasMermaid, baked, diagramWarnings := bakeDiagrams(out, opts)
	warnings = append(warnings, diagramWarnings...)

	leadingText, leadingEnd := leadingH1(out)
	if title == "" && leadingText != "" {
		title = leadingText
	}
	if title == "" {
		title = titleFromName(name)
	}

	return &bodyResult{
		HTML:            out,
		Title:           title,
		HasMermaid:      hasMermaid,
		HasBakedDiagram: baked,
		Warnings:        warnings,
		LeadingText:     leadingText,
		LeadingEnd:      leadingEnd,
		Source:          string(body),
	}, nil
}

// MarkdownFile renders one .md file from disk.
func MarkdownFile(path string, opts Options) (*Result, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if opts.BaseDir == "" {
		opts.BaseDir = filepath.Dir(path)
	}
	return Markdown(raw, path, opts)
}

func splitFrontMatter(src []byte) (map[string]any, []byte) {
	meta := map[string]any{}
	m := frontMatterRE.FindSubmatchIndex(src)
	if m == nil {
		return meta, src
	}
	var parsed map[string]any
	if yaml.Unmarshal(src[m[2]:m[3]], &parsed) == nil && parsed != nil {
		meta = parsed
	}
	return meta, src[m[1]:]
}

func leadingH1(doc string) (string, int) {
	m := leadingH1RE.FindStringSubmatchIndex(doc)
	if m == nil {
		return "", 0
	}
	inner := doc[m[2]:m[3]]
	text := strings.TrimSpace(html.UnescapeString(tagRE.ReplaceAllString(inner, "")))
	return text, m[1]
}

func sameHeading(a, b string) bool {
	norm := func(s string) string { return strings.Join(strings.Fields(strings.TrimSpace(s)), " ") }
	return a != "" && norm(a) == norm(b)
}

func titleFromName(name string) string {
	if name == "" || name == "-" {
		return "Untitled"
	}
	base := filepath.Base(name)
	ext := filepath.Ext(base)
	base = strings.TrimSuffix(base, ext)
	if base == "" || base == "." {
		base = filepath.Base(filepath.Dir(name))
	}
	return base
}

// MaxImageBytes is the per-image inlining limit shared with capabilities.
const MaxImageBytes = 25 << 20

func inlineImages(doc, baseDir string, checker *rootChecker, warnings []string) (string, []string, error) {
	var firstErr error
	seen := map[string]string{}
	out := imgRE.ReplaceAllStringFunc(doc, func(tag string) string {
		if firstErr != nil {
			return tag
		}
		m := imgRE.FindStringSubmatch(tag)
		if len(m) != 5 {
			return tag
		}
		rawURL := strings.TrimSpace(m[3])
		if rawURL == "" || strings.HasPrefix(rawURL, "#") || strings.HasPrefix(rawURL, "//") {
			return tag
		}
		u, err := url.Parse(rawURL)
		if err == nil && (u.Scheme != "" || u.Host != "") {
			return tag
		}
		clean := rawURL
		if i := strings.IndexAny(clean, "?#"); i >= 0 {
			clean = clean[:i]
		}
		if decoded, err := url.PathUnescape(clean); err == nil {
			clean = decoded
		}
		if clean == "" {
			return tag
		}
		path := clean
		if !filepath.IsAbs(path) {
			path = filepath.Join(baseDir, filepath.FromSlash(clean))
		}
		if !checker.allows(path) {
			if err := checker.escapeError("asset", clean); err != nil {
				firstErr = err
				return tag
			}
			warnings = append(warnings, "asset outside root: "+clean)
			return tag
		}
		if data, ok := seen[path]; ok {
			return `<img` + m[1] + `src="` + data + `"` + m[4] + `>`
		}
		info, err := os.Stat(path)
		if err != nil || info.IsDir() {
			warnings = append(warnings, "image not found: "+clean)
			return tag
		}
		if info.Size() > MaxImageBytes {
			warnings = append(warnings, fmt.Sprintf("image skipped (>25MB): %s", clean))
			return tag
		}
		data, err := os.ReadFile(path)
		if err != nil {
			warnings = append(warnings, "image unreadable: "+clean)
			return tag
		}
		mimeType := mimeByExt(path)
		if mimeType == "" {
			warnings = append(warnings, "unsupported image type: "+clean)
			return tag
		}
		uri := "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(data)
		seen[path] = uri
		return `<img` + m[1] + `src="` + uri + `"` + m[4] + `>`
	})
	return out, warnings, firstErr
}

// effectiveLinkMode applies the embed default without overriding an explicit
// --link-mode=html.
func effectiveLinkMode(opts Options) (string, error) {
	mode, err := NormalizeLinkMode(opts.LinkMode)
	if err != nil {
		return "", NewError(CodeUsage, err.Error(), nil)
	}
	if opts.Embed && strings.TrimSpace(opts.LinkMode) == "" {
		return LinkModeMessage, nil
	}
	return mode, nil
}

// diagramModeOrAuto normalizes the requested diagram mode for the metadata.
// The CLI validates the flag before rendering; library callers get auto.
func diagramModeOrAuto(mode string) string {
	if normalized, err := NormalizeDiagramMode(mode); err == nil {
		return normalized
	}
	return "auto"
}

func rewriteMarkdownLinks(doc string) string {
	return mdLinkRE.ReplaceAllStringFunc(doc, func(tag string) string {
		m := mdLinkRE.FindStringSubmatch(tag)
		if len(m) != 6 {
			return tag
		}
		raw := strings.TrimSpace(m[2])
		if raw == "" || strings.HasPrefix(raw, "//") || strings.Contains(raw, ":") {
			return tag
		}
		return m[1] + m[2] + m[3] + ".html" + m[4] + m[5]
	})
}

func mimeByExt(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".svg":
		return "image/svg+xml"
	case ".webp":
		return "image/webp"
	case ".avif":
		return "image/avif"
	case ".bmp":
		return "image/bmp"
	case ".ico":
		return "image/x-icon"
	default:
		return ""
	}
}

var (
	mermaidOnce sync.Once
	mermaidData string
	mermaidErr  error
	elkOnce     sync.Once
	elkData     string
	elkErr      error
)

func mermaidJS(source string) (string, string, error) {
	mermaidOnce.Do(func() {
		mermaidData, mermaidErr = gunzipAsset("templates/assets/mermaid.min.js.gz")
	})
	if mermaidErr != nil {
		return "", "", mermaidErr
	}
	elk := ""
	if strings.Contains(source, "elk") {
		elkOnce.Do(func() {
			elkData, elkErr = gunzipAsset("templates/assets/mermaid-layout-elk.min.js.gz")
		})
		if elkErr == nil {
			elk = elkData
		}
	}
	return mermaidData, elk, nil
}

func gunzipAsset(name string) (string, error) {
	raw, err := md2x.Assets.ReadFile(name)
	if err != nil {
		return "", err
	}
	zr, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return "", err
	}
	defer zr.Close()
	b, err := io.ReadAll(zr)
	if err != nil {
		return "", err
	}
	return string(b), nil
}
