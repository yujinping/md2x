package render

// Options configures a Markdown render.
type Options struct {
	// Template is a built-in ID (sample/docs/catalog/paper) or a path to a
	// template directory / HTML file. Empty selects "sample".
	Template string
	// Theme is auto, light, or dark.
	Theme string
	// Vars overrides template CSS variables declared in template.json.
	Vars map[string]string
	// FullWidth removes the reading-width cap and hides sidebars.
	FullWidth bool
	// Title overrides the front-matter / first-heading title.
	Title string
	// BaseDir resolves relative images and links. Defaults to the input's dir.
	BaseDir string
	// SourcePath is the path shown in the page header. Folder previews pass the
	// path relative to the previewed directory; single files use the base name.
	SourcePath string
	// DocTree is sidebar navigation HTML. It is normally left empty by render
	// and injected by preview once every page title is known.
	DocTree string
	// Diagram selects how Mermaid fences are handled: auto (D2 for flowcharts,
	// static SVG for the rest when tools are available), d2, svg, or mermaid
	// (runtime rendering). Empty behaves like auto.
	Diagram string
	// RewriteLinks maps relative .md/.markdown/.dbml links to the .html files
	// a folder preview writes (a.md -> a.md.html, b.dbml -> b.dbml.html).
	RewriteLinks bool
	// Embed renders the host-embed page: no site chrome, a concrete theme, the
	// postMessage bridge, and message link mode.
	Embed bool
	// Fragment is reserved for a later release and rejected by the CLI.
	Fragment bool
	// Root bounds local image and link resolution. Empty means no boundary.
	Root string
	// StrictRoot turns a root escape into an error instead of a warning.
	StrictRoot bool
	// LinkMode is html (default) or message (local Markdown/DBML links carry
	// data-md2x-href for the embed bridge).
	LinkMode string
	// MaxOutput caps the produced HTML in bytes. 0 means unlimited.
	MaxOutput int64
	// NoNetwork guarantees external URLs are never fetched by md2x.
	NoNetwork bool
}

// Result is the in-memory output of one render.
type Result struct {
	HTML        []byte
	Title       string
	Kind        string // markdown | dbml
	Warnings    []string
	HasMermaid  bool
	Headings    int
	Tables      int
	Refs        int
	UsesDocTree bool // template has a {{DOC_TREE}} slot
	// DiagramMode is the normalized --diagram mode that produced the page.
	DiagramMode string // auto | d2 | svg | mermaid
	// DiagramBaked reports that at least one diagram was baked into static SVG.
	DiagramBaked bool
	// DiagramFallback reports that Mermaid runtime rendering is still needed.
	DiagramFallback bool
}
