// Package preview renders files into a stable cache directory and opens the
// result in the user's browser. It is the no-server counterpart of a preview UI.
package preview

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/yujinping/md2x/internal/render"
)

// Options configures a preview run.
type Options struct {
	Open      bool
	Theme     string
	Template  string
	Vars      map[string]string
	FullWidth bool
	Title     string
	Diagram   string
	// Bundle renders a whole directory as one aggregated HTML page instead of
	// one page per document. Directories only; a single file ignores it.
	Bundle bool
	// Exclude leaves matching paths and directories out of the render. It
	// applies to both bundled and per-page folder previews.
	Exclude []string
}

// Page is one rendered source file.
type Page struct {
	Input    string   `json:"input"`
	Output   string   `json:"output"`
	Rel      string   `json:"rel"`
	Title    string   `json:"title"`
	Kind     string   `json:"kind"`
	Bytes    int      `json:"bytes"`
	Warnings []string `json:"warnings,omitempty"`

	// needsDocTree is true when the chosen template has a sidebar navigation
	// slot; preview fills it after every page title is known.
	needsDocTree bool
}

// Result describes a completed preview.
type Result struct {
	Kind     string   `json:"kind"` // file | folder | bundle
	Input    string   `json:"input"`
	Root     string   `json:"root"`
	Output   string   `json:"output"`
	Opened   bool     `json:"opened"`
	Docs     int      `json:"docs,omitempty"`  // bundle: documents merged
	Bytes    int      `json:"bytes,omitempty"` // bundle: HTML size
	Pages    []Page   `json:"pages"`
	Warnings []string `json:"warnings"`
}

const (
	maxPages = 500
	maxBytes = 16 << 20
)

var skipDirs = map[string]bool{
	".git": true, ".hg": true, ".svn": true, "node_modules": true,
	"vendor": true, "dist": true, "build": true, "target": true,
	".gocache": true, ".venv": true, "venv": true, "__pycache__": true,
	".idea": true, ".vscode": true, "bin": true, "obj": true,
}

// Run renders path (a file or a directory) into the user cache and returns the
// page that should be opened. The cache path is stable for a given source path,
// so refreshing the browser tab shows the latest content.
func Run(path string, opts Options) (*Result, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, err
	}

	cacheRoot, err := cacheRoot()
	if err != nil {
		return nil, err
	}
	target := filepath.Join(cacheRoot, previewKey(abs))
	if err := ensureWithin(cacheRoot, target); err != nil {
		return nil, err
	}
	if err := os.RemoveAll(target); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(target, 0o755); err != nil {
		return nil, err
	}

	opts.Exclude = render.NormalizeExcludes(opts.Exclude)
	res := &Result{Input: abs, Root: target, Warnings: []string{}}
	if !info.IsDir() {
		res.Kind = "file"
		page, err := renderPage(abs, target, filepath.Base(abs), opts, false)
		if err != nil {
			return nil, err
		}
		pages := []Page{*page}
		if err := injectDocTree(pages); err != nil {
			return nil, err
		}
		res.Pages = pages
		res.Output = page.Output
	} else if opts.Bundle {
		bundle, err := render.Aggregate(abs, render.AggregateOptions{
			Exclude:   opts.Exclude,
			Template:  opts.Template,
			Theme:     opts.Theme,
			Vars:      opts.Vars,
			FullWidth: opts.FullWidth,
			Title:     opts.Title,
			Diagram:   opts.Diagram,
		})
		if err != nil {
			return nil, err
		}
		res.Kind = "bundle"
		res.Docs = bundle.Docs
		res.Bytes = len(bundle.HTML)
		res.Warnings = append(res.Warnings, bundle.Warnings...)
		res.Pages = []Page{}
		res.Output = filepath.Join(target, "index.html")
		if err := writeFile(res.Output, bundle.HTML); err != nil {
			return nil, err
		}
	} else {
		res.Kind = "folder"
		pages, warnings, err := renderFolder(abs, target, opts)
		if err != nil {
			return nil, err
		}
		if len(pages) == 0 {
			return nil, fmt.Errorf("no .md, .markdown or .dbml files under %s", abs)
		}
		res.Pages = pages
		res.Warnings = append(res.Warnings, warnings...)
		if err := injectDocTree(pages); err != nil {
			return nil, err
		}
		res.Output = filepath.Join(target, "index.html")
		if home := homePage(pages); home != nil {
			// README.md is the folder homepage: serve its render as index.html.
			// The page itself also stays at README.md.html so relative links and
			// the files surrounding it keep working.
			data, err := os.ReadFile(home.Output)
			if err != nil {
				return nil, err
			}
			if err := writeFile(res.Output, data); err != nil {
				return nil, err
			}
		} else {
			title := strings.TrimSpace(opts.Title)
			if title == "" {
				title = filepath.Base(abs)
			}
			index := render.InjectHeadMeta(folderIndex(title, abs, pages, warnings), title,
				fmt.Sprintf("%s 的本地目录页：%d 个页面，由 md2x preview 生成。", title, len(pages)))
			if err := writeFile(res.Output, []byte(index)); err != nil {
				return nil, err
			}
		}
	}

	if opts.Open {
		if err := openBrowser(res.Output); err != nil {
			res.Warnings = append(res.Warnings, "cannot open browser: "+err.Error())
		} else {
			res.Opened = true
		}
	}
	return res, nil
}

func cacheRoot() (string, error) {
	var candidates []string
	if override := strings.TrimSpace(os.Getenv("MD2X_CACHE_DIR")); override != "" {
		candidates = append(candidates, override)
	}
	if base, err := os.UserCacheDir(); err == nil {
		candidates = append(candidates, filepath.Join(base, "md2x", "preview"))
	}
	candidates = append(candidates, filepath.Join(os.TempDir(), "md2x", "preview"))
	var lastErr error
	for _, root := range candidates {
		if err := os.MkdirAll(root, 0o755); err != nil {
			lastErr = err
			continue
		}
		return root, nil
	}
	if lastErr == nil {
		lastErr = errors.New("no writable cache directory")
	}
	return "", lastErr
}

func previewKey(abs string) string {
	sum := sha256.Sum256([]byte(abs))
	name := sanitizeName(filepath.Base(abs))
	if len([]rune(name)) > 40 {
		name = string([]rune(name)[:40])
	}
	if name == "" || name == "." {
		name = "preview"
	}
	return name + "-" + hex.EncodeToString(sum[:5])
}

func sanitizeName(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '-' || r == '_' || r == '.':
			b.WriteRune(r)
		case r >= 0x4e00 && r <= 0x9fff:
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	return strings.Trim(b.String(), "-.")
}

func ensureWithin(root, path string) error {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return err
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return errors.New("preview path escapes the cache directory")
	}
	return nil
}

func renderPage(input, target, rel string, opts Options, rewriteLinks bool) (*Page, error) {
	outRel := filepath.ToSlash(rel) + ".html"
	outPath := filepath.Join(target, filepath.FromSlash(outRel))
	res, err := render.File(input, render.Options{
		Template:     opts.Template,
		Theme:        opts.Theme,
		Vars:         opts.Vars,
		FullWidth:    opts.FullWidth,
		Title:        opts.Title,
		SourcePath:   filepath.ToSlash(rel),
		DocTree:      render.DocTreeMarker,
		Diagram:      opts.Diagram,
		RewriteLinks: rewriteLinks,
	})
	if err != nil {
		return nil, err
	}
	if err := writeFile(outPath, res.HTML); err != nil {
		return nil, err
	}
	return &Page{
		Input:        input,
		Output:       outPath,
		Rel:          filepath.ToSlash(rel),
		Title:        res.Title,
		Kind:         res.Kind,
		Bytes:        len(res.HTML),
		Warnings:     res.Warnings,
		needsDocTree: res.UsesDocTree,
	}, nil
}

func renderFolder(root, target string, opts Options) ([]Page, []string, error) {
	pages := []Page{}
	warnings := []string{}
	limitHit := false

	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			warnings = append(warnings, path+": "+err.Error())
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if path == root {
			return nil
		}
		name := d.Name()
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			warnings = append(warnings, path+": "+relErr.Error())
			return nil
		}
		slashRel := filepath.ToSlash(rel)
		if d.IsDir() {
			if skipDirs[strings.ToLower(name)] || strings.HasPrefix(name, ".") {
				return fs.SkipDir
			}
			if render.Excluded(slashRel, opts.Exclude) {
				return fs.SkipDir
			}
			return nil
		}
		if render.Excluded(slashRel, opts.Exclude) {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(name))
		if ext != ".md" && ext != ".markdown" && ext != ".dbml" {
			return nil
		}
		if strings.HasPrefix(name, ".") {
			return nil
		}
		if len(pages) >= maxPages {
			limitHit = true
			return fs.SkipAll
		}
		info, err := d.Info()
		if err != nil {
			warnings = append(warnings, path+": "+err.Error())
			return nil
		}
		if info.Size() > maxBytes {
			warnings = append(warnings, fmt.Sprintf("%s: skipped (%d MB > %d MB)", path, info.Size()>>20, maxBytes>>20))
			return nil
		}
		pageOpts := opts
		pageOpts.Title = "" // --title belongs to the folder index, not every page
		if isHomeDoc(rel) {
			pageOpts.Title = opts.Title // the README page is the folder homepage
		}
		page, err := renderPage(path, target, rel, pageOpts, true)
		if err != nil {
			warnings = append(warnings, filepath.ToSlash(rel)+": "+err.Error())
			return nil
		}
		pages = append(pages, *page)
		return nil
	})
	if err != nil {
		return nil, warnings, err
	}
	if limitHit {
		warnings = append(warnings, fmt.Sprintf("only the first %d files were rendered", maxPages))
	}
	sort.Slice(pages, func(i, j int) bool { return pages[i].Rel < pages[j].Rel })
	return pages, warnings, nil
}

// injectDocTree fills the sidebar file list of templates that declare a
// {{DOC_TREE}} slot. Pages are rendered before the full list of titles is
// known, so the slot is filled in a second, cheap pass over the written HTML.
func injectDocTree(pages []Page) error {
	if len(pages) == 0 {
		return nil
	}
	needed := false
	for _, p := range pages {
		if p.needsDocTree {
			needed = true
			break
		}
	}
	if !needed {
		return nil
	}

	// A single page has no directory to navigate; leave the file tab empty and
	// let the template fall back to the chapter list.
	if len(pages) < 2 {
		for i := range pages {
			if !pages[i].needsDocTree {
				continue
			}
			raw, err := os.ReadFile(pages[i].Output)
			if err != nil {
				return err
			}
			raw = bytes.ReplaceAll(raw, []byte(render.DocTreeMarker), nil)
			if err := writeFile(pages[i].Output, raw); err != nil {
				return err
			}
			pages[i].Bytes = len(raw)
		}
		return nil
	}

	items := make([]render.NavItem, len(pages))
	for i, p := range pages {
		title := strings.TrimSpace(p.Title)
		if title == "" {
			title = filepath.Base(p.Rel)
		}
		items[i] = render.NavItem{Title: title, Path: p.Rel, Kind: p.Kind}
	}
	for i := range pages {
		if !pages[i].needsDocTree {
			continue
		}
		for j := range items {
			items[j].Href = navHref(pages[i].Rel, pages[j].Rel)
		}
		nav := render.DocTreeHTML(items, navHref(pages[i].Rel, pages[i].Rel))
		raw, err := os.ReadFile(pages[i].Output)
		if err != nil {
			return err
		}
		marker := []byte(render.DocTreeMarker)
		if !bytes.Contains(raw, marker) {
			continue
		}
		raw = bytes.ReplaceAll(raw, marker, []byte(nav))
		if err := writeFile(pages[i].Output, raw); err != nil {
			return err
		}
		pages[i].Bytes = len(raw)
	}
	return nil
}

// navHref returns a URL path from one rendered page to another, keeping the
// result valid when the preview is opened from file://.
func navHref(fromRel, toRel string) string {
	from := path.Dir(path.Clean(filepath.ToSlash(fromRel) + ".html"))
	target := filepath.ToSlash(toRel) + ".html"
	rel, err := filepath.Rel(from, target)
	if err != nil {
		rel = target
	}
	parts := strings.Split(filepath.ToSlash(rel), "/")
	for i, part := range parts {
		if part == "." || part == ".." {
			continue
		}
		parts[i] = url.PathEscape(part)
	}
	return strings.Join(parts, "/")
}

// isHomeDoc reports whether rel is a README at the root of the previewed folder.
func isHomeDoc(rel string) bool {
	rel = filepath.ToSlash(rel)
	if filepath.Dir(rel) != "." {
		return false
	}
	switch strings.ToLower(filepath.Base(rel)) {
	case "readme.md", "readme.markdown":
		return true
	default:
		return false
	}
}

// homePage returns the rendered README that doubles as the folder homepage.
// An exact "README.md" wins over other spellings such as "readme.md".
func homePage(pages []Page) *Page {
	for i := range pages {
		if pages[i].Rel == "README.md" {
			return &pages[i]
		}
	}
	for i := range pages {
		if isHomeDoc(pages[i].Rel) {
			return &pages[i]
		}
	}
	return nil
}

func writeFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".md2x-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		// Windows cannot replace an existing file with Rename.
		if runtime.GOOS == "windows" {
			_ = os.Remove(path)
			if err2 := os.Rename(tmp, path); err2 == nil {
				return nil
			}
		}
		return err
	}
	return nil
}

func openBrowser(path string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", path)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", path)
	default:
		cmd = exec.Command("xdg-open", path)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

func folderIndex(title, root string, pages []Page, warnings []string) string {
	type section struct {
		dir   string
		pages []Page
	}
	byDir := map[string][]Page{}
	for _, p := range pages {
		dir := filepath.ToSlash(filepath.Dir(p.Rel))
		if dir == "." {
			dir = ""
		}
		byDir[dir] = append(byDir[dir], p)
	}
	dirs := make([]string, 0, len(byDir))
	for dir := range byDir {
		dirs = append(dirs, dir)
	}
	sort.Strings(dirs)
	var sections []section
	for _, dir := range dirs {
		ps := byDir[dir]
		sort.Slice(ps, func(i, j int) bool { return ps[i].Rel < ps[j].Rel })
		sections = append(sections, section{dir: dir, pages: ps})
	}

	var b strings.Builder
	b.WriteString(`<!DOCTYPE html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>`)
	b.WriteString(html.EscapeString(title))
	b.WriteString(` · md2x preview</title>
<style>
:root{--bg:#f5f7fb;--panel:#fff;--fg:#1c2533;--muted:#64748b;--line:#dde5f0;--accent:#2f6feb;--accent-soft:#eaf1ff;--shadow:0 10px 30px rgba(23,43,77,.07)}
@media (prefers-color-scheme: dark){:root{--bg:#0f141b;--panel:#171e28;--fg:#e6edf6;--muted:#93a2b5;--line:#293445;--accent:#7aa2ff;--accent-soft:#1d2a44;--shadow:0 10px 30px rgba(0,0,0,.28)}}
*{box-sizing:border-box}
body{margin:0;background:var(--bg);color:var(--fg);font:15px/1.6 -apple-system,BlinkMacSystemFont,"Segoe UI","Noto Sans SC",sans-serif}
.shell{max-width:980px;margin:0 auto;padding:48px 24px 80px}
.brand{display:flex;align-items:center;gap:8px;color:var(--muted);font-size:12px;letter-spacing:.12em;text-transform:uppercase}
.brand b{color:var(--fg);font-size:14px;letter-spacing:0;text-transform:none}
h1{font-size:clamp(26px,4vw,38px);line-height:1.15;margin:18px 0 8px;letter-spacing:-.02em}
.sub{color:var(--muted);font-size:13px;overflow-wrap:anywhere}
.stats{display:flex;gap:8px;margin:20px 0 28px;flex-wrap:wrap}
.chip{border:1px solid var(--line);border-radius:999px;padding:4px 10px;font-size:12px;color:var(--muted);background:var(--panel)}
.chip b{color:var(--fg)}
.section{margin:26px 0 8px;font-size:12px;font-weight:650;letter-spacing:.08em;text-transform:uppercase;color:var(--muted)}
.list{display:grid;gap:10px}
.card{display:flex;align-items:center;gap:14px;padding:14px 16px;background:var(--panel);border:1px solid var(--line);border-radius:12px;text-decoration:none;color:inherit;box-shadow:var(--shadow);transition:border-color .15s,transform .15s}
.card:hover{border-color:var(--accent);transform:translateY(-1px)}
.kind{flex:none;width:42px;height:42px;border-radius:10px;display:grid;place-items:center;background:var(--accent-soft);color:var(--accent);font-size:11px;font-weight:700;letter-spacing:.04em}
.card-main{min-width:0;flex:1;display:flex;flex-direction:column;gap:2px}
.card-title{font-weight:620;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.card-path{color:var(--muted);font-size:12px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.arrow{color:var(--muted)}
.empty{padding:40px;text-align:center;color:var(--muted)}
.warnings{margin-top:28px;border:1px solid var(--line);border-radius:12px;padding:12px 16px;background:var(--panel);color:var(--muted);font-size:13px}
.warnings summary{cursor:pointer}
.warnings li{margin:4px 0;overflow-wrap:anywhere}
footer{margin-top:40px;color:var(--muted);font-size:12px}
</style>
</head>
<body><div class="shell">
<div class="brand"><b>md2x</b><span>preview</span></div>
<h1>`)
	b.WriteString(html.EscapeString(title))
	b.WriteString(`</h1>
<div class="sub">`)
	b.WriteString(html.EscapeString(root))
	b.WriteString(`</div>
<div class="stats"><span class="chip"><b>`)
	b.WriteString(fmt.Sprintf("%d", len(pages)))
	b.WriteString(`</b> 个文件</span><span class="chip">`)
	b.WriteString(time.Now().Format("2006-01-02 15:04"))
	b.WriteString(`</span></div>
`)
	if len(pages) == 0 {
		b.WriteString(`<div class="empty">没有可预览的 Markdown 或 DBML 文件。</div>`)
	}
	for _, s := range sections {
		label := s.dir
		if label == "" {
			label = "根目录"
		}
		b.WriteString(`<div class="section">` + html.EscapeString(label) + `</div><div class="list">`)
		for _, p := range s.pages {
			kind := "MD"
			if p.Kind == "dbml" {
				kind = "DBML"
			}
			b.WriteString(`<a class="card" href="` + html.EscapeString(hrefPath(p.Output, root)) + `"><span class="kind">` + kind + `</span><span class="card-main"><span class="card-title">`)
			title := p.Title
			if title == "" {
				title = filepath.Base(p.Rel)
			}
			b.WriteString(html.EscapeString(title))
			b.WriteString(`</span><span class="card-path">` + html.EscapeString(p.Rel) + `</span></span><span class="arrow">→</span></a>`)
		}
		b.WriteString(`</div>`)
	}
	if len(warnings) > 0 {
		b.WriteString(`<details class="warnings"><summary>渲染警告（` + fmt.Sprintf("%d", len(warnings)) + `）</summary><ul>`)
		for _, w := range warnings {
			b.WriteString(`<li>` + html.EscapeString(w) + `</li>`)
		}
		b.WriteString(`</ul></details>`)
	}
	b.WriteString(`<footer>由 md2x 生成 · 刷新页面即可看到最新渲染结果</footer>
</div></body></html>`)
	return b.String()
}

func hrefPath(target, root string) string {
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return filepath.ToSlash(target)
	}
	parts := strings.Split(filepath.ToSlash(rel), "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	return strings.Join(parts, "/")
}
