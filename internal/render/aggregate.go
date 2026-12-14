package render

import (
	"fmt"
	"html"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/yujinping/md2x/internal/dbml"
)

// AggregateOptions configures a folder-to-one-HTML render.
type AggregateOptions struct {
	Template  string
	Theme     string
	Vars      map[string]string
	FullWidth bool
	Title     string
	Diagram   string
	MaxDocs   int
	MaxBytes  int64
	// Exclude lists root-relative paths or globs to leave out of the bundle.
	// See Excluded for the matching rules.
	Exclude []string
}

// AggregateResult is the in-memory bundle.
type AggregateResult struct {
	HTML       []byte
	Title      string
	Docs       int
	Warnings   []string
	HasMermaid bool
	Headings   int
}

const (
	defaultAggregateDocs  = 500
	defaultAggregateBytes = 16 << 20
)

var aggregateSkipDirs = map[string]bool{
	".git": true, ".hg": true, ".svn": true, "node_modules": true,
	"vendor": true, "dist": true, "build": true, "target": true,
	".gocache": true, ".venv": true, "venv": true, "__pycache__": true,
	".idea": true, ".vscode": true, "bin": true, "obj": true,
}

type aggregateDoc struct {
	path      string
	rel       string
	kind      string
	title     string
	sectionID string
	prefix    string
	body      string
	heads     []heading
	anchors   map[string]bool
	mermaid   bool
	baked     bool
}

// Aggregate merges every supported document under root into one self-contained
// HTML page with in-page sections, a document list, and per-document TOCs.
func Aggregate(root string, opts AggregateOptions) (*AggregateResult, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s is not a directory", abs)
	}

	maxDocs := opts.MaxDocs
	if maxDocs <= 0 {
		maxDocs = defaultAggregateDocs
	}
	maxBytes := opts.MaxBytes
	if maxBytes <= 0 {
		maxBytes = defaultAggregateBytes
	}

	excludes := NormalizeExcludes(opts.Exclude)
	files, warnings := collectAggregateFiles(abs, maxDocs, maxBytes, excludes)
	if len(files) == 0 {
		return nil, fmt.Errorf("no .md, .markdown or .dbml files under %s", abs)
	}

	docs := make([]*aggregateDoc, 0, len(files))
	hasMermaid := false
	for _, file := range files {
		doc, docWarnings, err := renderAggregateDoc(file, opts)
		warnings = append(warnings, docWarnings...)
		if err != nil {
			warnings = append(warnings, file.rel+": "+err.Error())
			continue
		}
		docs = append(docs, doc)
		hasMermaid = hasMermaid || doc.mermaid
	}
	if len(docs) == 0 {
		return nil, fmt.Errorf("no document could be rendered under %s", abs)
	}
	// Number sections only after failures are dropped, then prefix heading ids
	// so sidebar links, TOCs, and cross-document anchors always agree.
	totalHeadings := 0
	for i, doc := range docs {
		doc.sectionID = fmt.Sprintf("doc-%d", i)
		doc.prefix = doc.sectionID + "-"
		doc.body, doc.heads = ensureHeadingIDs(doc.body, doc.prefix)
		totalHeadings += len(doc.heads)
	}
	byRel := make(map[string]*aggregateDoc, len(docs))
	for _, doc := range docs {
		byRel[doc.rel] = doc
		for _, h := range doc.heads {
			doc.anchors[h.id] = true
		}
	}

	var body strings.Builder
	anyBaked := false
	for _, doc := range docs {
		doc.body = rewriteBundleLinks(doc.body, doc, byRel)
		body.WriteString(aggregateSection(doc))
		anyBaked = anyBaked || doc.baked
	}
	if anyBaked {
		bodyString := diagramCSS + body.String()
		body.Reset()
		body.WriteString(bodyString)
	}

	docTree := aggregateDocTree(docs)
	tocGroups := aggregateTOCGroups(docs)
	title := strings.TrimSpace(opts.Title)
	if title == "" {
		title = filepath.Base(abs)
	}

	template := strings.TrimSpace(opts.Template)
	if template == "" {
		// A bundle is a navigation-heavy artifact; the catalog template is the
		// only built-in with a document list and per-document TOCs.
		template = "catalog"
	}
	tpl, err := LoadTemplate(template)
	if err != nil {
		return nil, err
	}
	to := TemplateOptions{
		Title:       title,
		DocPath:     filepath.Base(abs),
		Theme:       opts.Theme,
		FullWidth:   opts.FullWidth,
		Vars:        opts.Vars,
		DocTree:     docTree,
		TOCGroups:   tocGroups,
		BodyClass:   ` class="is-aggregate"`,
		BodyWrapper: "bundle-body",
	}
	if hasMermaid {
		var sources strings.Builder
		for _, doc := range docs {
			sources.WriteString(doc.body)
		}
		js, elk, err := mermaidJS(sources.String())
		if err != nil {
			warnings = append(warnings, "mermaid runtime unavailable: "+err.Error())
			bodyString := mermaidDivRE.ReplaceAllString(body.String(), `<pre><code class="language-mermaid">$1</code></pre>`)
			body.Reset()
			body.WriteString(bodyString)
		} else {
			to.HasMermaid = true
			to.MermaidJS = js
			to.MermaidELK = elk
		}
	}

	full, fillWarnings, err := FillTemplate(tpl, body.String(), to)
	if err != nil {
		return nil, err
	}
	warnings = append(warnings, fillWarnings...)
	return &AggregateResult{
		HTML:       []byte(full),
		Title:      title,
		Docs:       len(docs),
		Warnings:   warnings,
		HasMermaid: to.HasMermaid,
		Headings:   totalHeadings,
	}, nil
}

type aggregateFile struct {
	path string
	rel  string
	size int64
	kind string
}

func collectAggregateFiles(root string, maxDocs int, maxBytes int64, excludes []string) ([]aggregateFile, []string) {
	var files []aggregateFile
	var warnings []string

	var walk func(dir, rel string) bool
	walk = func(dir, rel string) bool {
		entries, err := os.ReadDir(dir)
		if err != nil {
			warnings = append(warnings, dir+": "+err.Error())
			return true
		}
		var dirs []os.DirEntry
		var supported []os.DirEntry
		for _, entry := range entries {
			name := entry.Name()
			if entry.IsDir() {
				if aggregateSkipDirs[strings.ToLower(name)] || strings.HasPrefix(name, ".") {
					continue
				}
				if Excluded(strings.TrimPrefix(rel+"/"+name, "/"), excludes) {
					continue
				}
				dirs = append(dirs, entry)
				continue
			}
			if strings.HasPrefix(name, ".") {
				continue
			}
			ext := strings.ToLower(filepath.Ext(name))
			if ext != ".md" && ext != ".markdown" && ext != ".dbml" {
				continue
			}
			if Excluded(strings.TrimPrefix(rel+"/"+name, "/"), excludes) {
				continue
			}
			supported = append(supported, entry)
		}
		// README first, then natural file order; keep the rest stable instead of
		// swapping it to the end (which used to displace the first numbered page).
		sort.Slice(supported, func(i, j int) bool {
			ri := isReadmeName(supported[i].Name())
			rj := isReadmeName(supported[j].Name())
			if ri != rj {
				return ri
			}
			return supported[i].Name() < supported[j].Name()
		})
		for _, entry := range supported {
			if len(files) >= maxDocs {
				warnings = append(warnings, fmt.Sprintf("only the first %d files were bundled", maxDocs))
				return false
			}
			info, err := entry.Info()
			if err != nil {
				warnings = append(warnings, filepath.Join(dir, entry.Name())+": "+err.Error())
				continue
			}
			if info.Size() > maxBytes {
				warnings = append(warnings, fmt.Sprintf("%s: skipped (%d MB > %d MB)", filepath.Join(dir, entry.Name()), info.Size()>>20, maxBytes>>20))
				continue
			}
			relPath := strings.TrimPrefix(filepath.ToSlash(filepath.Join(rel, entry.Name())), "/")
			ext := strings.ToLower(filepath.Ext(entry.Name()))
			kind := "markdown"
			if ext == ".dbml" {
				kind = "dbml"
			}
			files = append(files, aggregateFile{
				path: filepath.Join(dir, entry.Name()),
				rel:  relPath,
				size: info.Size(),
				kind: kind,
			})
		}
		sort.Slice(dirs, func(i, j int) bool { return dirs[i].Name() < dirs[j].Name() })
		for _, entry := range dirs {
			if !walk(filepath.Join(dir, entry.Name()), strings.TrimPrefix(rel+"/"+entry.Name(), "/")) {
				return false
			}
		}
		return true
	}
	walk(root, "")
	return files, warnings
}

func isReadmeName(name string) bool {
	switch strings.ToLower(name) {
	case "readme.md", "readme.markdown":
		return true
	default:
		return false
	}
}

func renderAggregateDoc(file aggregateFile, opts AggregateOptions) (*aggregateDoc, []string, error) {
	data, err := os.ReadFile(file.path)
	if err != nil {
		return nil, nil, err
	}
	doc := &aggregateDoc{
		path:    file.path,
		rel:     file.rel,
		kind:    file.kind,
		anchors: map[string]bool{},
	}
	baseDir := filepath.Dir(file.path)

	var rendered *bodyResult
	var warnings []string
	if file.kind == "dbml" {
		schema, err := dbml.Parse(data)
		if err != nil {
			return nil, nil, fmt.Errorf("dbml: %w", err)
		}
		for _, w := range schema.Warnings {
			warnings = append(warnings, file.rel+": "+w)
		}
		title := filepath.Base(file.rel)
		title = strings.TrimSuffix(title, filepath.Ext(title))
		if schema.Project != nil && strings.TrimSpace(schema.Project.Name) != "" {
			title = strings.TrimSpace(schema.Project.Name)
		}
		md := []byte(schema.Markdown(title))
		rendered, err = convertBody(md, file.rel, Options{BaseDir: baseDir, Title: title, Diagram: opts.Diagram})
		if err != nil {
			return nil, nil, err
		}
	} else {
		rendered, err = convertBody(data, file.rel, Options{BaseDir: baseDir, Diagram: opts.Diagram})
		if err != nil {
			return nil, nil, err
		}
	}
	for _, w := range rendered.Warnings {
		warnings = append(warnings, file.rel+": "+w)
	}
	doc.title = rendered.Title
	doc.mermaid = rendered.HasMermaid
	doc.baked = rendered.HasBakedDiagram

	body := rendered.HTML
	// The section banner repeats the document title, so drop a matching leading H1.
	if rendered.LeadingEnd > 0 && sameHeading(rendered.LeadingText, doc.title) {
		body = strings.TrimLeft(body[rendered.LeadingEnd:], "\r\n\t ")
	}
	body, heads := ensureHeadingIDs(body, doc.prefix)
	doc.body = body
	doc.heads = heads
	return doc, warnings, nil
}

func aggregateSection(doc *aggregateDoc) string {
	var b strings.Builder
	b.WriteString(`<section class="doc-section" id="`)
	b.WriteString(html.EscapeString(doc.sectionID))
	b.WriteString(`" data-doc="`)
	b.WriteString(html.EscapeString(doc.sectionID))
	b.WriteString(`">`)
	b.WriteString(`<header class="doc-banner"><div class="folio">`)
	b.WriteString(html.EscapeString(doc.rel))
	b.WriteString(`</div><h1 class="doc-banner-title">`)
	b.WriteString(html.EscapeString(doc.title))
	b.WriteString(`</h1></header>`)
	b.WriteString(`<article class="markdown-body">`)
	b.WriteString(doc.body)
	b.WriteString(`</article></section>`)
	return b.String()
}

func aggregateDocTree(docs []*aggregateDoc) string {
	items := make([]NavItem, len(docs))
	for i, doc := range docs {
		items[i] = NavItem{
			Href:  "#" + doc.sectionID,
			Title: doc.title,
			Path:  doc.rel,
			Kind:  doc.kind,
		}
	}
	return DocTreeHTML(items, "#"+docs[0].sectionID)
}

func aggregateTOCGroups(docs []*aggregateDoc) string {
	var b strings.Builder
	for i, doc := range docs {
		class := "toc"
		if i == 0 {
			class += " is-current"
		}
		b.WriteString(`<ul class="`)
		b.WriteString(class)
		b.WriteString(`" data-doc="`)
		b.WriteString(html.EscapeString(doc.sectionID))
		b.WriteString(`">`)
		b.WriteString(tocItems(doc.heads))
		b.WriteString(`</ul>`)
	}
	return b.String()
}

var bundleHrefRE = regexp.MustCompile(`(?i)(<a\b[^>]*?\bhref=["'])([^"']+)(["'])`)

// rewriteBundleLinks maps file links to in-page anchors and prefixes bare
// anchors with the document id, so a folder becomes one navigable page.
func rewriteBundleLinks(body string, current *aggregateDoc, byRel map[string]*aggregateDoc) string {
	return bundleHrefRE.ReplaceAllStringFunc(body, func(tag string) string {
		m := bundleHrefRE.FindStringSubmatch(tag)
		if len(m) != 4 {
			return tag
		}
		raw := strings.TrimSpace(html.UnescapeString(m[2]))
		if raw == "" || isExternalHref(raw) {
			return tag
		}
		pathPart, fragment := splitHref(raw)
		if pathPart == "" {
			if fragment == "" {
				return tag
			}
			candidate := current.prefix + fragment
			if current.anchors[candidate] {
				return m[1] + html.EscapeString("#"+candidate) + m[3]
			}
			return tag
		}
		decoded, err := url.PathUnescape(pathPart)
		if err != nil {
			decoded = pathPart
		}
		targetRel := path.Clean(path.Join(path.Dir(current.rel), decoded))
		if targetRel == "." || strings.HasPrefix(targetRel, "../") {
			return tag
		}
		target, ok := byRel[targetRel]
		if !ok {
			return tag
		}
		anchor := "#" + target.sectionID
		if fragment != "" {
			candidate := target.prefix + fragment
			if target.anchors[candidate] {
				anchor = "#" + candidate
			}
		}
		return m[1] + html.EscapeString(anchor) + m[3]
	})
}

func isExternalHref(href string) bool {
	lower := strings.ToLower(href)
	if strings.HasPrefix(lower, "#") || strings.HasPrefix(lower, "//") ||
		strings.HasPrefix(lower, "/") || strings.HasPrefix(lower, "?") {
		return true
	}
	// A scheme prefix (https:, mailto:, data:) means the link never resolves to
	// a local document.
	for i := 0; i < len(lower); i++ {
		c := lower[i]
		if c == ':' {
			return i > 0
		}
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '+' || c == '.' || c == '-') {
			return false
		}
	}
	return false
}

func splitHref(href string) (string, string) {
	if i := strings.IndexByte(href, '#'); i >= 0 {
		return href[:i], href[i+1:]
	}
	return href, ""
}
