package render

import (
	"html"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// D2 places a connection label at the middle of the route and cuts a hole in
// the line underneath it. When that middle lands on an elbow the label sits
// right on the bend, which reads as a broken corner. D2/ELK expose no label
// percentage, so the baked SVG is post-processed: a label whose background box
// contains a bend slides along its own straight run until the bend is clear.
// The mask hole moves with the text, so the line stays cut under the label
// instead of at its old position.

type d2Point struct {
	X, Y float64
}

type d2TextEdit struct {
	start, end int // whole <text> element
	tag        string
	ax, ay     float64 // text anchor
	dx, dy     float64 // applied translation
	moved      bool
}

type d2RectEdit struct {
	start, end int
	x, y, w, h float64
	moved      bool
}

type d2PathEdit struct {
	points []d2Point
}

var (
	d2TextRE      = regexp.MustCompile(`(?s)<text\b([^>]*)>(.*?)</text>`)
	d2RectRE      = regexp.MustCompile(`<rect\b([^>]*)/?>`)
	d2PathRE      = regexp.MustCompile(`<path\b([^>]*)/?>`)
	d2AttrRE      = regexp.MustCompile(`\b([a-zA-Z_:][-a-zA-Z0-9_:.]*)="([^"]*)"`)
	d2BlackRE     = regexp.MustCompile(`\bfill="(?:black|#000000|#000)"`)
	d2XAttrRE     = regexp.MustCompile(`\bx="[^"]*"`)
	d2YAttrRE     = regexp.MustCompile(`\by="[^"]*"`)
	d2TransformRE = regexp.MustCompile(`\btransform="([^"]*)"`)
)

func d2Attr(attrs, name string) string {
	for _, m := range d2AttrRE.FindAllStringSubmatch(attrs, -1) {
		if m[1] == name {
			return m[2]
		}
	}
	return ""
}

func d2Number(attrs, name string) (float64, bool) {
	raw := d2Attr(attrs, name)
	if raw == "" {
		return 0, false
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

// nudgeD2EdgeLabels moves connection labels off polyline corners.
func nudgeD2EdgeLabels(svg string) string {
	var texts []d2TextEdit
	for _, m := range d2TextRE.FindAllStringSubmatchIndex(svg, -1) {
		attrs := svg[m[2]:m[3]]
		if !strings.Contains(d2Attr(attrs, "class"), "text-italic") {
			continue
		}
		x, okX := d2Number(attrs, "x")
		y, okY := d2Number(attrs, "y")
		if !okX || !okY {
			continue
		}
		texts = append(texts, d2TextEdit{start: m[0], end: m[1], tag: attrs, ax: x, ay: y})
	}
	if len(texts) == 0 {
		return svg
	}

	var rects []d2RectEdit
	for _, m := range d2RectRE.FindAllStringSubmatchIndex(svg, -1) {
		attrs := svg[m[2]:m[3]]
		if !d2BlackRE.MatchString(attrs) {
			continue
		}
		x, okX := d2Number(attrs, "x")
		y, okY := d2Number(attrs, "y")
		w, okW := d2Number(attrs, "width")
		h, okH := d2Number(attrs, "height")
		if !okX || !okY || !okW || !okH {
			continue
		}
		rects = append(rects, d2RectEdit{start: m[0], end: m[1], x: x, y: y, w: w, h: h})
	}
	if len(rects) == 0 {
		return svg
	}

	var paths []d2PathEdit
	for _, m := range d2PathRE.FindAllStringSubmatchIndex(svg, -1) {
		attrs := svg[m[2]:m[3]]
		if !strings.Contains(d2Attr(attrs, "class"), "connection") {
			continue
		}
		d := d2Attr(attrs, "d")
		if d == "" {
			continue
		}
		points := flattenD2Path(d)
		if len(points) >= 2 {
			paths = append(paths, d2PathEdit{points: points})
		}
	}
	if len(paths) == 0 {
		return svg
	}

	for i := range texts {
		text := &texts[i]
		anchor := d2Point{X: text.ax, Y: text.ay}

		// The mask hole is the label's background box; its center lies on the
		// routed line. Pick the closest one to the text anchor.
		var rect *d2RectEdit
		best := 48.0
		for j := range rects {
			cx := rects[j].x + rects[j].w/2
			cy := rects[j].y + rects[j].h/2
			if d := math.Hypot(cx-anchor.X, cy-anchor.Y); d < best {
				best = d
				rect = &rects[j]
			}
		}
		if rect == nil {
			continue
		}
		center := d2Point{X: rect.x + rect.w/2, Y: rect.y + rect.h/2}

		var route *d2PathEdit
		var at d2Point
		best = 12.0
		for j := range paths {
			p, d := nearestOnPath(paths[j].points, center)
			if d < best {
				best = d
				route = &paths[j]
				at = p
			}
		}
		if route == nil {
			continue
		}

		corners := pathCorners(route.points)
		if !boxHitsPoint(center, rect.w, rect.h, 3, corners) {
			continue
		}

		// Keep the tiny offset between the box center and the line.
		offset := d2Point{X: center.X - at.X, Y: center.Y - at.Y}
		start := nearestIndex(route.points, at)

		moved := false
		for step := 4; step <= 260 && !moved; step += 4 {
			for _, dir := range []int{-1, 1} {
				idx := start + dir*step
				if idx < 0 || idx >= len(route.points) {
					continue
				}
				candidate := d2Point{
					X: route.points[idx].X + offset.X,
					Y: route.points[idx].Y + offset.Y,
				}
				if boxHitsPoint(candidate, rect.w, rect.h, 4, corners) {
					continue
				}
				text.dx = candidate.X - center.X
				text.dy = candidate.Y - center.Y
				rect.x += text.dx
				rect.y += text.dy
				text.moved = true
				rect.moved = true
				moved = true
				break
			}
		}
	}

	type edit struct {
		start, end int
		text       string
	}
	var edits []edit
	for _, t := range texts {
		if !t.moved {
			continue
		}
		elem := svg[t.start:t.end]
		gt := strings.IndexByte(elem, '>')
		if gt < 0 {
			continue
		}
		edits = append(edits, edit{
			start: t.start,
			end:   t.start + gt + 1,
			text:  "<text" + d2WithTranslate(t.tag, t.dx, t.dy) + ">",
		})
	}
	for _, r := range rects {
		if !r.moved {
			continue
		}
		tag := svg[r.start:r.end]
		tag = d2XAttrRE.ReplaceAllString(tag, `x="`+d2f(r.x)+`"`)
		tag = d2YAttrRE.ReplaceAllString(tag, `y="`+d2f(r.y)+`"`)
		edits = append(edits, edit{start: r.start, end: r.end, text: tag})
	}
	sort.Slice(edits, func(i, j int) bool { return edits[i].start > edits[j].start })
	for _, e := range edits {
		svg = svg[:e.start] + e.text + svg[e.end:]
	}
	return svg
}

// D2 draws a container's title inside its top padding, in the same group as
// the container itself and long before any connection. A route that enters the
// module from above therefore runs straight over the title glyphs. The baked
// SVG is post-processed a second time: every module title drops 4px away from
// the top edge, and a title a route crosses is re-rendered above the diagram.
// The plate behind it repeats the container fill, so the solid line is erased
// there; the same stretch of the route is then redrawn as a dash of at least
// three segments, which reads as the line passing behind the label.

const (
	// d2TitleDrop is the extra distance, in px, between a module title and the
	// top edge of its container.
	d2TitleDrop  = 4.0
	d2TitlePadX  = 8.0
	d2TitlePadY  = 3.0
	d2TitleInset = 3.0
)

var (
	d2TitleRE    = regexp.MustCompile(`(?s)<g class="[^"]*"><g class="shape"><rect ([^>]*?)/></g><text ([^>]*)>(.*?)</text></g>`)
	d2TspanRE    = regexp.MustCompile(`(?s)<tspan\b([^>]*)>(.*?)</tspan>`)
	d2FontSizeRE = regexp.MustCompile(`font-size:\s*([-0-9.]+)px`)
	d2AnchorRE   = regexp.MustCompile(`text-anchor:\s*(start|middle|end)`)
	d2MarkupRE   = regexp.MustCompile(`(?s)<[^>]*>`)
	d2StyleRE    = regexp.MustCompile(`([a-z-]+)\s*:\s*([-0-9.]+)`)
)

// d2Box is an axis-aligned label box in SVG user units.
type d2Box struct {
	x1, y1, x2, y2 float64
}

// d2ContainerRect is the outline of a module (subgraph) the same way the baked
// SVG carries it: a rounded rect with a fill that may be transparent when the
// module is a subdivision of an outer one.
type d2ContainerRect struct {
	x, y, w, h float64
	fill       string
}

type d2Title struct {
	start, end int    // whole <text> element
	attrs      string // <text> attributes, before the drop
	content    string
	box        d2Box // estimated glyph box, already dropped
	cover      d2Box
	fill       string
	dashes     []string // dashed passes of the routes that cross the plate
	covered    bool
}

// d2Route is one connection: its sampled geometry and the stroke it is drawn
// with, so the dashed pass under a title can match the line it interrupts.
type d2Route struct {
	points []d2Point
	stroke string
	width  string
}

// spaceD2ModuleTitles drops module titles away from their container's top edge
// and covers the routes that still cut through them.
func spaceD2ModuleTitles(svg string) string {
	matches := d2TitleRE.FindAllStringSubmatchIndex(svg, -1)
	if len(matches) == 0 {
		return svg
	}

	var containers []d2ContainerRect
	for _, m := range d2RectRE.FindAllStringSubmatchIndex(svg, -1) {
		attrs := svg[m[2]:m[3]]
		if rx, ok := d2Number(attrs, "rx"); !ok || rx <= 0 {
			continue
		}
		x, okX := d2Number(attrs, "x")
		y, okY := d2Number(attrs, "y")
		w, okW := d2Number(attrs, "width")
		h, okH := d2Number(attrs, "height")
		if !okX || !okY || !okW || !okH {
			continue
		}
		containers = append(containers, d2ContainerRect{x: x, y: y, w: w, h: h, fill: d2Attr(attrs, "fill")})
	}
	background := d2BackgroundFill(svg)
	routes := d2ConnectionRoutes(svg)

	var titles []*d2Title
	for _, m := range matches {
		rectAttrs := svg[m[2]:m[3]]
		attrs := svg[m[4]:m[5]]
		content := svg[m[6]:m[7]]
		if rx, ok := d2Number(rectAttrs, "rx"); !ok || rx <= 0 {
			continue
		}
		if !d2IsModuleTitle(attrs) {
			continue
		}
		box, ok := d2TitleBox(attrs, content, d2TitleDrop)
		if !ok {
			continue
		}
		// The text anchor is always inside the module it labels, so the
		// container is resolved from it rather than from the estimated box.
		ax, _ := d2Number(attrs, "x")
		ay, _ := d2Number(attrs, "y")
		rect := d2ContainerAt(containers, d2Point{X: ax, Y: ay + d2TitleDrop})
		t := &d2Title{
			start:   m[4] - len("<text "),
			end:     m[7] + len("</text>"),
			attrs:   attrs,
			content: content,
			box:     box,
			fill:    d2TitleFill(rect, containers, background),
		}
		t.cover = d2Box{
			x1: box.x1 - d2TitlePadX, y1: box.y1 - d2TitlePadY,
			x2: box.x2 + d2TitlePadX, y2: box.y2 + d2TitlePadY,
		}
		if rect != nil {
			t.cover = t.cover.clamp(*rect)
		}
		if t.cover.x2-t.cover.x1 > 2 && t.cover.y2-t.cover.y1 > 2 {
			t.dashes = d2CoverDashes(routes, t.cover)
		}
		t.covered = len(t.dashes) > 0
		titles = append(titles, t)
	}
	if len(titles) == 0 {
		return svg
	}

	type edit struct {
		start, end int
		text       string
	}
	var edits []edit
	var covers []*d2Title
	for _, t := range titles {
		if t.covered {
			// The title is re-emitted at the end of the SVG, above the routes.
			edits = append(edits, edit{start: t.start, end: t.end})
			covers = append(covers, t)
			continue
		}
		edits = append(edits, edit{
			start: t.start,
			end:   t.start + len("<text ") + len(t.attrs) + 1,
			text:  "<text " + d2WithTranslate(t.attrs, 0, d2TitleDrop) + ">",
		})
	}
	sort.Slice(edits, func(i, j int) bool { return edits[i].start > edits[j].start })
	for _, e := range edits {
		svg = svg[:e.start] + e.text + svg[e.end:]
	}

	if len(covers) == 0 {
		return svg
	}
	end := d2InnerSVGEnd(svg)
	if end < 0 {
		return svg
	}
	var b strings.Builder
	for _, c := range covers {
		b.WriteString(`<g class="d2-title-cover"><rect class="d2-title-plate" x="` + d2f(c.cover.x1) +
			`" y="` + d2f(c.cover.y1) +
			`" width="` + d2f(c.cover.x2-c.cover.x1) +
			`" height="` + d2f(c.cover.y2-c.cover.y1) +
			`" rx="6" fill="` + c.fill + `"/>`)
		for _, dash := range c.dashes {
			b.WriteString(dash)
		}
		b.WriteString(`<text ` + d2WithTranslate(c.attrs, 0, d2TitleDrop) + `>` + c.content + `</text></g>`)
	}
	return svg[:end] + b.String() + svg[end:]
}

// d2IsModuleTitle reports whether a <text> carries a container label. D2 keeps
// module titles unbolded, while node and edge labels are text-bold/text-italic.
func d2IsModuleTitle(attrs string) bool {
	class := " " + d2Attr(attrs, "class") + " "
	return strings.Contains(class, " text ") &&
		!strings.Contains(class, "text-bold") &&
		!strings.Contains(class, "text-italic")
}

// d2TitleBox estimates the glyph box of a container title. D2 emits no
// textLength, and the browser's own measurement is not available while baking,
// so widths come from a per-rune advance table. The box only has to be good
// enough to hide a route behind the label, so an over-estimate is harmless.
func d2TitleBox(attrs, content string, drop float64) (d2Box, bool) {
	x, okX := d2Number(attrs, "x")
	y, okY := d2Number(attrs, "y")
	if !okX || !okY {
		return d2Box{}, false
	}
	size := 16.0
	if m := d2FontSizeRE.FindStringSubmatch(attrs); m != nil {
		if v, err := strconv.ParseFloat(m[1], 64); err == nil && v > 0 {
			size = v
		}
	}

	var baselines []float64
	var lines []string
	if tspans := d2TspanRE.FindAllStringSubmatch(content, -1); len(tspans) > 0 {
		cursor := y + drop
		for _, ts := range tspans {
			dy, _ := d2Number(ts[1], "dy")
			cursor += dy
			baselines = append(baselines, cursor)
			lines = append(lines, d2PlainText(ts[2]))
		}
	} else {
		baselines = []float64{y + drop}
		lines = []string{d2PlainText(content)}
	}

	width := 0.0
	for _, line := range lines {
		if w := d2LabelWidth(line, size); w > width {
			width = w
		}
	}
	// CJK glyphs fill the em box, so the label box reaches a full em above the
	// baseline. Over-estimating upwards is harmless: the plate is the module's
	// own colour and stays clamped inside it.
	top := baselines[0] - size
	bottom := baselines[len(baselines)-1] + size*0.22
	anchor := "middle"
	if m := d2AnchorRE.FindStringSubmatch(attrs); m != nil {
		anchor = m[1]
	}
	box := d2Box{x1: x, y1: top, x2: x + width, y2: bottom}
	switch anchor {
	case "middle":
		box.x1, box.x2 = x-width/2, x+width/2
	case "end":
		box.x1 = x - width
	}
	return box, true
}

// d2PlainText strips the inline markup D2 puts inside a <tspan> and decodes
// the entities it escapes, so widths are measured on what the reader sees.
func d2PlainText(s string) string {
	return strings.TrimSpace(html.UnescapeString(d2MarkupRE.ReplaceAllString(s, "")))
}

// d2LabelWidth sums a rough advance width per rune, in ems. CJK and full-width
// punctuation take a full em; Latin letters follow the usual proportional mix.
func d2LabelWidth(line string, size float64) float64 {
	var em float64
	for _, r := range line {
		em += d2RuneEm(r)
	}
	return em * size
}

func d2RuneEm(r rune) float64 {
	switch {
	case r == ' ' || r == '\u00a0':
		return 0.28
	case r >= 0x2E80: // CJK, kana, hangul and full-width punctuation
		return 1
	case r >= '0' && r <= '9':
		return 0.56
	case r >= 'A' && r <= 'Z':
		return 0.67
	case r >= 'a' && r <= 'z':
		return 0.53
	case strings.ContainsRune("iljItf.,:;|!'`()[]", r):
		return 0.28
	case strings.ContainsRune("mwMW@%&", r):
		return 0.87
	default:
		return 0.5
	}
}

func (b d2Box) clamp(r d2ContainerRect) d2Box {
	return d2Box{
		x1: math.Max(b.x1, r.x+d2TitleInset),
		y1: math.Max(b.y1, r.y+d2TitleInset),
		x2: math.Min(b.x2, r.x+r.w-d2TitleInset),
		y2: math.Min(b.y2, r.y+r.h-d2TitleInset),
	}
}

// d2ContainerAt returns the module a label sits in: the smallest container rect
// that holds its anchor, which is the innermost subgraph when modules are
// nested. The anchor, not the whole estimated box, decides: a title wider than
// its module must still be pinned to that module's inside.
func d2ContainerAt(containers []d2ContainerRect, at d2Point) *d2ContainerRect {
	var best *d2ContainerRect
	area := math.Inf(1)
	for i := range containers {
		c := &containers[i]
		if at.X < c.x || at.X > c.x+c.w || at.Y < c.y || at.Y > c.y+c.h {
			continue
		}
		if a := c.w * c.h; a < area {
			area = a
			best = c
		}
	}
	return best
}

// d2TitleFill resolves the colour the plate must use so it blends into its own
// module: the container's fill, then the nearest filled ancestor (nested
// subgraphs are transparent), then the page background.
func d2TitleFill(rect *d2ContainerRect, containers []d2ContainerRect, background string) string {
	if rect != nil && d2IsSolidFill(rect.fill) {
		return rect.fill
	}
	if rect != nil {
		inner := d2Box{x1: rect.x, y1: rect.y, x2: rect.x + rect.w, y2: rect.y + rect.h}
		var best *d2ContainerRect
		area := math.Inf(1)
		for i := range containers {
			c := &containers[i]
			if c == rect || !d2IsSolidFill(c.fill) {
				continue
			}
			if inner.x1 < c.x || inner.x2 > c.x+c.w || inner.y1 < c.y || inner.y2 > c.y+c.h {
				continue
			}
			if a := c.w * c.h; a < area {
				area = a
				best = c
			}
		}
		if best != nil {
			return best.fill
		}
	}
	return background
}

func d2IsSolidFill(fill string) bool {
	return fill != "" && fill != "none" && fill != "transparent"
}

// d2BackgroundFill reads the page colour from the full-canvas rect D2 paints
// first.
func d2BackgroundFill(svg string) string {
	for _, m := range d2RectRE.FindAllStringSubmatchIndex(svg, -1) {
		if fill := d2Attr(svg[m[2]:m[3]], "fill"); d2IsSolidFill(fill) {
			return fill
		}
	}
	return "#ffffff"
}

// d2ConnectionRoutes samples every connection, keeping the stroke each one is
// drawn with so the dashed pass can reuse it.
func d2ConnectionRoutes(svg string) []d2Route {
	var routes []d2Route
	for _, m := range d2PathRE.FindAllStringSubmatchIndex(svg, -1) {
		attrs := svg[m[2]:m[3]]
		if !strings.Contains(d2Attr(attrs, "class"), "connection") {
			continue
		}
		points := flattenD2Path(d2Attr(attrs, "d"))
		if len(points) < 2 {
			continue
		}
		routes = append(routes, d2Route{
			points: points,
			stroke: d2Attr(attrs, "stroke"),
			width:  d2StyleLength(attrs, "stroke-width"),
		})
	}
	return routes
}

// d2StyleLength reads a px value out of a style attribute, e.g. stroke-width:2.
func d2StyleLength(attrs, prop string) string {
	for _, m := range d2StyleRE.FindAllStringSubmatch(attrs, -1) {
		if m[1] == prop {
			return m[2]
		}
	}
	return ""
}

// d2CoverDashes redraws the part of each route that falls inside a title plate.
// At least three dashes span the plate, so the line still reads as continuing
// behind the label instead of stopping at it.
func d2CoverDashes(routes []d2Route, plate d2Box) []string {
	var out []string
	for _, route := range routes {
		for _, run := range d2RunsInBox(route.points, plate) {
			path := d2PolylinePath(run)
			if path == "" {
				continue
			}
			dash, gap := d2DashPattern(d2PolylineLength(run))
			stroke := route.stroke
			if stroke == "" {
				stroke = "currentColor"
			}
			width := route.width
			if width == "" {
				width = "2"
			}
			out = append(out, `<path class="d2-title-dash" d="`+path+`" fill="none" stroke="`+stroke+
				`" stroke-width="`+width+`" stroke-dasharray="`+dash+` `+gap+`" stroke-linecap="butt"/>`)
		}
	}
	return out
}

// d2RunsInBox returns the contiguous runs of a sampled route that lie inside
// box. A route may enter and leave more than once.
func d2RunsInBox(points []d2Point, box d2Box) [][]d2Point {
	var runs [][]d2Point
	var cur []d2Point
	for _, p := range points {
		if p.X >= box.x1 && p.X <= box.x2 && p.Y >= box.y1 && p.Y <= box.y2 {
			cur = append(cur, p)
			continue
		}
		if len(cur) >= 2 {
			runs = append(runs, cur)
		}
		cur = nil
	}
	if len(cur) >= 2 {
		runs = append(runs, cur)
	}
	return runs
}

// d2PolylinePath turns a sampled run into a polyline, thinned out so a long
// horizontal stretch does not bloat the SVG.
func d2PolylinePath(points []d2Point) string {
	if len(points) < 2 {
		return ""
	}
	step := 1
	if len(points) > 64 {
		step = len(points)/64 + 1
	}
	var b strings.Builder
	b.WriteString("M " + d2f(points[0].X) + " " + d2f(points[0].Y))
	for i := step; i < len(points); i += step {
		b.WriteString(" L " + d2f(points[i].X) + " " + d2f(points[i].Y))
	}
	if last := len(points) - 1; last%step != 0 {
		b.WriteString(" L " + d2f(points[last].X) + " " + d2f(points[last].Y))
	}
	return b.String()
}

func d2PolylineLength(points []d2Point) float64 {
	var total float64
	for i := 1; i < len(points); i++ {
		total += math.Hypot(points[i].X-points[i-1].X, points[i].Y-points[i-1].Y)
	}
	return total
}

// d2DashPattern fits at least three dashes into a covered run: the period is a
// third of the run, of which the dash takes a little over half.
func d2DashPattern(length float64) (string, string) {
	period := math.Max(length/3.2, 6)
	dash := math.Max(period*0.58, 3)
	gap := math.Max(period-dash, 1.5)
	return d2f(dash), d2f(gap)
}

// d2InnerSVGEnd is the offset of the closing tag of the diagram's own <svg>.
// D2 nests that svg inside a wrapper svg, so the overlay must go before the
// inner one to share its viewBox.
func d2InnerSVGEnd(svg string) int {
	outer := strings.LastIndex(svg, "</svg>")
	if outer < 0 {
		return -1
	}
	if inner := strings.LastIndex(svg[:outer], "</svg>"); inner >= 0 {
		return inner
	}
	return outer
}

func d2WithTranslate(attrs string, dx, dy float64) string {
	value := "translate(" + d2f(dx) + " " + d2f(dy) + ")"
	if m := d2TransformRE.FindStringSubmatchIndex(attrs); m != nil {
		return attrs[:m[2]] + value + " " + attrs[m[2]:m[3]] + attrs[m[3]:]
	}
	return attrs + ` transform="` + value + `"`
}

func d2f(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func boxHitsPoint(center d2Point, w, h, pad float64, points []d2Point) bool {
	for _, p := range points {
		if math.Abs(p.X-center.X) <= w/2+pad && math.Abs(p.Y-center.Y) <= h/2+pad {
			return true
		}
	}
	return false
}

func nearestIndex(points []d2Point, p d2Point) int {
	best, bestDist := 0, math.Inf(1)
	for i, q := range points {
		if d := math.Hypot(q.X-p.X, q.Y-p.Y); d < bestDist {
			best, bestDist = i, d
		}
	}
	return best
}

func nearestOnPath(points []d2Point, p d2Point) (d2Point, float64) {
	best := points[0]
	bestDist := math.Inf(1)
	for i := 0; i+1 < len(points); i++ {
		c, d := closestOnSegment(points[i], points[i+1], p)
		if d < bestDist {
			best, bestDist = c, d
		}
	}
	return best, bestDist
}

func closestOnSegment(a, b, p d2Point) (d2Point, float64) {
	dx, dy := b.X-a.X, b.Y-a.Y
	den := dx*dx + dy*dy
	if den == 0 {
		return a, math.Hypot(p.X-a.X, p.Y-a.Y)
	}
	t := ((p.X-a.X)*dx + (p.Y-a.Y)*dy) / den
	t = math.Max(0, math.Min(1, t))
	q := d2Point{X: a.X + t*dx, Y: a.Y + t*dy}
	return q, math.Hypot(p.X-q.X, p.Y-q.Y)
}

// pathCorners marks sampled points where the route turns sharply. The window
// is a few pixels wide so ELK's rounded elbows still register as corners while
// the gentle bend of a smooth spline does not.
func pathCorners(points []d2Point) []d2Point {
	const look = 7
	if len(points) < look*2+1 {
		return nil
	}
	var out []d2Point
	for i := look; i < len(points)-look; i++ {
		a := points[i-look]
		b := points[i]
		c := points[i+look]
		v1x, v1y := b.X-a.X, b.Y-a.Y
		v2x, v2y := c.X-b.X, c.Y-b.Y
		n1 := math.Hypot(v1x, v1y)
		n2 := math.Hypot(v2x, v2y)
		if n1 == 0 || n2 == 0 {
			continue
		}
		cos := (v1x*v2x + v1y*v2y) / (n1 * n2)
		cos = math.Max(-1, math.Min(1, cos))
		if math.Acos(cos) > 30*math.Pi/180 {
			out = append(out, b)
		}
	}
	return out
}

// flattenD2Path turns an SVG path into points sampled about one pixel apart.
// Only the commands D2 emits for connections are needed, but the usual
// relative forms are accepted too.
func flattenD2Path(d string) []d2Point {
	tokens := d2PathTokens(d)
	var points []d2Point
	var cur, start d2Point
	cmd := byte(0)
	var nums []float64
	var flush func()
	flush = func() {
		switch cmd {
		case 'M', 'm':
			if len(nums) < 2 {
				nums = nil
				return
			}
			cur = d2Point{X: nums[0], Y: nums[1]}
			if cmd == 'm' {
				cur.X += start.X
				cur.Y += start.Y
			}
			start = cur
			points = append(points, cur)
			nums = nums[2:]
			cmd = 'L'
			if len(nums) >= 2 {
				flush()
			}
		case 'L', 'l':
			if len(nums) < 2 {
				nums = nil
				return
			}
			next := d2Point{X: nums[0], Y: nums[1]}
			if cmd == 'l' {
				next.X += cur.X
				next.Y += cur.Y
			}
			points = appendSegment(points, cur, next)
			cur = next
			nums = nums[2:]
			if len(nums) >= 2 {
				flush()
			}
		case 'H', 'h':
			if len(nums) < 1 {
				nums = nil
				return
			}
			x := nums[0]
			if cmd == 'h' {
				x += cur.X
			}
			next := d2Point{X: x, Y: cur.Y}
			points = appendSegment(points, cur, next)
			cur = next
			nums = nums[1:]
			if len(nums) >= 1 {
				flush()
			}
		case 'V', 'v':
			if len(nums) < 1 {
				nums = nil
				return
			}
			y := nums[0]
			if cmd == 'v' {
				y += cur.Y
			}
			next := d2Point{X: cur.X, Y: y}
			points = appendSegment(points, cur, next)
			cur = next
			nums = nums[1:]
			if len(nums) >= 1 {
				flush()
			}
		case 'C', 'c':
			if len(nums) < 6 {
				nums = nil
				return
			}
			p1 := d2Point{X: nums[0], Y: nums[1]}
			p2 := d2Point{X: nums[2], Y: nums[3]}
			p3 := d2Point{X: nums[4], Y: nums[5]}
			if cmd == 'c' {
				p1.X += cur.X
				p1.Y += cur.Y
				p2.X += cur.X
				p2.Y += cur.Y
				p3.X += cur.X
				p3.Y += cur.Y
			}
			points = appendCubic(points, cur, p1, p2, p3)
			cur = p3
			nums = nums[6:]
			if len(nums) >= 6 {
				flush()
			}
		case 'S', 's':
			if len(nums) < 4 {
				nums = nil
				return
			}
			p2 := d2Point{X: nums[0], Y: nums[1]}
			p3 := d2Point{X: nums[2], Y: nums[3]}
			if cmd == 's' {
				p2.X += cur.X
				p2.Y += cur.Y
				p3.X += cur.X
				p3.Y += cur.Y
			}
			p1 := cur
			if len(points) >= 2 {
				prev := points[len(points)-2]
				p1 = d2Point{X: 2*cur.X - prev.X, Y: 2*cur.Y - prev.Y}
			}
			points = appendCubic(points, cur, p1, p2, p3)
			cur = p3
			nums = nums[4:]
			if len(nums) >= 4 {
				flush()
			}
		case 'Q', 'q':
			if len(nums) < 4 {
				nums = nil
				return
			}
			p1 := d2Point{X: nums[0], Y: nums[1]}
			p2 := d2Point{X: nums[2], Y: nums[3]}
			if cmd == 'q' {
				p1.X += cur.X
				p1.Y += cur.Y
				p2.X += cur.X
				p2.Y += cur.Y
			}
			points = appendQuad(points, cur, p1, p2)
			cur = p2
			nums = nums[4:]
			if len(nums) >= 4 {
				flush()
			}
		default:
			nums = nil
		}
	}
	for _, tok := range tokens {
		if len(tok) == 1 && (tok[0] >= 'A' && tok[0] <= 'Z' || tok[0] >= 'a' && tok[0] <= 'z') {
			if len(nums) > 0 && cmd != 0 {
				flush()
			}
			if tok[0] == 'Z' || tok[0] == 'z' {
				cmd = 0
				nums = nil
				continue
			}
			cmd = tok[0]
			continue
		}
		v, err := strconv.ParseFloat(tok, 64)
		if err != nil {
			continue
		}
		nums = append(nums, v)
	}
	if len(nums) > 0 && cmd != 0 {
		flush()
	}
	var out []d2Point
	for _, p := range points {
		if len(out) == 0 || math.Hypot(p.X-out[len(out)-1].X, p.Y-out[len(out)-1].Y) > 0.01 {
			out = append(out, p)
		}
	}
	return out
}

func appendSegment(points []d2Point, a, b d2Point) []d2Point {
	n := int(math.Ceil(math.Hypot(b.X-a.X, b.Y-a.Y)))
	if n < 1 {
		return append(points, b)
	}
	if n > 600 {
		n = 600
	}
	for i := 1; i <= n; i++ {
		t := float64(i) / float64(n)
		points = append(points, d2Point{X: a.X + (b.X-a.X)*t, Y: a.Y + (b.Y-a.Y)*t})
	}
	return points
}

func cubicAt(a, p1, p2, b d2Point, t float64) d2Point {
	u := 1 - t
	return d2Point{
		X: u*u*u*a.X + 3*u*u*t*p1.X + 3*u*t*t*p2.X + t*t*t*b.X,
		Y: u*u*u*a.Y + 3*u*u*t*p1.Y + 3*u*t*t*p2.Y + t*t*t*b.Y,
	}
}

func appendCubic(points []d2Point, a, p1, p2, b d2Point) []d2Point {
	n := int(math.Ceil((math.Hypot(p1.X-a.X, p1.Y-a.Y) + math.Hypot(p2.X-p1.X, p2.Y-p1.Y) + math.Hypot(b.X-p2.X, b.Y-p2.Y)) / 2))
	if n < 4 {
		n = 4
	}
	if n > 120 {
		n = 120
	}
	prev := a
	for i := 1; i <= n; i++ {
		p := cubicAt(a, p1, p2, b, float64(i)/float64(n))
		points = appendSegment(points, prev, p)
		prev = p
	}
	return points
}

func appendQuad(points []d2Point, a, p1, b d2Point) []d2Point {
	p2 := d2Point{X: a.X + 2*(p1.X-a.X)/3, Y: a.Y + 2*(p1.Y-a.Y)/3}
	q1 := d2Point{X: b.X + 2*(p1.X-b.X)/3, Y: b.Y + 2*(p1.Y-b.Y)/3}
	return appendCubic(points, a, p2, q1, b)
}

func d2PathTokens(d string) []string {
	var out []string
	i := 0
	for i < len(d) {
		ch := d[i]
		switch {
		case ch == ' ' || ch == ',' || ch == '\n' || ch == '\t' || ch == '\r':
			i++
		case ch >= 'A' && ch <= 'Z' || ch >= 'a' && ch <= 'z':
			out = append(out, string(ch))
			i++
		default:
			start := i
			if d[i] == '-' || d[i] == '+' {
				i++
			}
			for i < len(d) && (d[i] >= '0' && d[i] <= '9' || d[i] == '.') {
				i++
			}
			if i < len(d) && (d[i] == 'e' || d[i] == 'E') {
				i++
				if i < len(d) && (d[i] == '-' || d[i] == '+') {
					i++
				}
				for i < len(d) && d[i] >= '0' && d[i] <= '9' {
					i++
				}
			}
			if i == start {
				i++
				continue
			}
			out = append(out, d[start:i])
		}
	}
	return out
}
