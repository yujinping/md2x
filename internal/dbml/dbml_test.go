package dbml

import (
	"os"
	"strings"
	"testing"
)

func readBaseline(t *testing.T) *Schema {
	t.Helper()
	src, err := os.ReadFile("testdata/schema.dbml")
	if err != nil {
		t.Fatalf("read baseline: %v", err)
	}
	s, err := Parse(src)
	if err != nil {
		t.Fatalf("parse baseline: %v", err)
	}
	return s
}

func TestParseBaseline(t *testing.T) {
	s := readBaseline(t)
	if got := len(s.Tables); got != 3 {
		t.Fatalf("tables = %d, want 3", got)
	}
	if got := s.Stats().Refs; got != 3 {
		t.Fatalf("refs = %d, want 3", got)
	}
	var users *Table
	for _, tbl := range s.Tables {
		if tbl.Name == "users" {
			users = tbl
		}
	}
	if users == nil {
		t.Fatal("users table missing")
	}
	if len(users.Columns) == 0 {
		t.Fatal("users has no columns")
	}
	if users.Columns[0].Name != "id" || !users.Columns[0].PK {
		t.Fatalf("first users column = %+v, want id pk", users.Columns[0])
	}
}

func TestRenderBaseline(t *testing.T) {
	s := readBaseline(t)
	res, err := Render(s, "schema.dbml", Options{Theme: "light"})
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	html := string(res.HTML)
	for _, want := range []string{"schema-svg", "数据字典", "users", "projects", "documents", "m-one", "m-many"} {
		if !strings.Contains(html, want) {
			t.Errorf("rendered page missing %q", want)
		}
	}
	if len(html) < 20000 {
		t.Errorf("rendered page is only %d bytes", len(html))
	}
	if path := os.Getenv("MD2X_DUMP"); path != "" {
		if err := os.WriteFile(path, res.HTML, 0o644); err != nil {
			t.Fatalf("dump: %v", err)
		}
	}
}

func TestRenderEmpty(t *testing.T) {
	s := &Schema{}
	res, err := Render(s, "empty.dbml", Options{})
	if err != nil {
		t.Fatalf("render empty: %v", err)
	}
	if !strings.Contains(string(res.HTML), "还没有表") {
		t.Fatal("empty state missing")
	}
}

func TestMarkdownDataDictionary(t *testing.T) {
	src := `Project demo {
  database_type: "PostgreSQL"
}
Table users {
  id integer [pk]
  name varchar [note: "用户名"]
}
Table posts {
  id integer [pk]
  user_id integer [ref: > users.id]
}`
	schema, err := Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	md := schema.Markdown("Demo")
	for _, want := range []string{
		"# Demo", "**数据库** PostgreSQL", "### users", "### posts",
		"| `id` | integer | 主键 |", "用户名", "`users.id`",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown missing %q", want)
		}
	}
}
