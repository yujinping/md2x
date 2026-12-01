package render

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

// d2Node is one node of a converted Mermaid flowchart.
type d2Node struct {
	key       string
	label     string
	shape     string
	container string
}

// d2Container is a Mermaid subgraph.
type d2Container struct {
	key      string
	label    string
	parent   string
	children []string
	nodes    []string
}

type d2Edge struct {
	from   string
	to     string
	label  string
	dashed bool
	thick  bool
	open   bool // "---" instead of "-->"
}

// mermaidToD2 converts the flowchart/graph subset of Mermaid that md2x can
// express faithfully in D2. Anything else returns ok=false so the caller can
// fall back to Mermaid.
func mermaidToD2(src string) (string, bool) {
	c := &flowConverter{
		containers:    map[string]*d2Container{},
		containerByID: map[string]string{},
		nodes:         map[string]*d2Node{},
		nodeOrder:     []string{},
		keys:          map[string]string{},
	}
	return c.convert(src)
}

type flowConverter struct {
	direction      string
	stack          []string
	containers     map[string]*d2Container
	containerOrder []string
	containerByID  map[string]string
	nodes          map[string]*d2Node
	nodeOrder      []string
	edges          []d2Edge
	keys           map[string]string
}

func (c *flowConverter) convert(src string) (string, bool) {
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	headerSeen := false
	for _, raw := range lines {
		line := strings.TrimSpace(stripMermaidComment(raw))
		if line == "" {
			continue
		}
		if !headerSeen {
			kind, dir, ok := parseFlowHeader(line)
			if !ok {
				return "", false
			}
			headerSeen = true
			c.direction = dir
			_ = kind
			continue
		}
		for _, stmt := range splitMermaidStatements(line) {
			stmt = strings.TrimSpace(stmt)
			if stmt == "" {
				continue
			}
			if !c.statement(stmt) {
				return "", false
			}
		}
	}
	if !headerSeen || len(c.nodes) == 0 {
		return "", false
	}
	return c.render(), true
}

func parseFlowHeader(line string) (kind, direction string, ok bool) {
	fields := strings.Fields(strings.ToLower(line))
	if len(fields) == 0 {
		return "", "", false
	}
	switch fields[0] {
	case "flowchart":
		kind = "flowchart"
	case "graph":
		kind = "graph"
	default:
		return "", "", false
	}
	dir := "down"
	if len(fields) > 1 {
		switch fields[1] {
		case "tb", "td":
			dir = "down"
		case "bt":
			dir = "up"
		case "lr":
			dir = "right"
		case "rl":
			dir = "left"
		}
	}
	return kind, dir, true
}

func stripMermaidComment(line string) string {
	quoted := false
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '"':
			quoted = !quoted
		case '%':
			if !quoted && i+1 < len(line) && line[i+1] == '%' {
				return line[:i]
			}
		}
	}
	return line
}

func splitMermaidStatements(line string) []string {
	var out []string
	start := 0
	quoted := false
	depth := 0
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '"':
			quoted = !quoted
		case '[', '(', '{':
			if !quoted {
				depth++
			}
		case ']', ')', '}':
			if !quoted && depth > 0 {
				depth--
			}
		case ';':
			if !quoted && depth == 0 {
				out = append(out, line[start:i])
				start = i + 1
			}
		}
	}
	out = append(out, line[start:])
	return out
}

func (c *flowConverter) statement(stmt string) bool {
	lower := strings.ToLower(stmt)
	switch {
	case strings.HasPrefix(lower, "subgraph"):
		return c.subgraph(stmt)
	case lower == "end":
		if len(c.stack) > 0 {
			c.stack = c.stack[:len(c.stack)-1]
		}
		return true
	case strings.HasPrefix(lower, "direction"):
		return true
	case strings.HasPrefix(lower, "classdef"), strings.HasPrefix(lower, "class "),
		strings.HasPrefix(lower, "style "), strings.HasPrefix(lower, "linkstyle"),
		strings.HasPrefix(lower, "click"), strings.HasPrefix(lower, "accTitle"),
		strings.HasPrefix(lower, "accDescr"):
		return true
	}
	return c.edgeChain(stmt)
}

var subgraphRE = regexp.MustCompile(`(?i)^subgraph\s+("?[^\[]+?"?)?\s*(\[.*\])?\s*$`)

func (c *flowConverter) subgraph(stmt string) bool {
	rest := strings.TrimSpace(stmt[len("subgraph"):])
	if rest == "" {
		return false
	}
	rawID, label := rest, rest
	if open := strings.IndexByte(rest, '['); open >= 0 && strings.HasSuffix(rest, "]") {
		rawID = strings.TrimSpace(rest[:open])
		label = strings.TrimSpace(rest[open+1 : len(rest)-1])
	}
	rawID = strings.Trim(rawID, `"`)
	label = unquoteLabel(label)
	if rawID == "" {
		rawID = label
	}
	key := c.key("c_"+rawID, "c")
	parent := ""
	if len(c.stack) > 0 {
		parent = c.stack[len(c.stack)-1]
	}
	c.containers[key] = &d2Container{key: key, label: label, parent: parent}
	c.containerOrder = append(c.containerOrder, key)
	c.stack = append(c.stack, key)
	return true
}

func (c *flowConverter) currentContainer() string {
	if len(c.stack) == 0 {
		return ""
	}
	return c.stack[len(c.stack)-1]
}

func (c *flowConverter) edgeChain(stmt string) bool {
	p := &flowParser{s: stmt, c: c}
	first, ok := p.node()
	if !ok {
		return false
	}
	prev := first
	for {
		p.skipSpace()
		if p.eof() {
			return true
		}
		if p.peek() == '&' {
			return false
		}
		edge, ok := p.edge()
		if !ok {
			return false
		}
		p.skipSpace()
		next, ok := p.node()
		if !ok {
			return false
		}
		edge.from = prev
		edge.to = next
		c.edges = append(c.edges, *edge)
		prev = next
	}
}

type flowParser struct {
	s string
	i int
	c *flowConverter
}

func (p *flowParser) eof() bool { return p.i >= len(p.s) }
func (p *flowParser) peek() byte {
	if p.eof() {
		return 0
	}
	return p.s[p.i]
}
func (p *flowParser) skipSpace() {
	for !p.eof() && (p.s[p.i] == ' ' || p.s[p.i] == '\t') {
		p.i++
	}
}

func (p *flowParser) node() (string, bool) {
	p.skipSpace()
	start := p.i
	for !p.eof() {
		r := rune(p.s[p.i])
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-' || r == '.' {
			p.i++
			continue
		}
		break
	}
	id := p.s[start:p.i]
	if id == "" {
		return "", false
	}
	// Mermaid class shorthand: A:::className
	if strings.HasPrefix(p.s[p.i:], ":::") {
		p.i += 3
		for !p.eof() && p.peek() != ' ' && p.peek() != ';' && p.peek() != '-' && p.peek() != '=' {
			p.i++
		}
	}
	p.skipSpace()
	label, shape := "", ""
	if !p.eof() {
		var ok bool
		label, shape, ok = p.shape()
		if !ok {
			return "", false
		}
	}
	c := p.c
	if _, exists := c.nodes[id]; !exists {
		c.nodes[id] = &d2Node{key: id, container: c.currentContainer()}
		c.nodeOrder = append(c.nodeOrder, id)
	}
	if label != "" {
		c.nodes[id].label = label
		if shape != "" {
			c.nodes[id].shape = shape
		}
	}
	return id, true
}

// shape parses an optional Mermaid node shape starting at p.i.
func (p *flowParser) shape() (label, shape string, ok bool) {
	if p.eof() {
		return "", "", true
	}
	switch p.peek() {
	case '(':
		if strings.HasPrefix(p.s[p.i:], "((") {
			return p.between("((", "))", "circle")
		}
		if strings.HasPrefix(p.s[p.i:], "([") {
			return p.between("([", "])", "oval")
		}
		return p.between("(", ")", "oval")
	case '[':
		if strings.HasPrefix(p.s[p.i:], "[(") {
			return p.between("[(", ")]", "cylinder")
		}
		if strings.HasPrefix(p.s[p.i:], "[[") {
			return p.between("[[", "]]", "package")
		}
		if strings.HasPrefix(p.s[p.i:], "[/") {
			return p.between("[/", "/]", "parallelogram")
		}
		if strings.HasPrefix(p.s[p.i:], "[\\") {
			return p.between("[\\", "\\]", "parallelogram")
		}
		return p.between("[", "]", "rectangle")
	case '{':
		if strings.HasPrefix(p.s[p.i:], "{{") {
			return p.between("{{", "}}", "hexagon")
		}
		return p.between("{", "}", "diamond")
	case '>':
		return p.between(">", "]", "callout")
	}
	return "", "", true
}

func (p *flowParser) between(open, close, shape string) (string, string, bool) {
	if !strings.HasPrefix(p.s[p.i:], open) {
		return "", "", false
	}
	p.i += len(open)
	start := p.i
	quoted := false
	for p.i < len(p.s) {
		ch := p.s[p.i]
		if ch == '"' {
			quoted = !quoted
			p.i++
			continue
		}
		if !quoted && strings.HasPrefix(p.s[p.i:], close) {
			raw := p.s[start:p.i]
			p.i += len(close)
			return normalizeD2Label(raw), shape, true
		}
		p.i++
	}
	return "", "", false
}

func (p *flowParser) edge() (*d2Edge, bool) {
	rest := p.s[p.i:]
	edge := &d2Edge{}
	var length int
	// Label form: -- text --> / == text ==> / -. text .->
	if m := edgeLabelFormRE.FindStringSubmatch(rest); m != nil {
		edge.label = unquoteLabel(m[2])
		length = len(m[0])
		edge.open = strings.Contains(m[2], "---")
		edge.dashed = strings.Contains(m[2], ".")
		edge.thick = strings.Contains(m[2], "=")
	} else {
		for _, op := range []string{"-.->", "-.-", "==>", "===", "-->", "---", "--x", "--o"} {
			if strings.HasPrefix(rest, op) {
				length = len(op)
				edge.dashed = strings.Contains(op, ".")
				edge.thick = strings.Contains(op, "=")
				edge.open = op == "---"
				break
			}
		}
		if length == 0 {
			return nil, false
		}
	}
	p.i += length
	p.skipSpace()
	if !p.eof() && p.peek() == '|' {
		p.i++
		start := p.i
		quoted := false
		for p.i < len(p.s) {
			ch := p.s[p.i]
			if ch == '"' {
				quoted = !quoted
				p.i++
				continue
			}
			if !quoted && ch == '|' {
				edge.label = unquoteLabel(p.s[start:p.i])
				p.i++
				break
			}
			p.i++
		}
		if edge.label == "" && p.i > start {
			edge.label = ""
		}
	}
	return edge, true
}

var edgeLabelFormRE = regexp.MustCompile(`^(--+|==+|-\.+-)\s+(.+?)\s+(--+>|==+>|-\.+-?>?|---)`)

func normalizeD2Label(s string) string {
	s = unquoteLabel(s)
	s = strings.ReplaceAll(s, "<br/>", "\n")
	s = strings.ReplaceAll(s, "<br>", "\n")
	s = strings.ReplaceAll(s, "<br />", "\n")
	return strings.TrimSpace(s)
}

func unquoteLabel(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		s = s[1 : len(s)-1]
	}
	s = strings.ReplaceAll(s, `\"`, `"`)
	return strings.TrimSpace(s)
}

func (c *flowConverter) key(base, prefix string) string {
	candidate := prefix
	var b strings.Builder
	for _, r := range base {
		if r < 128 && (unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_') {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	clean := strings.Trim(b.String(), "_")
	if clean == "" || clean == prefix {
		clean = fmt.Sprintf("%s%d", prefix, len(c.keys)+1)
	}
	candidate = clean
	for i := 2; ; i++ {
		used := false
		for _, v := range c.keys {
			if v == candidate {
				used = true
				break
			}
		}
		if !used {
			break
		}
		candidate = fmt.Sprintf("%s_%d", clean, i)
	}
	c.keys[base] = candidate
	return candidate
}

func (c *flowConverter) d2ID(nodeID string) string {
	if v, ok := c.keys["n:"+nodeID]; ok {
		return v
	}
	key := c.key("n:"+nodeID, "n")
	c.keys["n:"+nodeID] = key
	return key
}

func (c *flowConverter) path(nodeID string) string {
	n := c.nodes[nodeID]
	key := c.d2ID(nodeID)
	if n.container != "" {
		return n.container + "." + key
	}
	return key
}

func (c *flowConverter) render() string {
	var b strings.Builder
	b.WriteString("direction: ")
	b.WriteString(c.direction)
	b.WriteString("\n\n")

	// Root nodes.
	for _, id := range c.nodeOrder {
		n := c.nodes[id]
		if n.container == "" {
			c.writeNode(&b, n, "")
		}
	}
	for _, key := range c.containerOrder {
		container := c.containers[key]
		if container.parent != "" {
			continue
		}
		c.writeContainer(&b, container, "")
	}
	for _, e := range c.edges {
		op := "->"
		if e.open {
			op = "--"
		}
		fmt.Fprintf(&b, "%s %s %s", c.path(e.from), op, c.path(e.to))
		if e.label != "" {
			fmt.Fprintf(&b, ": %s", d2Quote(e.label))
		}
		if e.dashed || e.thick {
			b.WriteString(" {\n")
			if e.dashed {
				b.WriteString("  style.stroke-dash: 5\n")
			}
			if e.thick {
				b.WriteString("  style.stroke-width: 3\n")
			}
			b.WriteString("}")
		}
		b.WriteString("\n")
	}
	return b.String()
}

func (c *flowConverter) writeContainer(b *strings.Builder, container *d2Container, indent string) {
	fmt.Fprintf(b, "%s%s: %s {\n", indent, container.key, d2Quote(container.label))
	for _, id := range c.nodeOrder {
		n := c.nodes[id]
		if n.container == container.key {
			c.writeNode(b, n, indent+"  ")
		}
	}
	for _, key := range c.containerOrder {
		child := c.containers[key]
		if child.parent == container.key {
			c.writeContainer(b, child, indent+"  ")
		}
	}
	b.WriteString(indent + "}\n\n")
}

func (c *flowConverter) writeNode(b *strings.Builder, n *d2Node, indent string) {
	label := n.label
	if label == "" {
		label = n.key
	}
	fmt.Fprintf(b, "%s%s: %s", indent, c.d2ID(n.key), d2Quote(label))
	if n.shape != "" && n.shape != "rectangle" {
		fmt.Fprintf(b, " {\n%s  shape: %s\n%s}", indent, n.shape, indent)
		b.WriteString("\n")
		return
	}
	b.WriteString("\n")
}

func d2Quote(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	s = strings.ReplaceAll(s, "\n", `\n`)
	return `"` + s + `"`
}
