package dbml

import (
	"fmt"
	"strings"
)

// Markdown renders a schema as a data-dictionary style Markdown document.
// Folder aggregation feeds the result through the normal Markdown renderer so
// DBML pages keep headings, anchors, and table styling inside one bundle.
func (s *Schema) Markdown(title string) string {
	title = strings.TrimSpace(title)
	if title == "" && s.Project != nil {
		title = strings.TrimSpace(s.Project.Name)
	}
	if title == "" {
		title = "Database Schema"
	}
	st := s.Stats()

	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", escapeLine(title))

	var meta []string
	if s.Project != nil && strings.TrimSpace(s.Project.Name) != "" {
		meta = append(meta, "**项目** "+escapeLine(s.Project.Name))
	}
	if s.Project != nil && strings.TrimSpace(s.Project.DatabaseType) != "" {
		meta = append(meta, "**数据库** "+escapeLine(s.Project.DatabaseType))
	}
	meta = append(meta,
		fmt.Sprintf("**表** %d", st.Tables),
		fmt.Sprintf("**字段** %d", st.Columns),
		fmt.Sprintf("**关系** %d", st.Refs),
		fmt.Sprintf("**枚举** %d", st.Enums),
	)
	b.WriteString(strings.Join(meta, " · "))
	b.WriteString("\n\n")

	if s.Project != nil && strings.TrimSpace(s.Project.Note) != "" {
		writeBlockquote(&b, s.Project.Note)
	}

	for _, g := range s.Groups {
		var tables []*Table
		for _, t := range s.Tables {
			if t.Group == g.Name {
				tables = append(tables, t)
			}
		}
		if len(tables) == 0 {
			continue
		}
		fmt.Fprintf(&b, "## %s\n\n", escapeLine(g.Name))
		for _, t := range tables {
			s.writeTableMarkdown(&b, t)
		}
	}
	var loose []*Table
	for _, t := range s.Tables {
		if t.Group == "" {
			loose = append(loose, t)
		}
	}
	if len(loose) > 0 && len(s.Groups) > 0 {
		b.WriteString("## 未分组\n\n")
	}
	for _, t := range loose {
		s.writeTableMarkdown(&b, t)
	}

	if len(s.Enums) > 0 {
		b.WriteString("## 枚举\n\n")
		for _, e := range s.Enums {
			fmt.Fprintf(&b, "### %s\n\n", escapeLine(e.Name))
			withNotes := false
			for _, v := range e.Values {
				if strings.TrimSpace(v.Note) != "" {
					withNotes = true
					break
				}
			}
			if !withNotes {
				vals := make([]string, 0, len(e.Values))
				for _, v := range e.Values {
					vals = append(vals, "`"+escapeLine(v.Name)+"`")
				}
				b.WriteString(strings.Join(vals, " · "))
				b.WriteString("\n\n")
				continue
			}
			b.WriteString("| 值 | 说明 |\n| --- | --- |\n")
			for _, v := range e.Values {
				note := strings.TrimSpace(v.Note)
				if note == "" {
					note = "—"
				}
				fmt.Fprintf(&b, "| `%s` | %s |\n", escapeLine(v.Name), cell(note))
			}
			b.WriteString("\n")
		}
	}

	if len(s.Refs) > 0 {
		b.WriteString("## 关系\n\n")
		b.WriteString("| 子表.字段 | 关系 | 父表.字段 | ON DELETE | ON UPDATE |\n")
		b.WriteString("| --- | --- | --- | --- | --- |\n")
		for _, r := range s.Refs {
			fmt.Fprintf(&b, "| `%s.%s` | %s %s | `%s.%s` | %s | %s |\n",
				escapeLine(r.FromTable), escapeLine(r.FromCol), escapeLine(r.Rel), r.Label(),
				escapeLine(r.ToTable), escapeLine(r.ToCol),
				orDash(r.OnDelete), orDash(r.OnUpdate))
		}
		b.WriteString("\n")
	}
	return b.String()
}

func (s *Schema) writeTableMarkdown(b *strings.Builder, t *Table) {
	fmt.Fprintf(b, "### %s\n\n", escapeLine(t.Name))
	if strings.TrimSpace(t.Note) != "" {
		writeBlockquote(b, t.Note)
	}
	b.WriteString("| 字段 | 类型 | 约束 | 可空 | 默认值 | 外键 | 说明 |\n")
	b.WriteString("| --- | --- | --- | --- | --- | --- | --- |\n")
	for _, c := range t.Columns {
		var constraints []string
		switch {
		case c.PK:
			constraints = append(constraints, "主键")
		case c.NotNull:
			constraints = append(constraints, "非空")
		}
		if c.Unique {
			constraints = append(constraints, "唯一")
		}
		if c.Increment {
			constraints = append(constraints, "自增")
		}
		if len(constraints) == 0 {
			constraints = append(constraints, "—")
		}
		nullable := "是"
		if c.PK || c.NotNull {
			nullable = "否"
		}
		def := "—"
		if strings.TrimSpace(c.Default) != "" {
			def = "`" + escapeLine(c.Default) + "`"
		}
		fk := s.foreignKeyFor(t.Name, c.Name)
		fmt.Fprintf(b, "| `%s` | %s | %s | %s | %s | %s | %s |\n",
			escapeLine(c.Name), cell(c.Type), strings.Join(constraints, " · "), nullable, def, fk, cell(c.Note))
	}
	b.WriteString("\n")
}

func (s *Schema) foreignKeyFor(table, column string) string {
	var targets []string
	for _, r := range s.Refs {
		if r.FromTable == table && r.FromCol == column {
			targets = append(targets, "`"+escapeLine(r.ToTable)+"."+escapeLine(r.ToCol)+"`")
		}
	}
	if len(targets) == 0 {
		return "—"
	}
	return strings.Join(targets, "<br>")
}

func writeBlockquote(b *strings.Builder, note string) {
	lines := strings.Split(strings.TrimSpace(note), "\n")
	for _, line := range lines {
		b.WriteString("> ")
		b.WriteString(strings.TrimRight(line, "\r"))
		b.WriteString("\n")
	}
	b.WriteString("\n")
}

func cell(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "—"
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\n", "<br>")
	s = strings.ReplaceAll(s, "|", `\|`)
	return s
}

func escapeLine(s string) string { return strings.TrimSpace(strings.ReplaceAll(s, "|", `\|`)) }

func orDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "—"
	}
	return cell(s)
}
