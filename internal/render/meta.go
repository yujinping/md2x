package render

import (
	"encoding/json"
	"html"
	"regexp"
	"strings"

	md2x "github.com/yujinping/md2x"
)

// Head metadata shared by every page md2x produces: what made the file, what it
// is about, and where the tool lives. It is injected before </head> instead of
// living in each template, so user templates get it too; tags a template already
// declares are left alone.
const (
	projectURL    = "https://github.com/yujinping/md2x"
	metaDescRunes = 120
)

// fallbackDescription is used when a page has no prose to quote (an empty
// document, a schema with no notes).
const fallbackDescription = "由 md2x 渲染的自包含单文件 HTML，可直接分享或离线打开。"

// RE2 has no backreferences, so the two blocks are spelled out.
var scriptStyleRE = regexp.MustCompile(`(?is)<script\b.*?</script>|<style\b.*?</style>`)

// Inline tags are removed without leaving a space behind, otherwise Chinese
// prose like「渲染成**自包含**」reads as「渲染成 自包含」in the description.
var inlineTagRE = regexp.MustCompile(`(?i)</?(?:a|abbr|b|bdi|bdo|cite|code|data|del|dfn|em|i|ins|kbd|mark|q|s|samp|small|span|strong|sub|sup|time|u|var)\b[^>]*>`)

// docPathRE drops the call number a folder bundle prints before its first
// section ("README.md"), which is navigation, not prose.
var docPathRE = regexp.MustCompile(`(?i)^[\w./\\-]+\.(?:md|markdown|dbml)\s+`)

// cjkGapRE closes the gap that a paragraph break leaves after Chinese
// punctuation ("CLI。 浏览器" -> "CLI。浏览器").
var cjkGapRE = regexp.MustCompile(`([，。；：、！？）】」』])\s+`)

// excerptScanBytes bounds how much of a body the description reads. A 120-rune
// excerpt needs a kilobyte or two, and folder bundles can run to megabytes.
const excerptScanBytes = 4096

// InjectHeadMeta adds the md2x meta block to an already rendered page. doc keeps
// its original form when it has no </head>, so non-HTML templates stay intact.
// Pages built outside the template pipeline (the preview folder index) call it
// directly; template renders get it from FillTemplate.
func InjectHeadMeta(doc, title, desc string) string {
	idx := strings.Index(strings.ToLower(doc), "</head>")
	if idx < 0 {
		return doc
	}
	tags := metaTags(doc, title, desc)
	if len(tags) == 0 {
		return doc
	}
	return doc[:idx] + strings.Join(tags, "\n") + "\n" + doc[idx:]
}

// metaTags returns the tags that doc does not already declare. The template is
// lowered once here rather than per tag: pages can carry a few hundred KB of CSS.
func metaTags(doc, title, desc string) []string {
	low := strings.ToLower(doc)
	version := strings.TrimSpace(md2x.Version)
	if version == "" {
		version = "dev"
	}
	if desc == "" {
		desc = fallbackDescription
	}

	var tags []string
	add := func(attr, value, tag string) {
		if !hasAttr(low, attr, value) {
			tags = append(tags, tag)
		}
	}

	add("name", "generator", `<meta name="generator" content="md2x v`+attrEsc(version)+`">`)
	add("name", "description", `<meta name="description" content="`+attrEsc(desc)+`">`)
	add("name", "keywords", `<meta name="keywords" content="md2x, Markdown, DBML, 自包含 HTML">`)
	// rel="help" 指文档与源码在哪；不用 rel="author"，那会把产物错记成 md2x 写的
	add("rel", "help", `<link rel="help" href="`+projectURL+`" title="md2x 文档与源码">`)
	add("property", "og:type", `<meta property="og:type" content="article">`)
	add("property", "og:site_name", `<meta property="og:site_name" content="md2x">`)
	if strings.TrimSpace(title) != "" {
		add("property", "og:title", `<meta property="og:title" content="`+attrEsc(title)+`">`)
	}
	add("property", "og:description", `<meta property="og:description" content="`+attrEsc(desc)+`">`)
	// 结构化数据用一段 @graph 说清两件事：这一页是什么，以及谁生成的它。
	// 整页标成 SoftwareApplication 会把文档说成软件，所以软件单独成节点，
	// 由 TechArticle 的 producer 指过去。
	if !strings.Contains(low, "application/ld+json") {
		if ld := structuredData(title, desc, version); ld != "" {
			tags = append(tags, ld)
		}
	}
	return tags
}

// appBlurb is the one-line description of md2x carried in structured data.
const appBlurb = "把 Markdown / DBML 渲染成自包含单文件 HTML 的本地 CLI。"

// structuredData renders the JSON-LD graph: a TechArticle for the page plus a
// SoftwareApplication node for md2x, linked by producer. encoding/json escapes
// <, > and &, so a title containing "</script>" cannot break out of the block.
func structuredData(title, desc, version string) string {
	article := map[string]any{
		"@type":      "TechArticle",
		"inLanguage": "zh-CN",
		"producer":   map[string]any{"@id": "#md2x"},
	}
	if t := strings.TrimSpace(title); t != "" {
		article["headline"] = t
	}
	if strings.TrimSpace(desc) != "" {
		article["description"] = desc
	}
	app := map[string]any{
		"@type":               "SoftwareApplication",
		"@id":                 "#md2x",
		"name":                "md2x",
		"softwareVersion":     version,
		"applicationCategory": "DeveloperApplication",
		"operatingSystem":     "macOS, Linux, Windows",
		"description":         appBlurb,
		"url":                 projectURL,
		"codeRepository":      projectURL,
		"isAccessibleForFree": true,
	}
	doc := map[string]any{
		"@context": "https://schema.org",
		"@graph":   []any{article, app},
	}
	data, err := json.Marshal(doc)
	if err != nil {
		return ""
	}
	return `<script type="application/ld+json">` + string(data) + `</script>`
}

// hasAttr reports whether the lowered template already carries attr="value" or
// attr='value', so a template that ships its own generator or description is not
// given a second one.
func hasAttr(low, attr, value string) bool {
	for _, q := range []string{`"`, `'`} {
		if strings.Contains(low, attr+`=`+q+strings.ToLower(value)+q) {
			return true
		}
	}
	return false
}

// excerpt turns a rendered body into one line of plain prose for the description:
// scripts and styles dropped, tags stripped, entities decoded, whitespace
// collapsed, then cut at a rune boundary.
func excerpt(body string, limit int) string {
	// Read only the opening stretch, cut on a tag boundary so no half tag leaks
	// into the description.
	if len(body) > excerptScanBytes {
		head := body[:excerptScanBytes]
		if cut := strings.LastIndexByte(head, '>'); cut > 0 {
			body = head[:cut+1]
		} else {
			body = head
		}
	}
	body = scriptStyleRE.ReplaceAllString(body, " ")
	body = inlineTagRE.ReplaceAllString(body, "")
	text := tagRE.ReplaceAllString(body, " ")
	text = html.UnescapeString(text)
	text = strings.Join(strings.Fields(text), " ")
	text = docPathRE.ReplaceAllString(text, "")
	text = cjkGapRE.ReplaceAllString(text, "$1")
	if text == "" {
		return ""
	}
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return strings.TrimRight(string(runes[:limit]), " ，、；：,;:") + "…"
}

// attrEsc escapes text for a double-quoted HTML attribute.
func attrEsc(s string) string { return html.EscapeString(s) }
