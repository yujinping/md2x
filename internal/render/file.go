package render

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/yujinping/md2x/internal/dbml"
)

// IsDBML reports whether name has the DBML extension.
func IsDBML(name string) bool {
	return strings.EqualFold(filepath.Ext(name), ".dbml")
}

// File renders one supported source file. The format is chosen by extension:
// .dbml becomes a schema page, everything else is treated as Markdown.
func File(path string, opts Options) (*Result, error) {
	if IsDBML(path) {
		return DBMLFile(path, opts)
	}
	return MarkdownFile(path, opts)
}

// DBMLFile renders one .dbml file from disk.
func DBMLFile(path string, opts Options) (*Result, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return DBML(raw, path, opts)
}

// DBML renders DBML bytes as a self-contained schema page.
func DBML(src []byte, name string, opts Options) (*Result, error) {
	if opts.Embed {
		return nil, NewError(CodeUnsupported, "--embed is not supported for DBML yet", map[string]string{"kind": "dbml"})
	}
	schema, err := dbml.Parse(src)
	if err != nil {
		return nil, fmt.Errorf("dbml: %w", err)
	}
	out, err := dbml.Render(schema, name, dbml.Options{Title: opts.Title, Theme: opts.Theme})
	if err != nil {
		return nil, err
	}
	stats := out.Stats
	// The schema page has no prose to quote, so the description states what the
	// page holds instead.
	desc := ""
	if stats.Tables > 0 {
		desc = fmt.Sprintf("从 DBML 生成的数据库结构页：%d 张表、%d 个字段、%d 条关系，附交互式关系图与数据字典。",
			stats.Tables, stats.Columns, stats.Refs)
	}
	page := InjectHeadMeta(string(out.HTML), out.Title, desc)
	return &Result{
		HTML:     []byte(page),
		Title:    out.Title,
		Kind:     "dbml",
		Warnings: out.Warnings,
		Tables:   stats.Tables,
		Refs:     stats.Refs,
	}, nil
}

// Bytes renders Markdown bytes with a synthetic source name.
func Bytes(src []byte, name string, opts Options) (*Result, error) {
	if IsDBML(name) {
		return DBML(src, name, opts)
	}
	return Markdown(src, name, opts)
}
