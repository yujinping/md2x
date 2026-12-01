package render

import (
	"fmt"
	"html"
	"regexp"
	"strings"
)

var (
	headingRE = regexp.MustCompile(`(?s)<h([1-6])([^>]*)>(.*?)</h[1-6]>`)
	idRE      = regexp.MustCompile(`\bid="([^"]*)"`)
	idAttrRE  = regexp.MustCompile(`\s+id="[^"]*"`)
	tagRE     = regexp.MustCompile(`<[^>]+>`)
)

type heading struct {
	level int
	id    string
	text  string
}

// buildTOC adds stable ids to headings that lack one and returns the possibly
// rewritten body plus a flat TOC (indentation follows heading level). The flat
// shape matches the built-in templates, which wrap {{TOC}} in a single <ul>.
func buildTOC(body string) (string, string, int) {
	body, heads := ensureHeadingIDs(body, "")
	return body, tocItems(heads), len(heads)
}

// ensureHeadingIDs normalizes heading ids and optionally prefixes them with a
// document id (used by folder aggregation so same-named headings do not clash).
func ensureHeadingIDs(body, prefix string) (string, []heading) {
	heads := make([]heading, 0, 16)
	used := map[string]int{}
	next := 0

	body = headingRE.ReplaceAllStringFunc(body, func(m string) string {
		sub := headingRE.FindStringSubmatch(m)
		if len(sub) != 4 {
			return m
		}
		level := int(sub[1][0] - '0')
		attrs := sub[2]
		inner := sub[3]

		id := ""
		if idm := idRE.FindStringSubmatch(attrs); len(idm) == 2 {
			id = html.UnescapeString(idm[1])
		}
		text := strings.TrimSpace(html.UnescapeString(tagRE.ReplaceAllString(inner, "")))
		if text == "" {
			return m
		}
		hadID := id != ""
		if id == "" {
			next++
			id = slugify(text)
			if id == "" {
				id = fmt.Sprintf("section-%d", next)
			}
		}
		if n := used[id]; n > 0 {
			used[id] = n + 1
			id = fmt.Sprintf("%s-%d", id, n+1)
		} else {
			used[id] = 1
		}
		finalID := id
		if prefix != "" {
			finalID = prefix + id
		}
		// Rewrite when the id was missing, or always when prefixing a bundle
		// section: goldmark's own ids must move under the document prefix too.
		if !hadID || prefix != "" {
			attrs = idAttrRE.ReplaceAllString(attrs, "")
			attrs += ` id="` + html.EscapeString(finalID) + `"`
			m = "<h" + sub[1] + attrs + ">" + inner + "</h" + sub[1] + ">"
		}
		heads = append(heads, heading{level: level, id: finalID, text: text})
		return m
	})
	return body, heads
}

// tocItems renders one flat <li> list (without the surrounding <ul>).
func tocItems(heads []heading) string {
	var b strings.Builder
	for _, h := range heads {
		indent := (h.level - 1) * 16
		if indent < 0 {
			indent = 0
		}
		b.WriteString(`<li style="margin-left:`)
		b.WriteString(fmt.Sprintf("%d", indent))
		b.WriteString(`px"><a href="#`)
		b.WriteString(html.EscapeString(h.id))
		b.WriteString(`">`)
		b.WriteString(html.EscapeString(h.text))
		b.WriteString(`</a></li>`)
	}
	return b.String()
}

func slugify(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	lastDash := false
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			lastDash = false
		case r == ' ' || r == '\t' || r == '-' || r == '_':
			if !lastDash && b.Len() > 0 {
				b.WriteByte('-')
				lastDash = true
			}
		case r >= 0x4e00 && r <= 0x9fff, r >= 0x3040 && r <= 0x30ff, r >= 0xac00 && r <= 0xd7af:
			b.WriteRune(r)
			lastDash = false
		}
	}
	return strings.Trim(b.String(), "-")
}
