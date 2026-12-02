package render

import (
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
