package render

import (
	"encoding/json"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	md2x "github.com/yujinping/md2x"
)

// TemplateVar is one configurable CSS variable declared by template.json.
type TemplateVar struct {
	Label   string `json:"label"`
	Default string `json:"default"`
	Type    string `json:"type"`
	Hint    string `json:"hint"`
}

// TemplateMeta is the metadata shipped next to template.html.
type TemplateMeta struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	Version     string                 `json:"version"`
	Author      string                 `json:"author"`
	Preview     string                 `json:"preview"`
	Vars        map[string]TemplateVar `json:"vars"`
}

// Template is a loaded, validated HTML template.
type Template struct {
	ID   string
	HTML string
	Meta TemplateMeta
}

var builtinTemplates = []string{"sample", "docs", "catalog", "paper", "embed"}

// BuiltinTemplates returns the IDs of the templates embedded in the binary.
func BuiltinTemplates() []string {
	out := make([]string, len(builtinTemplates))
	copy(out, builtinTemplates)
	return out
}

// LoadTemplate loads a built-in template by name (sample/docs/paper), or a
// user template from a directory containing template.html or a single .html
// file. An empty spec selects the "sample" template.
func LoadTemplate(spec string) (*Template, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" || spec == "default" {
		spec = "sample"
	}

	for _, id := range builtinTemplates {
		if spec == id {
			return loadEmbedded(id)
		}
	}

	info, err := os.Stat(spec)
	if err != nil {
		return nil, fmt.Errorf("template %q: %w (built-ins: %s)", spec, err, strings.Join(builtinTemplates, ", "))
	}
	htmlPath := spec
	if info.IsDir() {
		htmlPath = filepath.Join(spec, "template.html")
	}
	raw, err := os.ReadFile(htmlPath)
	if err != nil {
		return nil, fmt.Errorf("read template: %w", err)
	}
	if !strings.Contains(string(raw), "{{BODY}}") {
		return nil, fmt.Errorf("template %s does not contain the required {{BODY}} placeholder", htmlPath)
	}
	t := &Template{ID: spec, HTML: string(raw)}
	if info.IsDir() {
		t.Meta = readMeta(filepath.Join(spec, "template.json"))
	} else {
		t.Meta = readMeta(strings.TrimSuffix(spec, filepath.Ext(spec)) + ".json")
	}
	return t, nil
}

func loadEmbedded(id string) (*Template, error) {
	raw, err := md2x.Assets.ReadFile("templates/" + id + "/template.html")
	if err != nil {
		return nil, fmt.Errorf("embedded template %s: %w", id, err)
	}
	metaRaw, err := md2x.Assets.ReadFile("templates/" + id + "/template.json")
	if err == nil {
		var meta TemplateMeta
		if json.Unmarshal(metaRaw, &meta) == nil {
			return &Template{ID: id, HTML: string(raw), Meta: normalizeMeta(meta)}, nil
		}
	}
	return &Template{ID: id, HTML: string(raw), Meta: normalizeMeta(TemplateMeta{})}, nil
}

func readMeta(path string) TemplateMeta {
	raw, err := os.ReadFile(path)
	if err != nil {
		return TemplateMeta{}
	}
	var meta TemplateMeta
	if json.Unmarshal(raw, &meta) != nil {
		return TemplateMeta{}
	}
	return normalizeMeta(meta)
}

func normalizeMeta(meta TemplateMeta) TemplateMeta {
	if meta.Vars == nil {
		meta.Vars = map[string]TemplateVar{}
	}
	return meta
}

// TemplateInfo is the JSON-friendly description used by `md2x templates`.
type TemplateInfo struct {
	ID          string                 `json:"id"`
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	Version     string                 `json:"version"`
	Vars        map[string]TemplateVar `json:"vars,omitempty"`
}

// ListTemplates describes every embedded template.
func ListTemplates() ([]TemplateInfo, error) {
	out := make([]TemplateInfo, 0, len(builtinTemplates))
	for _, id := range builtinTemplates {
		t, err := loadEmbedded(id)
		if err != nil {
			return nil, err
		}
		out = append(out, TemplateInfo{
			ID:          id,
			Name:        t.Meta.Name,
			Description: t.Meta.Description,
			Version:     t.Meta.Version,
			Vars:        t.Meta.Vars,
		})
	}
	return out, nil
}

// TemplateOptions controls how a rendered body is placed into a template.
type TemplateOptions struct {
	Title       string
	DocPath     string
	Theme       string // auto | light | dark
	FullWidth   bool
	Vars        map[string]string
	TOC         string
	TOCGroups   string // prebuilt per-document TOC lists; overrides TOC when set
	DocTree     string
	BodyClass   string // extra <body> class attribute, e.g. class="is-aggregate"
	BodyWrapper string // class for the outer body wrapper (default markdown-body)
	HasMermaid  bool
	MermaidJS   string
	MermaidELK  string
	// Embed drops SEO metadata and injects the host bridge.
	Embed bool
	// Bridge is the ready-made <script> block for embedded pages.
	Bridge string
}

// FillTemplate replaces every supported placeholder. Placeholders in the user
// body are deliberately not expanded: {{BODY}} is inserted last so a document
// that literally contains "{{TITLE}}" keeps showing that text.
func FillTemplate(t *Template, body string, opts TemplateOptions) (string, []string, error) {
	if !strings.Contains(t.HTML, "{{BODY}}") {
		return "", nil, fmt.Errorf("template %s is missing {{BODY}}", t.ID)
	}

	title := html.EscapeString(opts.Title)
	theme := normalizeTheme(opts.Theme)
	var warnings []string

	githubCSS := mustAsset("templates/assets/github-markdown.min.css")
	atomCSS := mustAsset("templates/assets/atom-one-dark.min.css")
	highlightJS := mustAsset("templates/assets/highlight.min.js")

	widthVars := ""
	if opts.FullWidth {
		widthVars = `:root {
  --layout-max-width: none !important;
  --content-max-width: 100% !important;
}
.sidebar, .sidebar-resizer, .sidebar-toggle { display: none !important; }
.layout { max-width: none !important; }
.main-content {
  margin-left: 0 !important;
  padding-left: 24px !important;
  padding-right: 24px !important;
}
.markdown-body { max-width: 100% !important; }`
	}

	bodyWrapper := strings.TrimSpace(opts.BodyWrapper)
	if bodyWrapper == "" {
		bodyWrapper = "markdown-body"
	}
	toc := opts.TOC
	tocGroups := opts.TOCGroups
	if tocGroups == "" && toc != "" {
		tocGroups = `<ul class="toc">` + toc + `</ul>`
	}
	printTOC := ""
	if toc != "" {
		printTOC = `<nav class="print-toc"><div class="print-toc-title">目录</div><ul>` + toc + `</ul></nav>`
	}

	replacer := strings.NewReplacer(
		"{{TITLE}}", title,
		"{{VERSION}}", html.EscapeString(md2x.Version),
		"{{DOC_PATH}}", html.EscapeString(opts.DocPath),
		"{{GITHUB_MD_CSS}}", githubCSS,
		"{{ATOM_ONE_DARK_CSS}}", atomCSS,
		"{{HIGHLIGHT_JS}}", highlightJS,
		"{{TOC}}", toc,
		"{{TOC_GROUPS}}", tocGroups,
		"{{BODY_CLASS}}", opts.BodyClass,
		"{{BODY_WRAPPER}}", bodyWrapper,
		"{{SKILL_METADATA}}", "",
		"{{WIDTH_VARS}}", widthVars,
		"{{THEME_LOCK}}", theme,
		"{{DOC_TREE}}", opts.DocTree,
		"{{PRINT_TOC}}", printTOC,
	)
	out := replacer.Replace(stripPlaceholderComments(t.HTML))

	// Direct {{VAR_ACCENT}} substitutions, before the body is injected. Keys
	// consumed here are excluded from the VARS_CSS block below so the override
	// is not written twice.
	consumed := map[string]bool{}
	for key, spec := range t.Meta.Vars {
		ph := "{{VAR_" + strings.ToUpper(key) + "}}"
		if !strings.Contains(out, ph) {
			continue
		}
		val := spec.Default
		if v, ok := opts.Vars[key]; ok {
			consumed[key] = true
			if validVarValue(strings.TrimSpace(v)) {
				val = strings.TrimSpace(v)
			} else {
				warnings = append(warnings, fmt.Sprintf("template variable %q rejected: unsafe value %q", key, v))
			}
		}
		out = strings.ReplaceAll(out, ph, val)
	}

	// Per-theme --var overrides land here, after placeholders so a consumed key
	// is not emitted twice.
	varsCSS, varWarnings := varsCSS(t.Meta, opts.Vars, consumed)
	warnings = append(warnings, varWarnings...)
	out = strings.ReplaceAll(out, "{{VARS_CSS}}", varsCSS)

	out = strings.ReplaceAll(out, "{{BODY}}", body)

	bridge := strings.TrimSpace(opts.Bridge)
	if opts.Embed {
		out = strings.ReplaceAll(out, "{{MD2X_BRIDGE}}", bridge)
	} else {
		out = strings.ReplaceAll(out, "{{MD2X_BRIDGE}}", "")
	}

	// Head metadata goes in last, once the body is known: the description quotes
	// the first prose of the page itself. Embedded pages deliberately carry only
	// the generator tag their template declares.
	if !opts.Embed {
		out = InjectHeadMeta(out, opts.Title, excerpt(body, metaDescRunes))
	}

	if opts.HasMermaid {
		out = injectBeforeBodyEnd(out, mermaidBlock(opts.MermaidJS, opts.MermaidELK))
	}
	if opts.Embed && bridge != "" && !strings.Contains(t.HTML, "{{MD2X_BRIDGE}}") {
		out = injectBeforeBodyEnd(out, "\n"+bridge+"\n")
	}
	return out, warnings, nil
}

// stripPlaceholderComments drops template comments that mention a placeholder.
// They exist only to document the template contract, and replacing {{TOC}} in a
// CSS comment would inject a whole list into the stylesheet.
func stripPlaceholderComments(src string) string {
	return templateCommentRE.ReplaceAllStringFunc(src, func(c string) string {
		if strings.Contains(c, "{{") && !strings.Contains(c, "{{BODY}}") {
			return ""
		}
		return c
	})
}

func mermaidBlock(js, elk string) string {
	var b strings.Builder
	b.WriteString("\n<style>.mermaid{display:flex;justify-content:center;margin:1.25rem 0;overflow-x:auto}.mermaid svg{max-width:100%;height:auto}</style>\n")
	if elk != "" {
		b.WriteString("<script>")
		b.WriteString(elk)
		b.WriteString("</script>\n")
	}
	b.WriteString("<script>")
	b.WriteString(js)
	b.WriteString("</script>\n")
	b.WriteString(`<script>
(function(){
  function boot(){
    if (!window.mermaid) return;
    var dark = document.documentElement.getAttribute('data-theme') === 'dark';
    mermaid.initialize({startOnLoad:false, securityLevel:'loose', theme: dark ? 'dark' : 'default'});
    mermaid.run({querySelector:'.mermaid'}).catch(function(e){ console.error('mermaid:', e); });
  }
  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', boot); else boot();
})();
</script>
`)
	return b.String()
}

func injectBeforeBodyEnd(doc, snippet string) string {
	lower := strings.ToLower(doc)
	if i := strings.LastIndex(lower, "</body>"); i >= 0 {
		return doc[:i] + snippet + doc[i:]
	}
	return doc + snippet
}

func normalizeTheme(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "light":
		return "light"
	case "dark":
		return "dark"
	default:
		return "auto"
	}
}

var (
	cssVarName        = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_-]*$`)
	templateCommentRE = regexp.MustCompile(`(?s)<!--.*?-->|/\*.*?\*/`)
)

// varTarget is one parsed --var override: the template variable name plus the
// optional theme scope it applies to. An empty Theme keeps the legacy meaning
// (declared for both :root and the dark block).
type varTarget struct {
	Theme string
	Name  string
}

// parseVarKey accepts "key", "dark.key" / "light.key" and "key@dark" /
// "key@light". The dotted form is the documented spelling.
func parseVarKey(raw string) varTarget {
	key := strings.TrimSpace(raw)
	for _, theme := range []string{"dark", "light"} {
		if strings.HasPrefix(key, theme+".") {
			return varTarget{Theme: theme, Name: strings.TrimPrefix(key, theme+".")}
		}
		if strings.HasSuffix(key, "@"+theme) {
			return varTarget{Theme: theme, Name: strings.TrimSuffix(key, "@"+theme)}
		}
	}
	return varTarget{Name: key}
}

// validVarValue reports whether a --var value is safe to paste into a CSS
// declaration. The template contract is "one declaration, no escape": anything
// that could close the block or open a new rule is rejected instead of being
// silently stripped, so the caller learns about it from the warnings.
func validVarValue(v string) bool {
	if v == "" || len(v) > 200 {
		return false
	}
	if strings.ContainsAny(v, ";{}<>") {
		return false
	}
	for _, r := range v {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

// varsCSS renders --var overrides into CSS. Unscoped keys keep their historical
// behaviour and are written to both :root and html[data-theme="dark"]; keys
// scoped with a theme land only in that theme's block. Unknown names and
// unsafe values are skipped and reported as warnings.
func varsCSS(meta TemplateMeta, overrides map[string]string, consumed map[string]bool) (string, []string) {
	if len(meta.Vars) == 0 || len(overrides) == 0 {
		return "", nil
	}
	keys := make([]string, 0, len(overrides))
	for k := range overrides {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var warnings []string
	rootVals := map[string]string{}
	darkVals := map[string]string{}
	for _, raw := range keys {
		target := parseVarKey(raw)
		if target.Name == "" {
			warnings = append(warnings, fmt.Sprintf("template variable %q rejected: empty name", raw))
			continue
		}
		if _, ok := meta.Vars[target.Name]; !ok {
			warnings = append(warnings, fmt.Sprintf("unknown template variable %q ignored", raw))
			continue
		}
		if !cssVarName.MatchString(target.Name) {
			warnings = append(warnings, fmt.Sprintf("template variable %q rejected: invalid name", raw))
			continue
		}
		if target.Theme == "" && consumed[target.Name] {
			// Already substituted into a {{VAR_X}} placeholder.
			continue
		}
		val := strings.TrimSpace(overrides[raw])
		if !validVarValue(val) {
			warnings = append(warnings, fmt.Sprintf("template variable %q rejected: unsafe value %q", raw, val))
			continue
		}
		name := "--" + strings.ReplaceAll(target.Name, "_", "-")
		switch target.Theme {
		case "dark":
			darkVals[name] = val
		case "light":
			rootVals[name] = val
		default:
			rootVals[name] = val
			darkVals[name] = val
		}
	}
	if len(rootVals) == 0 && len(darkVals) == 0 {
		return "", warnings
	}

	var b strings.Builder
	b.WriteString("\n/* 用户自定义变量 */\n")
	if len(rootVals) > 0 {
		b.WriteString(":root {")
		b.WriteString(declBlock(rootVals))
		b.WriteString("\n}\n")
	}
	if len(darkVals) > 0 {
		b.WriteString("html[data-theme=\"dark\"] {")
		b.WriteString(declBlock(darkVals))
		b.WriteString("\n}\n")
	}
	return b.String(), warnings
}

// declBlock renders "--name: value;" declarations sorted by name, matching the
// layout varsCSS shipped before per-theme overrides existed.
func declBlock(vals map[string]string) string {
	names := make([]string, 0, len(vals))
	for name := range vals {
		names = append(names, name)
	}
	sort.Strings(names)
	var b strings.Builder
	for _, name := range names {
		b.WriteString("\n  ")
		b.WriteString(name)
		b.WriteString(": ")
		b.WriteString(vals[name])
		b.WriteString(";")
	}
	return b.String()
}

func mustAsset(name string) string {
	raw, err := md2x.Assets.ReadFile(name)
	if err != nil {
		return ""
	}
	return string(raw)
}
