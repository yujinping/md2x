package render

// Options configures a Markdown render.
type Options struct {
	// Template is a built-in ID (sample/docs/paper) or a path to a template
	// directory / HTML file. Empty selects "sample".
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
	// RewriteLinks maps relative .md/.markdown/.dbml links to the .html files
	// a folder preview writes (a.md -> a.md.html, b.dbml -> b.dbml.html).
	RewriteLinks bool
}

// Result is the in-memory output of one render.
type Result struct {
	HTML       []byte
	Title      string
	Kind       string // markdown | dbml
	Warnings   []string
	HasMermaid bool
	Headings   int
	Tables     int
	Refs       int
}
