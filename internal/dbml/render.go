package dbml

import (
	"fmt"
	"html"
	"strings"
)

// Options configures a DBML render.
type Options struct {
	Title string
	Theme string
}

// Result is the rendered schema page plus metadata for --json.
type Result struct {
	HTML     []byte
	Title    string
	Warnings []string
	Stats    Stats
}

// Render builds a self-contained HTML page with an interactive schema canvas
// and a data dictionary.
func Render(s *Schema, sourceName string, opts Options) (*Result, error) {
	d := Build(s)
	title := strings.TrimSpace(opts.Title)
	if title == "" && s.Project != nil {
		title = strings.TrimSpace(s.Project.Name)
	}
	if title == "" {
		title = strings.TrimSuffix(baseName(sourceName), ".dbml")
	}
	if title == "" || title == "-" {
		title = "Database Schema"
	}
	theme := "auto"
	switch strings.ToLower(strings.TrimSpace(opts.Theme)) {
	case "light":
		theme = "light"
	case "dark":
		theme = "dark"
	}

	var b strings.Builder
	b.Grow(64 * 1024)

	b.WriteString(`<!DOCTYPE html>
<html lang="zh-CN" data-theme="` + theme + `">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<script>
(function(){
  var t=document.documentElement.getAttribute('data-theme');
  window.__md2xThemeExplicit = (t==='light'||t==='dark');
  if(!window.__md2xThemeExplicit){
    document.documentElement.setAttribute('data-theme', window.matchMedia&&window.matchMedia('(prefers-color-scheme: dark)').matches?'dark':'light');
  }
})();
</script>
<title>`)
	b.WriteString(esc(title))
	b.WriteString(`</title>
<style>
`)
	b.WriteString(dbmlCSS)
	b.WriteString(`
</style>
</head>
<body>
<div class="shell">
`)

	// Header.
	fmt.Fprintf(&b, `<header class="top">
  <div class="top-main">
    <div class="brand"><span class="brand-mark">md2x</span><span class="brand-sub">schema</span></div>
    <h1>%s</h1>
    <div class="subline">%s</div>
    <div class="chips">
      <span class="chip"><b>%d</b> 表</span>
      <span class="chip"><b>%d</b> 字段</span>
      <span class="chip"><b>%d</b> 关系</span>
      <span class="chip"><b>%d</b> 枚举</span>
      <span class="chip"><b>%d</b> 分组</span>
    </div>
  </div>
  <div class="top-actions">
    <button class="icon-btn" id="theme-toggle" title="切换主题" aria-label="切换主题">◐</button>
  </div>
</header>
`, esc(title), esc(sourceLabel(sourceName, s)), s.Stats().Tables, s.Stats().Columns, s.Stats().Refs, s.Stats().Enums, s.Stats().Groups)

	// Tabs.
	b.WriteString(`<nav class="tabs" role="tablist">
  <button class="tab active" data-tab="diagram" role="tab" aria-selected="true">关系图</button>
  <button class="tab" data-tab="dictionary" role="tab" aria-selected="false">数据字典</button>
</nav>
`)

	// Diagram panel.
	b.WriteString(`<section class="panel" id="panel-diagram" role="tabpanel">
  <div class="toolbar">
    <label class="search"><span>⌕</span><input id="canvas-search" type="search" placeholder="搜索表或字段…" autocomplete="off"></label>
    <div class="zoom">
      <button class="ghost" id="zoom-out" title="缩小">−</button>
      <button class="ghost" id="zoom-reset" title="重置视图">1:1</button>
      <button class="ghost" id="zoom-in" title="放大">＋</button>
    </div>
    <div class="legend">
      <span><i class="dot one"></i>1</span>
      <span><i class="dot many"></i>N</span>
      <span class="legend-note">拖动平移 · 滚轮缩放 · 点击表聚焦</span>
    </div>
  </div>
`)
	if len(s.Tables) == 0 {
		b.WriteString(`<div class="empty"><div class="empty-icon">◇</div><h2>还没有表</h2><p>在 DBML 里写一个 <code>Table</code> 块，再重新渲染。</p></div>`)
	} else {
		b.WriteString(`<div class="canvas-wrap"><svg id="schema-svg" viewBox="0 0 `)
		fmt.Fprintf(&b, `%.0f %.0f`, d.Width, d.Height)
		b.WriteString(`" preserveAspectRatio="xMidYMid meet" role="img" aria-label="数据库关系图">
`)
		b.WriteString(svgDefs())
		b.WriteString(`<g id="viewport">
`)
		for _, g := range d.Groups {
			writeGroup(&b, g)
		}
		for _, n := range d.Nodes {
			writeNode(&b, n, s)
		}
		for _, e := range d.Edges {
			writeEdge(&b, e)
		}
		b.WriteString(`</g>
</svg></div>
`)
	}
	b.WriteString(`</section>
`)

	// Dictionary panel.
	b.WriteString(`<section class="panel hidden" id="panel-dictionary" role="tabpanel">
  <div class="toolbar">
    <label class="search"><span>⌕</span><input id="dict-search" type="search" placeholder="搜索表、字段、类型…" autocomplete="off"></label>
    <div class="result-count" id="dict-count"></div>
  </div>
`)
	if len(s.Tables) == 0 {
		b.WriteString(`<div class="empty"><p>没有可展示的字段。</p></div>`)
	} else {
		if s.Project != nil && s.Project.Note != "" {
			fmt.Fprintf(&b, `<div class="project-note"><b>%s</b><p>%s</p></div>`, esc(s.Project.Name), nl2br(esc(s.Project.Note)))
		}
		for _, t := range s.Tables {
			writeDictTable(&b, t, s)
		}
	}
	if len(s.Enums) > 0 {
		b.WriteString(`<h2 class="section-head">枚举</h2><div class="enum-grid">`)
		for _, e := range s.Enums {
			fmt.Fprintf(&b, `<div class="enum-card"><div class="enum-head">%s</div><ul>`, esc(e.Name))
			for _, v := range e.Values {
				fmt.Fprintf(&b, `<li><code>%s</code>`, esc(v.Name))
				if v.Note != "" {
					fmt.Fprintf(&b, `<span>%s</span>`, esc(v.Note))
				}
				b.WriteString(`</li>`)
			}
			b.WriteString(`</ul></div>`)
		}
		b.WriteString(`</div>`)
	}
	if len(s.Warnings) > 0 {
		b.WriteString(`<details class="warnings"><summary>解析警告（`)
		fmt.Fprintf(&b, `%d`, len(s.Warnings))
		b.WriteString(`）</summary><ul>`)
		for _, w := range s.Warnings {
			fmt.Fprintf(&b, `<li>%s</li>`, esc(w))
		}
		b.WriteString(`</ul></details>`)
	}
	b.WriteString(`</section>
</div>
<script>
`)
	b.WriteString(dbmlJS)
	b.WriteString(`
</script>
</body>
</html>
`)

	return &Result{HTML: []byte(b.String()), Title: title, Warnings: s.Warnings, Stats: s.Stats()}, nil
}

func svgDefs() string {
	return `<defs>
  <marker id="m-one" viewBox="0 0 10 10" refX="8" refY="5" markerWidth="9" markerHeight="9" orient="auto-start-reverse"><path d="M8 1 V9" fill="none" stroke="var(--edge)" stroke-width="1.6"/></marker>
  <marker id="m-many" viewBox="0 0 12 10" refX="10" refY="5" markerWidth="11" markerHeight="10" orient="auto-start-reverse"><path d="M10 1 L3 5 L10 9 M10 5 H3" fill="none" stroke="var(--edge)" stroke-width="1.5" stroke-linecap="round"/></marker>
</defs>
`
}

func writeGroup(b *strings.Builder, g GroupBox) {
	color := safeColor(g.Color)
	fmt.Fprintf(b, `<g class="group-box" data-group="%s"><rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="14" fill="%s" fill-opacity="0.08" stroke="%s" stroke-opacity="0.45" stroke-dasharray="5 5"/><text x="%.1f" y="%.1f" class="group-label" fill="%s">%s</text></g>`+"\n",
		esc(g.Group.Name), g.X, g.Y, g.W, g.H, color, color, g.X+14, g.Y+20, color, esc(g.Group.Name))
}

func writeEdge(b *strings.Builder, e *Edge) {
	class := "edge"
	if e.Back {
		class += " back"
	}
	if e.Ref.Rel == "<>" {
		class += " m2m"
	}
	label := fmt.Sprintf("%s.%s %s %s.%s · %s", e.Ref.FromTable, e.Ref.FromCol, e.Ref.Rel, e.Ref.ToTable, e.Ref.ToCol, e.Ref.Label())
	fmt.Fprintf(b, `<g class="%s" data-from="%s" data-to="%s"><title>%s</title><path d="%s" marker-start="url(#m-%s)" marker-end="url(#m-%s)"/></g>`+"\n",
		class, esc(e.Ref.FromTable), esc(e.Ref.ToTable), esc(label), e.Path, e.FromMarker, e.ToMarker)
}

func writeNode(b *strings.Builder, n *Node, s *Schema) {
	t := n.Table
	color := groupColorFor(s, t.Group)
	fkSet := map[string]bool{}
	for _, r := range s.Refs {
		if r.FromTable == t.Name {
			fkSet[r.FromCol] = true
		}
	}
	search := t.Name + " " + t.Alias + " " + t.Note
	for _, c := range t.Columns {
		search += " " + c.Name + " " + c.Type + " " + c.Note
	}
	fmt.Fprintf(b, `<g class="tbl" data-table="%s" data-search="%s" transform="translate(%.1f %.1f)">`+"\n",
		esc(t.Name), esc(search), n.X, n.Y)
	fmt.Fprintf(b, `<rect class="node-bg" width="%.1f" height="%.1f" rx="10"/>`+"\n", n.W, n.H)
	fmt.Fprintf(b, `<rect class="node-stripe" width="%.1f" height="4" rx="2" fill="%s"/>`+"\n", n.W, color)
	fmt.Fprintf(b, `<rect class="node-head" x="0" y="4" width="%.1f" height="%.1f" rx="6" fill="%s" fill-opacity="0.12"/>`+"\n", n.W, headerH-4, color)
	fmt.Fprintf(b, `<text x="14" y="28" class="t-name">%s</text>`+"\n", esc(truncateRunes(t.DisplayName(), 22)))
	if t.Alias != "" {
		fmt.Fprintf(b, `<text x="14" y="40" class="t-alias">%s</text>`+"\n", esc(truncateRunes(t.Name, 32)))
	}
	if t.Group != "" {
		fmt.Fprintf(b, `<text x="%.1f" y="27" text-anchor="end" class="t-group" fill="%s">%s</text>`+"\n", n.W-12, color, esc(truncateRunes(t.Group, 14)))
	}
	if t.Comment != "" {
		fmt.Fprintf(b, `<text x="%.1f" y="40" text-anchor="end" class="t-comment">%s</text>`+"\n", n.W-12, esc(truncateRunes(t.Comment, 20)))
	}

	for i := 0; i < n.Visible; i++ {
		y := headerH + float64(i)*rowH
		if i%2 == 1 {
			fmt.Fprintf(b, `<rect x="0" y="%.1f" width="%.1f" height="%.1f" fill="var(--fg)" opacity="0.028"/>`+"\n", y, n.W, rowH)
		}
		if len(t.Columns) == 0 {
			fmt.Fprintf(b, `<text x="14" y="%.1f" class="c-empty">（无字段）</text>`+"\n", y+16)
			break
		}
		c := t.Columns[i]
		nameClass := "c-name"
		if fkSet[c.Name] {
			nameClass += " c-fk"
		}
		fmt.Fprintf(b, `<text x="16" y="%.1f" class="%s">%s</text>`+"\n", y+16, nameClass, esc(truncateRunes(c.Name, 20)))
		if c.PK {
			fmt.Fprintf(b, `<circle cx="8" cy="%.1f" r="2.2" class="c-pk-dot"/>`+"\n", y+12)
		}
		typeText := truncateRunes(c.Type, 18)
		typeW := float64(len([]rune(typeText))) * 5.9
		marks := columnMarks(c)
		if marks != "" {
			fmt.Fprintf(b, `<text x="%.1f" y="%.1f" text-anchor="end" class="c-marks">%s</text>`+"\n", n.W-14-typeW-7, y+16, esc(marks))
		}
		fmt.Fprintf(b, `<text x="%.1f" y="%.1f" text-anchor="end" class="c-type" opacity="0.9">%s</text>`+"\n", n.W-14, y+16, esc(typeText))
	}
	if n.Hidden > 0 {
		fmt.Fprintf(b, `<text x="14" y="%.1f" class="c-empty">+%d 列…</text>`+"\n", headerH+float64(n.Visible)*rowH+14, n.Hidden)
	}
	b.WriteString(`</g>` + "\n")
}

func writeDictTable(b *strings.Builder, t *Table, s *Schema) {
	search := t.Name + " " + t.Alias + " " + t.Note
	for _, c := range t.Columns {
		search += " " + c.Name + " " + c.Type + " " + c.Note
	}
	fmt.Fprintf(b, `<section class="dict-card" data-search="%s" id="tbl-%s">
<header class="dict-head">
  <div><h3>%s`, esc(search), esc(slug(t.Name)), esc(t.Name))
	if t.Alias != "" {
		fmt.Fprintf(b, ` <span class="alias">as %s</span>`, esc(t.Alias))
	}
	b.WriteString(`</h3>`)
	var meta []string
	if t.Group != "" {
		meta = append(meta, "分组 "+t.Group)
	}
	if t.Comment != "" {
		meta = append(meta, t.Comment)
	}
	if len(t.Columns) > 0 {
		meta = append(meta, fmt.Sprintf("%d 字段", len(t.Columns)))
	}
	if len(meta) > 0 {
		fmt.Fprintf(b, `<div class="meta">%s</div>`, esc(strings.Join(meta, " · ")))
	}
	b.WriteString(`</div>`)
	if t.Group != "" {
		fmt.Fprintf(b, `<span class="group-chip" style="--gc:%s">%s</span>`, safeColor(groupColorFor(s, t.Group)), esc(t.Group))
	}
	b.WriteString(`</header>`)
	if t.Note != "" {
		fmt.Fprintf(b, `<p class="note">%s</p>`, nl2br(esc(t.Note)))
	}
	b.WriteString(`<div class="table-wrap"><table><thead><tr><th>字段</th><th>类型</th><th>约束</th><th>默认值</th><th>说明</th></tr></thead><tbody>`)
	if len(t.Columns) == 0 {
		b.WriteString(`<tr><td colspan="5" class="muted">无字段</td></tr>`)
	}
	for _, c := range t.Columns {
		var cons []string
		if c.PK {
			cons = append(cons, `<span class="badge pk">PK</span>`)
		}
		if fk := fkTarget(s, t.Name, c.Name); fk != "" {
			cons = append(cons, `<span class="badge fk">FK</span><span class="fk-target">→ `+esc(fk)+`</span>`)
		}
		if c.Unique {
			cons = append(cons, `<span class="badge uq">UQ</span>`)
		}
		if c.NotNull {
			cons = append(cons, `<span class="badge nn">NN</span>`)
		}
		if c.Increment {
			cons = append(cons, `<span class="badge inc">INC</span>`)
		}
		if len(cons) == 0 {
			cons = append(cons, `<span class="muted">—</span>`)
		}
		def := `<span class="muted">—</span>`
		if c.Default != "" {
			def = `<code>` + esc(c.Default) + `</code>`
		}
		note := `<span class="muted">—</span>`
		if c.Note != "" {
			note = nl2br(esc(c.Note))
		}
		fmt.Fprintf(b, `<tr><td><code class="colname">%s</code></td><td><code class="type">%s</code></td><td class="cons">%s</td><td>%s</td><td class="note-cell">%s</td></tr>`,
			esc(c.Name), esc(c.Type), strings.Join(cons, " "), def, note)
	}
	b.WriteString(`</tbody></table></div>`)

	if len(t.Indexes) > 0 {
		b.WriteString(`<div class="card-foot"><span class="foot-label">索引</span><ul class="idx">`)
		for _, idx := range t.Indexes {
			var flags []string
			if idx.PK {
				flags = append(flags, "PK")
			}
			if idx.Unique {
				flags = append(flags, "UNIQUE")
			}
			if idx.Name != "" {
				flags = append(flags, idx.Name)
			}
			if idx.Type != "" {
				flags = append(flags, idx.Type)
			}
			suffix := ""
			if len(flags) > 0 {
				suffix = ` <span class="muted">(` + esc(strings.Join(flags, ", ")) + `)</span>`
			}
			fmt.Fprintf(b, `<li><code>(%s)</code>%s</li>`, esc(strings.Join(idx.Columns, ", ")), suffix)
		}
		b.WriteString(`</ul></div>`)
	}
	out := make([]string, 0, 4)
	for _, r := range s.Refs {
		if r.FromTable != t.Name {
			continue
		}
		out = append(out, fmt.Sprintf(`<li><code>%s</code> → <code>%s.%s</code> <span class="muted">%s</span></li>`, esc(r.FromCol), esc(r.ToTable), esc(r.ToCol), esc(r.Label())))
	}
	if len(out) > 0 {
		b.WriteString(`<div class="card-foot"><span class="foot-label">引用</span><ul class="idx">`)
		b.WriteString(strings.Join(out, ""))
		b.WriteString(`</ul></div>`)
	}
	b.WriteString(`</section>` + "\n")
}

func fkTarget(s *Schema, table, col string) string {
	for _, r := range s.Refs {
		if r.FromTable == table && r.FromCol == col {
			return r.ToTable + "." + r.ToCol
		}
	}
	return ""
}

func groupColorFor(s *Schema, group string) string {
	if group == "" {
		return "#4c8dff"
	}
	for i, g := range s.Groups {
		if g.Name == group {
			if g.Color != "" {
				return safeColor(g.Color)
			}
			return groupColor(i, g.Name)
		}
	}
	return "#4c8dff"
}

func columnMarks(c *Column) string {
	var m []string
	if c.PK {
		m = append(m, "PK")
	}
	if c.Unique {
		m = append(m, "UQ")
	}
	if c.NotNull {
		m = append(m, "NN")
	}
	return strings.Join(m, " ")
}

func constraintTitle(c *Column) string {
	t := ""
	if c.PK {
		t += " primary key"
	}
	if c.Unique {
		t += " unique"
	}
	if c.NotNull {
		t += " not null"
	}
	if c.Increment {
		t += " increment"
	}
	return t
}

func noteTitle(note string) string {
	if note == "" {
		return ""
	}
	return " · " + note
}

func sourceLabel(sourceName string, s *Schema) string {
	label := sourceName
	if label == "" || label == "-" {
		label = "stdin"
	}
	if s.Project != nil {
		if s.Project.DatabaseType != "" {
			label += " · " + s.Project.DatabaseType
		}
	}
	return label
}

func baseName(p string) string {
	p = strings.ReplaceAll(p, "\\", "/")
	if i := strings.LastIndex(p, "/"); i >= 0 {
		p = p[i+1:]
	}
	return p
}

func esc(s string) string { return html.EscapeString(s) }

func nl2br(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\n", "<br>")
	return s
}

func truncateRunes(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= n {
		return string(r)
	}
	return string(r[:n-1]) + "…"
}

func slug(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			b.WriteRune(r)
		} else if r == '.' || r == ' ' {
			b.WriteByte('-')
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "table"
	}
	return out
}

func safeColor(c string) string {
	c = strings.TrimSpace(c)
	if len(c) == 7 && c[0] == '#' {
		ok := true
		for _, r := range c[1:] {
			if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')) {
				ok = false
				break
			}
		}
		if ok {
			return c
		}
	}
	if len(c) == 4 && c[0] == '#' {
		return c
	}
	return "#4c8dff"
}
