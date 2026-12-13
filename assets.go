// Package md2x exposes the embedded templates and browser assets used by the
// Go implementation. Keeping this package at the module root lets go:embed
// reach the same templates/ tree that the Rust implementation ships.
package md2x

import "embed"

// Assets contains the built-in template packages and their runtime assets.
// The mermaid bundles are stored gzipped; the renderer inflates them only when
// a document actually contains a Mermaid diagram.
//
// Version is the CLI version reported by md2x version.
const Version = "1.8.10"

//go:embed templates/sample templates/docs templates/catalog templates/paper templates/embed templates/assets skills/mdx
var Assets embed.FS
