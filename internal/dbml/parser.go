package dbml

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

type logicalLine struct {
	no   int
	text string
}

type parser struct {
	schema     *Schema
	lines      []logicalLine
	tableNames map[string]*Table
}

// Parse parses DBML into the documentation model. It is deliberately tolerant:
// unsupported statements become warnings instead of aborting the whole page.
// Only structurally broken input (an unclosed block) returns an error.
func Parse(src []byte) (*Schema, error) {
	p := &parser{schema: &Schema{}, tableNames: map[string]*Table{}}
	p.lines = logicalLines(string(src))

	for i := 0; i < len(p.lines); i++ {
		text := strings.TrimSpace(p.lines[i].text)
		if text == "" {
			continue
		}
		lower := strings.ToLower(text)
		switch {
		case strings.HasPrefix(text, "TableGroup"):
			header, body, end, err := collectBlock(p.lines, i)
			if err != nil {
				return nil, err
			}
			p.parseTableGroup(header, body, p.lines[i].no)
			i = end
		case strings.HasPrefix(text, "TablePartial"):
			header, _, end, err := collectBlock(p.lines, i)
			if err != nil {
				return nil, err
			}
			p.warn(p.lines[i].no, "TablePartial is not rendered yet: %s", header)
			i = end
		case strings.HasPrefix(text, "Table"):
			header, body, end, err := collectBlock(p.lines, i)
			if err != nil {
				return nil, err
			}
			p.parseTable(header, body, p.lines[i].no)
			i = end
		case strings.HasPrefix(text, "Project"):
			header, body, end, err := collectBlock(p.lines, i)
			if err != nil {
				return nil, err
			}
			p.parseProject(header, body)
			i = end
		case strings.HasPrefix(text, "Enum"):
			header, body, end, err := collectBlock(p.lines, i)
			if err != nil {
				return nil, err
			}
			p.parseEnum(header, body, p.lines[i].no)
			i = end
		case strings.HasPrefix(text, "Ref"):
			p.parseRefLine(text, p.lines[i].no)
		case strings.HasPrefix(text, "Note"):
			p.parseStandaloneNote(text, p.lines[i].no)
		case strings.HasPrefix(lower, "//"):
			// comment-only line
		default:
			p.warn(p.lines[i].no, "unsupported statement: %s", truncate(text, 80))
		}
	}
	p.resolve()
	return p.schema, nil
}

func (p *parser) warn(line int, format string, args ...any) {
	if len(p.schema.Warnings) >= 60 {
		return
	}
	msg := fmt.Sprintf(format, args...)
	if line > 0 {
		msg = fmt.Sprintf("line %d: %s", line, msg)
	}
	p.schema.Warnings = append(p.schema.Warnings, msg)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

func logicalLines(src string) []logicalLine {
	raw := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	out := make([]logicalLine, 0, len(raw))
	var buf strings.Builder
	start := 0
	inTriple := false

	flush := func() {
		if buf.Len() == 0 {
			return
		}
		out = append(out, logicalLine{no: start, text: buf.String()})
		buf.Reset()
	}

	for i, line := range raw {
		if !inTriple {
			start = i + 1
		}
		if inTriple {
			buf.WriteString("\n")
			buf.WriteString(line)
			if strings.Count(line, "'''")%2 == 1 {
				inTriple = false
				flush()
			}
			continue
		}
		if strings.Count(line, "'''")%2 == 1 {
			inTriple = true
			buf.WriteString(line)
			continue
		}
		clean := stripComment(line)
		if strings.TrimSpace(clean) == "" {
			continue
		}
		buf.WriteString(clean)
		flush()
	}
	if buf.Len() > 0 {
		flush()
	}
	return out
}

func stripComment(line string) string {
	var quote rune
	escaped := false
	for i, r := range line {
		if quote != 0 {
			if escaped {
				escaped = false
				continue
			}
			if r == '\\' {
				escaped = true
				continue
			}
			if r == quote {
				quote = 0
			}
			continue
		}
		switch r {
		case '\'', '"', '`':
			quote = r
		case '/':
			if i+1 < len(line) && line[i+1] == '/' {
				return strings.TrimSpace(line[:i])
			}
		}
	}
	return strings.TrimSpace(line)
}

// collectBlock consumes "Header { ... }" and tolerates a "{" on the next line,
// a whole block collapsed onto one line, and a "}" sharing the last line with
// content ("id int }").
func collectBlock(lines []logicalLine, start int) (header string, body []logicalLine, end int, err error) {
	first := strings.TrimSpace(lines[start].text)
	open := topLevelIndex(first, '{')
	if open < 0 {
		// Find a standalone "{" on the next non-empty line.
		j := start + 1
		for j < len(lines) && strings.TrimSpace(lines[j].text) == "" {
			j++
		}
		if j >= len(lines) || strings.TrimSpace(lines[j].text) != "{" {
			return "", nil, start, fmt.Errorf("line %d: expected '{' after %q", lines[start].no, truncate(first, 60))
		}
		header = first
		start = j
		first = "{" // the standalone brace line itself
		open = 0
	} else {
		header = strings.TrimSpace(first[:open])
	}

	rest := first[open:] // starts with '{'
	if close := blockClose(rest, 0); close >= 0 {
		// One-line block: "Header { body }".
		if inner := strings.TrimSpace(rest[1:close]); inner != "" {
			body = append(body, logicalLine{no: lines[start].no, text: inner})
		}
		return header, body, start, nil
	}

	depth := braceDelta(rest)
	for j := start + 1; j < len(lines); j++ {
		text := lines[j].text
		next := depth + braceDelta(text)
		if next <= 0 {
			// Keep whatever precedes the closing brace on that line.
			if cut := blockClose(text, depth); cut > 0 {
				if head := strings.TrimSpace(text[:cut]); head != "" {
					body = append(body, logicalLine{no: lines[j].no, text: head})
				}
			}
			return header, body, j, nil
		}
		body = append(body, lines[j])
		depth = next
	}
	return "", nil, start, fmt.Errorf("line %d: unclosed block %q", lines[start].no, truncate(header, 60))
}

// blockClose returns the byte index of the '}' that brings depth to zero,
// skipping braces inside single-, double-, backtick- and triple-quoted
// strings. It returns -1 when the block stays open past the end of s.
func blockClose(s string, depth int) int {
	var quote byte
	escaped := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if escaped {
				escaped = false
				continue
			}
			if c == '\\' {
				escaped = true
				continue
			}
			if c == quote {
				if quote == '\'' && strings.HasPrefix(s[i:], "'''") {
					i += 2
				}
				quote = 0
			}
			continue
		}
		switch {
		case c == '\'' && strings.HasPrefix(s[i:], "'''"):
			quote = '\''
			i += 2
		case c == '\'', c == '"', c == '`':
			quote = c
		case c == '{':
			depth++
		case c == '}':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func braceDelta(line string) int {
	var quote rune
	escaped := false
	triple := false
	depth := 0
	runes := []rune(line)
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		if triple {
			if r == '\'' && i+2 < len(runes) && runes[i+1] == '\'' && runes[i+2] == '\'' {
				triple = false
				i += 2
			}
			continue
		}
		if quote != 0 {
			if escaped {
				escaped = false
				continue
			}
			if r == '\\' {
				escaped = true
				continue
			}
			if r == quote {
				quote = 0
			}
			continue
		}
		if r == '\'' && i+2 < len(runes) && runes[i+1] == '\'' && runes[i+2] == '\'' {
			triple = true
			i += 2
			continue
		}
		switch r {
		case '\'', '"', '`':
			quote = r
		case '{':
			depth++
		case '}':
			depth--
		}
	}
	return depth
}

func (p *parser) parseTable(header string, body []logicalLine, lineNo int) {
	name, alias, set := parseTableHeader(header)
	if name == "" {
		p.warn(lineNo, "table without a name")
		return
	}
	t := &Table{Name: name, Alias: alias, Comment: set.comment, Color: set.headercolor, Note: set.note}
	if prev, ok := p.tableNames[name]; ok {
		p.warn(lineNo, "duplicate table %q (already defined)", name)
		t = prev
	} else {
		p.tableNames[name] = t
		p.schema.Tables = append(p.schema.Tables, t)
	}
	p.parseTableBody(t, body)
}

func parseTableHeader(header string) (name, alias string, set settings) {
	rest := strings.TrimSpace(strings.TrimPrefix(header, "Table"))
	rest = strings.TrimSpace(strings.TrimPrefix(rest, "table"))
	left, settingsText := splitBrackets(rest)
	set = parseSettings(settingsText)

	fields := strings.Fields(left)
	if len(fields) == 0 {
		return "", "", set
	}
	name = unquoteToken(fields[0])
	if len(fields) >= 3 && strings.EqualFold(fields[1], "as") {
		alias = unquoteToken(fields[2])
	}
	return name, alias, set
}

func (p *parser) parseTableBody(t *Table, body []logicalLine) {
	for i := 0; i < len(body); i++ {
		text := strings.TrimSpace(body[i].text)
		if text == "" || text == "}" {
			continue
		}
		if strings.HasPrefix(strings.ToLower(text), "note:") {
			t.Note = parseString(text[len("note:"):])
			continue
		}
		if strings.HasPrefix(strings.ToLower(text), "indexes") {
			start := i
			// "indexes { (col) }" all on one line.
			if open := topLevelIndex(text, '{'); open >= 0 {
				if close := blockClose(text[open:], 0); close >= 0 {
					inner := strings.TrimSpace(text[open+1 : open+close])
					p.parseIndexes(t, []logicalLine{{no: body[start].no, text: inner}}, body[start].no)
					continue
				}
			}
			depth := 1
			var inner []logicalLine
			for i = start + 1; i < len(body); i++ {
				depth += braceDelta(body[i].text)
				if depth <= 0 {
					break
				}
				inner = append(inner, body[i])
			}
			p.parseIndexes(t, inner, body[start].no)
			continue
		}
		if strings.HasPrefix(text, "Ref") {
			p.warn(body[i].no, "table-level Ref is not supported: %s", truncate(text, 60))
			continue
		}
		p.parseColumn(t, body[i])
	}
}

func (p *parser) parseColumn(t *Table, line logicalLine) {
	text := strings.TrimSpace(line.text)
	if text == "" {
		return
	}
	left, settingsText := splitBrackets(text)
	name, typ := splitNameType(left)
	if name == "" {
		p.warn(line.no, "column without a name: %s", truncate(text, 60))
		return
	}
	set := parseSettings(settingsText)
	col := &Column{
		Name:      unquoteToken(name),
		Type:      strings.TrimSpace(typ),
		PK:        set.pk,
		NotNull:   set.notNull,
		Unique:    set.unique,
		Increment: set.increment,
		Default:   set.def,
		Note:      set.note,
	}
	if col.Type == "" {
		col.Type = "unknown"
	}
	t.Columns = append(t.Columns, col)
	if set.ref != "" {
		p.addInlineRef(t, col, set.ref, line.no)
	}
}

func splitNameType(left string) (string, string) {
	left = strings.TrimSpace(left)
	if left == "" {
		return "", ""
	}
	if left[0] == '"' || left[0] == '\'' || left[0] == '`' {
		q := left[0]
		for i := 1; i < len(left); i++ {
			if left[i] == q {
				return left[:i+1], strings.TrimSpace(left[i+1:])
			}
		}
		return left, ""
	}
	for i, r := range left {
		if unicode.IsSpace(r) {
			return left[:i], strings.TrimSpace(left[i:])
		}
	}
	return left, ""
}

func (p *parser) parseIndexes(t *Table, body []logicalLine, lineNo int) {
	for _, ln := range body {
		text := strings.TrimSpace(ln.text)
		if text == "" || text == "}" {
			continue
		}
		left, settingsText := splitBrackets(text)
		left = strings.TrimSpace(left)
		var cols []string
		if strings.HasPrefix(left, "(") {
			if end := strings.LastIndex(left, ")"); end > 0 {
				cols = splitTopLevel(left[1:end], ',')
			}
		} else if left != "" {
			cols = []string{left}
		}
		if len(cols) == 0 {
			p.warn(ln.no, "index without columns: %s", truncate(text, 60))
			continue
		}
		for i := range cols {
			cols[i] = unquoteToken(strings.TrimSpace(cols[i]))
		}
		set := parseSettings(settingsText)
		t.Indexes = append(t.Indexes, &Index{
			Columns: cols,
			PK:      set.pk,
			Unique:  set.unique,
			Name:    set.name,
			Type:    set.typ,
		})
	}
	_ = lineNo
}

func (p *parser) addInlineRef(t *Table, col *Column, spec string, lineNo int) {
	rel, _, target, ok := splitOperator(strings.TrimSpace(spec))
	if !ok {
		p.warn(lineNo, "inline ref without operator: %s", spec)
		return
	}
	table, cols, err := parseEndpoint(target)
	if err != nil || len(cols) == 0 {
		p.warn(lineNo, "inline ref target %q: %v", target, err)
		return
	}
	for _, toCol := range cols {
		p.schema.Refs = append(p.schema.Refs, &Ref{
			FromTable: t.Name,
			FromCol:   col.Name,
			ToTable:   table,
			ToCol:     toCol,
			Rel:       rel,
		})
	}
}

func (p *parser) parseRefLine(text string, lineNo int) {
	rest := strings.TrimSpace(strings.TrimPrefix(text, "Ref"))
	name := ""
	if i := topLevelIndex(rest, ':'); i >= 0 {
		name = strings.TrimSpace(rest[:i])
		rest = strings.TrimSpace(rest[i+1:])
	} else {
		p.warn(lineNo, "ref without ':': %s", truncate(text, 80))
		return
	}

	body, settingsText := splitBrackets(rest)
	set := parseSettings(settingsText)
	rel, left, right, ok := splitOperator(body)
	if !ok {
		p.warn(lineNo, "ref without operator: %s", truncate(text, 80))
		return
	}
	if left == "" || right == "" {
		p.warn(lineNo, "ref needs two endpoints: %s", truncate(body, 80))
		return
	}
	fromTable, fromCols, err1 := parseEndpoint(left)
	toTable, toCols, err2 := parseEndpoint(right)
	if err1 != nil || err2 != nil {
		p.warn(lineNo, "ref endpoint: %v %v", err1, err2)
		return
	}
	n := len(fromCols)
	if len(toCols) < n {
		n = len(toCols)
	}
	if n == 0 {
		p.warn(lineNo, "ref without columns")
		return
	}
	for i := 0; i < n; i++ {
		p.schema.Refs = append(p.schema.Refs, &Ref{
			Name:      unquoteToken(name),
			FromTable: fromTable,
			FromCol:   fromCols[i],
			ToTable:   toTable,
			ToCol:     toCols[i],
			Rel:       rel,
			OnDelete:  set.onDelete,
			OnUpdate:  set.onUpdate,
		})
	}
}

func splitRefPair(s string) []string {
	// Either side may be table.(a, b); split on whitespace only at top level.
	var out []string
	var quote rune
	depth := 0
	start := -1
	for i, r := range s {
		if quote != 0 {
			if r == quote {
				quote = 0
			}
			continue
		}
		switch r {
		case '\'', '"', '`':
			quote = r
			if start < 0 {
				start = i
			}
		case '(', '[', '{':
			depth++
			if start < 0 {
				start = i
			}
		case ')', ']', '}':
			depth--
		default:
			if unicode.IsSpace(r) && depth == 0 {
				if start >= 0 {
					out = append(out, strings.TrimSpace(s[start:i]))
					start = -1
				}
			} else if start < 0 {
				start = i
			}
		}
	}
	if start >= 0 {
		out = append(out, strings.TrimSpace(s[start:]))
	}
	return out
}

func parseEndpoint(s string) (string, []string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", nil, fmt.Errorf("empty endpoint")
	}
	if i := strings.Index(s, ".("); i >= 0 {
		table := strings.TrimSpace(s[:i])
		group := strings.TrimSpace(s[i+2:])
		if !strings.HasSuffix(group, ")") {
			return "", nil, fmt.Errorf("unclosed column group")
		}
		group = strings.TrimSuffix(group, ")")
		cols := splitTopLevel(group, ',')
		for i := range cols {
			cols[i] = unquoteToken(strings.TrimSpace(cols[i]))
		}
		if table == "" || len(cols) == 0 {
			return "", nil, fmt.Errorf("empty table or columns")
		}
		return unquoteToken(table), cols, nil
	}
	i := strings.LastIndex(s, ".")
	if i <= 0 || i == len(s)-1 {
		return "", nil, fmt.Errorf("expected table.column, got %q", s)
	}
	return unquoteToken(strings.TrimSpace(s[:i])), []string{unquoteToken(strings.TrimSpace(s[i+1:]))}, nil
}

func splitOperator(s string) (rel, left, right string, ok bool) {
	var quote rune
	depth := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == '\\' {
				i++
				continue
			}
			if rune(c) == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '\'', '"', '`':
			quote = rune(c)
		case '(':
			depth++
		case ')':
			depth--
		case '<':
			if depth == 0 {
				if i+1 < len(s) && s[i+1] == '>' {
					return "<>", strings.TrimSpace(s[:i]), strings.TrimSpace(s[i+2:]), true
				}
				return "<", strings.TrimSpace(s[:i]), strings.TrimSpace(s[i+1:]), true
			}
		case '>':
			if depth == 0 {
				return ">", strings.TrimSpace(s[:i]), strings.TrimSpace(s[i+1:]), true
			}
		case '-':
			if depth == 0 {
				return "-", strings.TrimSpace(s[:i]), strings.TrimSpace(s[i+1:]), true
			}
		}
	}
	return "", "", "", false
}

func (p *parser) parseProject(header string, body []logicalLine) {
	name := strings.TrimSpace(strings.TrimPrefix(header, "Project"))
	proj := &Project{Name: unquoteToken(name)}
	for _, ln := range body {
		// Properties are newline-separated in DBML, but a collapsed one-liner
		// ("Project x { database_type: 'PG', note: 'hi' }") is split on commas.
		for _, field := range splitTopLevel(ln.text, ',') {
			text := strings.TrimSpace(field)
			switch {
			case strings.HasPrefix(strings.ToLower(text), "note:"):
				proj.Note = parseString(text[len("note:"):])
			case strings.HasPrefix(strings.ToLower(text), "database_type:"):
				proj.DatabaseType = parseString(text[len("database_type:"):])
			}
		}
	}
	p.schema.Project = proj
}

func (p *parser) parseEnum(header string, body []logicalLine, lineNo int) {
	name := strings.TrimSpace(strings.TrimPrefix(header, "Enum"))
	name = unquoteToken(name)
	if name == "" {
		p.warn(lineNo, "enum without a name")
		return
	}
	enum := &Enum{Name: name}
	for _, ln := range body {
		for _, token := range splitTopLevelFields(ln.text) {
			left, settingsText := splitBrackets(token)
			set := parseSettings(settingsText)
			value := unquoteToken(strings.TrimSpace(left))
			if value == "" {
				continue
			}
			enum.Values = append(enum.Values, EnumValue{Name: value, Note: set.note})
		}
	}
	p.schema.Enums = append(p.schema.Enums, enum)
}

func (p *parser) parseTableGroup(header string, body []logicalLine, lineNo int) {
	rest := strings.TrimSpace(strings.TrimPrefix(header, "TableGroup"))
	left, settingsText := splitBrackets(rest)
	set := parseSettings(settingsText)
	name := unquoteToken(strings.TrimSpace(left))
	if name == "" {
		p.warn(lineNo, "table group without a name")
		return
	}
	g := &Group{Name: name, Color: set.headercolor}
	for _, ln := range body {
		text := strings.TrimSpace(ln.text)
		if text == "" || text == "}" {
			continue
		}
		for _, f := range strings.Fields(text) {
			g.Tables = append(g.Tables, unquoteToken(f))
		}
	}
	p.schema.Groups = append(p.schema.Groups, g)
	for _, name := range g.Tables {
		if t := p.tableByName(name); t != nil {
			t.Group = g.Name
		}
	}
}

func (p *parser) parseStandaloneNote(text string, lineNo int) {
	rest := strings.TrimSpace(strings.TrimPrefix(text, "Note"))
	i := topLevelIndex(rest, ':')
	if i < 0 {
		p.warn(lineNo, "note without ':': %s", truncate(text, 60))
		return
	}
	target := strings.TrimSpace(rest[:i])
	note := parseString(rest[i+1:])
	if target == "" {
		if p.schema.Project == nil {
			p.schema.Project = &Project{}
		}
		p.schema.Project.Note = note
		return
	}
	if t := p.tableByName(unquoteToken(target)); t != nil {
		t.Note = note
	}
}

func (p *parser) tableByName(name string) *Table {
	if t, ok := p.tableNames[name]; ok {
		return t
	}
	short := lastSegment(name)
	for full, t := range p.tableNames {
		if lastSegment(full) == short {
			return t
		}
	}
	return nil
}

func (p *parser) resolve() {
	for _, t := range p.schema.Tables {
		if t.Name == "" {
			continue
		}
		if t.Group != "" {
			for _, g := range p.schema.Groups {
				for _, gt := range g.Tables {
					if gt == t.Name || lastSegment(gt) == lastSegment(t.Name) {
						t.Group = g.Name
					}
				}
			}
		}
	}
	seen := map[string]bool{}
	kept := p.schema.Refs[:0]
	for _, r := range p.schema.Refs {
		if p.schema.FindTable(r.FromTable) == nil || p.schema.FindTable(r.ToTable) == nil {
			p.warn(0, "ref %s.%s -> %s.%s points at an unknown table", r.FromTable, r.FromCol, r.ToTable, r.ToCol)
			continue
		}
		key := r.FromTable + "." + r.FromCol + ">" + r.ToTable + "." + r.ToCol + ":" + r.Rel
		if seen[key] {
			continue
		}
		seen[key] = true
		kept = append(kept, r)
	}
	p.schema.Refs = kept
	if len(p.schema.Tables) == 0 {
		p.warn(0, "no Table blocks found")
	}
}

type settings struct {
	pk          bool
	notNull     bool
	unique      bool
	increment   bool
	def         string
	note        string
	ref         string
	comment     string
	headercolor string
	name        string
	typ         string
	onDelete    string
	onUpdate    string
}

func parseSettings(text string) settings {
	var out settings
	for _, item := range splitTopLevel(text, ',') {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		key, val := item, ""
		if i := topLevelIndex(item, ':'); i >= 0 {
			key, val = strings.TrimSpace(item[:i]), strings.TrimSpace(item[i+1:])
		}
		switch strings.ToLower(key) {
		case "pk", "primary key":
			out.pk = true
		case "not null":
			out.notNull = true
		case "null":
			out.notNull = false
		case "unique":
			out.unique = true
		case "increment":
			out.increment = true
		case "default":
			out.def = unquoteDefault(val)
		case "note":
			out.note = parseString(val)
		case "ref":
			out.ref = val
		case "comment":
			out.comment = parseString(val)
		case "headercolor", "color":
			out.headercolor = unquoteToken(val)
		case "name":
			out.name = parseString(val)
		case "type":
			out.typ = unquoteToken(val)
		case "delete", "on delete":
			out.onDelete = parseString(val)
		case "update", "on update":
			out.onUpdate = parseString(val)
		}
	}
	return out
}

func splitBrackets(s string) (string, string) {
	start := topLevelIndex(s, '[')
	if start < 0 {
		return strings.TrimSpace(s), ""
	}
	depth := 0
	var quote byte
	for i := start; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == '\\' {
				i++
				continue
			}
			if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '\'', '"', '`':
			quote = c
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				return strings.TrimSpace(s[:start]), strings.TrimSpace(s[start+1 : i])
			}
		}
	}
	return strings.TrimSpace(s[:start]), strings.TrimSpace(s[start+1:])
}

func topLevelIndex(s string, target rune) int {
	var quote rune
	depth := 0
	for i, r := range s {
		if quote != 0 {
			if r == quote {
				quote = 0
			}
			continue
		}
		if r == target && depth == 0 {
			return i
		}
		switch r {
		case '\'', '"', '`':
			quote = r
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		}
	}
	return -1
}

// splitTopLevelFields splits on top-level whitespace, keeping quoted names and
// a trailing "[...]" settings group attached to its token.
func splitTopLevelFields(s string) []string {
	var out []string
	var quote rune
	depth := 0
	start := -1
	for i, r := range s {
		if start < 0 && !unicode.IsSpace(r) {
			start = i
		}
		if quote != 0 {
			if r == quote {
				quote = 0
			}
			continue
		}
		switch r {
		case '\'', '"', '`':
			quote = r
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case ' ', '\t', '\n', '\r':
			if depth > 0 {
				continue
			}
			if start >= 0 {
				out = append(out, s[start:i])
				start = -1
			}
		}
	}
	if start >= 0 {
		out = append(out, s[start:])
	}
	return out
}

func splitTopLevel(s string, sep rune) []string {
	var out []string
	var quote rune
	depth := 0
	start := 0
	for i, r := range s {
		if quote != 0 {
			if r == quote {
				quote = 0
			}
			continue
		}
		switch r {
		case '\'', '"', '`':
			quote = r
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		default:
			if r == sep && depth == 0 {
				out = append(out, strings.TrimSpace(s[start:i]))
				start = i + 1
			}
		}
	}
	out = append(out, strings.TrimSpace(s[start:]))
	return out
}

func parseString(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if strings.HasPrefix(s, "'''") {
		s = strings.TrimPrefix(s, "'''")
		if strings.HasSuffix(s, "'''") {
			s = strings.TrimSuffix(s, "'''")
		}
		return strings.TrimSpace(s)
	}
	return unquoteToken(s)
}

func unquoteToken(s string) string {
	s = strings.TrimSpace(s)
	if len(s) < 2 {
		return s
	}
	if (s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'') {
		inner := s[1 : len(s)-1]
		if s[0] == '"' {
			if v, err := strconv.Unquote(s); err == nil {
				return v
			}
		}
		return strings.ReplaceAll(inner, "\\'", "'")
	}
	if s[0] == '`' && s[len(s)-1] == '`' {
		return s[1 : len(s)-1]
	}
	return s
}

func unquoteDefault(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && s[0] == '`' && s[len(s)-1] == '`' {
		return s[1 : len(s)-1]
	}
	return s
}
