package render

import (
	"html"
	"path"
	"sort"
	"strings"
)

// DocTreeMarker is the placeholder a preview leaves in each page and replaces
// with the real file navigation once every page title is known. Render on its
// own leaves the slot empty, so a single exported page has no dead links.
const DocTreeMarker = "<!--md2x:doc-tree-->"

// NavItem is one document in the folder navigation shown by the catalog
// template. Href is relative to the page the navigation is written into.
type NavItem struct {
	Href  string
	Title string
	Path  string // source path relative to the previewed folder
	Kind  string // markdown | dbml
}

// DocTreeHTML renders the document list grouped by directory. The current page
// gets aria-current so the template can mark it without extra JavaScript.
func DocTreeHTML(items []NavItem, currentHref string) string {
	if len(items) == 0 {
		return ""
	}

	type group struct {
		dir   string
		items []NavItem
	}
	groups := make([]group, 0, 4)
	index := map[string]int{}
	for _, item := range items {
		dir := path.Dir(strings.ReplaceAll(item.Path, "\\", "/"))
		if dir == "." {
			dir = ""
		}
		i, ok := index[dir]
		if !ok {
			i = len(groups)
			index[dir] = i
			groups = append(groups, group{dir: dir})
		}
		groups[i].items = append(groups[i].items, item)
	}
	rank := func(dir string) string {
		if dir == "" {
			return "\x00"
		}
		return dir
	}
	sort.SliceStable(groups, func(i, j int) bool { return rank(groups[i].dir) < rank(groups[j].dir) })
	for i := range groups {
		sort.SliceStable(groups[i].items, func(a, b int) bool {
			return docSortKey(groups[i].items[a].Path) < docSortKey(groups[i].items[b].Path)
		})
	}

	var b strings.Builder
	b.WriteString(`<div class="doc-groups">`)
	for _, g := range groups {
		label := g.dir
		if label == "" {
			label = "根目录"
		}
		b.WriteString(`<section class="doc-group"><div class="doc-group-label">`)
		b.WriteString(html.EscapeString(label))
		b.WriteString(`</div>`)
		for _, item := range g.items {
			title := strings.TrimSpace(item.Title)
			if title == "" {
				title = path.Base(strings.ReplaceAll(item.Path, "\\", "/"))
			}
			current := item.Href != "" && item.Href == currentHref
			b.WriteString(`<a class="doc-link`)
			if current {
				b.WriteString(` is-current" aria-current="page`)
			}
			b.WriteString(`" href="`)
			b.WriteString(html.EscapeString(item.Href))
			b.WriteString(`"><span class="doc-title">`)
			b.WriteString(html.EscapeString(title))
			b.WriteString(`</span><span class="doc-path">`)
			b.WriteString(html.EscapeString(item.Path))
			b.WriteString(`</span></a>`)
		}
		b.WriteString(`</section>`)
	}
	b.WriteString(`</div>`)
	return b.String()
}

// docSortKey puts a README first in its directory (it is the folder homepage in
// preview) and keeps everything else in path order.
func docSortKey(p string) string {
	p = strings.ReplaceAll(p, "\\", "/")
	switch strings.ToLower(path.Base(p)) {
	case "readme.md", "readme.markdown":
		return "\x00" + p
	default:
		return p
	}
}
