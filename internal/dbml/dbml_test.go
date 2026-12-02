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

func TestParseOneLineBlocks(t *testing.T) {
	src := `Project shop { database_type: "PostgreSQL", note: "单行项目" }
Table users { id integer [pk] }
Enum status { active inactive }
TableGroup core { users }
`
	s, err := Parse([]byte(src))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if s.Project == nil || s.Project.DatabaseType != "PostgreSQL" || s.Project.Note != "单行项目" {
		t.Fatalf("project = %+v, want database_type and note", s.Project)
	}
	if len(s.Tables) != 1 || len(s.Tables[0].Columns) != 1 {
		t.Fatalf("tables = %+v, want one table with one column", s.Tables)
	}
	if c := s.Tables[0].Columns[0]; c.Name != "id" || c.Type != "integer" || !c.PK {
		t.Fatalf("column = %+v, want id integer pk", c)
	}
	if len(s.Enums) != 1 || len(s.Enums[0].Values) != 2 {
		t.Fatalf("enums = %+v, want status with 2 values", s.Enums)
	}
	if len(s.Groups) != 1 || s.Tables[0].Group != "core" {
		t.Fatalf("groups = %+v, group on table = %q", s.Groups, s.Tables[0].Group)
	}
	if len(s.Warnings) != 0 {
		t.Fatalf("warnings = %v, want none", s.Warnings)
	}
}

func TestParseClosingBraceOnLastLine(t *testing.T) {
	src := `Project shop {
  database_type: "PostgreSQL" }
Table users {
  id integer [pk]
  name varchar }
`
	s, err := Parse([]byte(src))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if s.Project == nil || s.Project.DatabaseType != "PostgreSQL" {
		t.Fatalf("project = %+v", s.Project)
	}
	if len(s.Tables) != 1 || len(s.Tables[0].Columns) != 2 {
		t.Fatalf("tables = %+v, want one table with two columns", s.Tables)
	}
	if got := s.Tables[0].Columns[1].Type; got != "varchar" {
		t.Fatalf("second column type = %q, want varchar", got)
	}
}

func TestParseOneLineIndexes(t *testing.T) {
	src := `Table users {
  id integer [pk]
  email varchar
  indexes { (email) [unique] }
}`
	s, err := Parse([]byte(src))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(s.Tables) != 1 || len(s.Tables[0].Indexes) != 1 {
		t.Fatalf("indexes = %+v, want one", s.Tables)
	}
	if got := s.Tables[0].Indexes[0].Columns; len(got) != 1 || got[0] != "email" {
		t.Fatalf("index columns = %v, want [email]", got)
	}
}

func TestParseBracesInsideQuotes(t *testing.T) {
	src := `Project shop { note: "a } b" database_type: "x" }
Table t {
  id integer [note: "brace } stays"]
  name varchar [default: '{a,b}']
}`
	s, err := Parse([]byte(src))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(s.Tables) != 1 || len(s.Tables[0].Columns) != 2 {
		t.Fatalf("tables = %+v, want one table with two columns", s.Tables)
	}
	if got := s.Tables[0].Columns[0].Note; got != "brace } stays" {
		t.Fatalf("note = %q", got)
	}
}

func TestParseUnclosedBlockStillErrors(t *testing.T) {
	if _, err := Parse([]byte("Table users {\n  id integer\n")); err == nil {
		t.Fatal("unclosed block should error")
	}
}
