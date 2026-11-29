package dbml

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

const (
	nodeW      = 280.0
	headerH    = 46.0
	rowH       = 24.0
	footerH    = 20.0
	gapX       = 96.0
	gapY       = 46.0
	padX       = 48.0
	topPad     = 92.0
	padBottom  = 48.0
	maxVisible = 18
	perSubCol  = 8
)

// Node is one placed table.
type Node struct {
	Table   *Table
	X, Y    float64
	W, H    float64
	ColY    map[string]float64
	Visible int
	Hidden  int
}

// GroupBox is the rounded background behind a TableGroup.
type GroupBox struct {
	Group *Group
	X, Y  float64
	W, H  float64
	Color string
}

// Edge is one routed foreign-key line.
type Edge struct {
	Ref            *Ref
	Path           string
	X1, Y1, X2, Y2 float64
	Back           bool
	FromMarker     string
	ToMarker       string
}

// Diagram is the complete laid-out schema.
type Diagram struct {
	Nodes  []*Node
	Edges  []*Edge
	Groups []GroupBox
	Width  float64
	Height float64
}

// Build lays out tables in dependency layers (parents left, children right).
// Cycles/back-edges are ignored for layering, so self-references and mutual
// references cannot inflate the canvas.
func Build(s *Schema) *Diagram {
	d := &Diagram{}
	if len(s.Tables) == 0 {
		d.Width, d.Height = 640, 240
		return d
	}

	n := len(s.Tables)
	index := make(map[string]int, n*2)
	for i, t := range s.Tables {
		index[t.Name] = i
		index[lastSegment(t.Name)] = i
	}
	lookup := func(name string) int {
		if i, ok := index[name]; ok {
			return i
		}
		if i, ok := index[lastSegment(name)]; ok {
			return i
		}
		return -1
	}

	children := make([][]int, n)
	connected := make([]bool, n)
	for _, r := range s.Refs {
		f, t := lookup(r.FromTable), lookup(r.ToTable)
		if f < 0 || t < 0 || f == t {
			continue
		}
		parent, child := t, f
		if r.Rel == "<" {
			parent, child = f, t
		}
		if r.Rel == "<>" {
			continue
		}
		children[parent] = append(children[parent], child)
		connected[f], connected[t] = true, true
	}

	layer := make([]int, n)
	state := make([]int, n)
	var dfs func(int)
	dfs = func(i int) {
		state[i] = 1
		for _, c := range children[i] {
			if state[c] == 1 {
				continue // back edge; do not create a feedback layer
			}
			if layer[c] <= layer[i] {
				layer[c] = layer[i] + 1
			}
			if state[c] == 0 {
				dfs(c)
			}
		}
		state[i] = 2
	}
	for i := 0; i < n; i++ {
		if state[i] == 0 {
			dfs(i)
		}
	}

	// Isolated tables go into their own final layer instead of bloating layer 0.
	maxConnectedLayer := -1
	for i := 0; i < n; i++ {
		if connected[i] && layer[i] > maxConnectedLayer {
			maxConnectedLayer = layer[i]
		}
	}
	isolatedLayer := maxConnectedLayer + 1
	if maxConnectedLayer < 0 {
		isolatedLayer = 0
	}
	for i := 0; i < n; i++ {
		if !connected[i] {
			layer[i] = isolatedLayer
		}
	}
	maxLayer := 0
	for _, l := range layer {
		if l > maxLayer {
			maxLayer = l
		}
	}
	buckets := make([][]int, maxLayer+1)
	for i := 0; i < n; i++ {
		buckets[layer[i]] = append(buckets[layer[i]], i)
	}
	for i := range buckets {
		sort.SliceStable(buckets[i], func(a, b int) bool {
			ta, tb := s.Tables[buckets[i][a]], s.Tables[buckets[i][b]]
			if ta.Group != tb.Group {
				return ta.Group < tb.Group
			}
			return ta.Name < tb.Name
		})
	}

	// Per-node geometry.
	nodeH := make([]float64, n)
	nodeVisible := make([]int, n)
	for i, t := range s.Tables {
		v := len(t.Columns)
		if v == 0 {
			v = 1
		}
		if v > maxVisible {
			v = maxVisible
		}
		nodeVisible[i] = v
		h := headerH + float64(v)*rowH + 10
		if len(t.Columns) > maxVisible {
			h += footerH
		}
		nodeH[i] = h
	}

	// Place each layer as one or more vertical sub-columns.
	x := padX
	maxHeight := 0.0
	type layerGeom struct {
		width  float64
		height float64
		subs   [][]int
	}
	geoms := make([]layerGeom, maxLayer+1)
	for l := 0; l <= maxLayer; l++ {
		subCount := int(math.Ceil(float64(len(buckets[l])) / perSubCol))
		if subCount < 1 {
			subCount = 1
		}
		subs := make([][]int, subCount)
		for k, idx := range buckets[l] {
			sc := k / perSubCol
			if sc >= subCount {
				sc = subCount - 1
			}
			subs[sc] = append(subs[sc], idx)
		}
		width := float64(subCount)*nodeW + float64(subCount-1)*gapX
		height := 0.0
		for _, sub := range subs {
			h := 0.0
			for _, i := range sub {
				h += nodeH[i] + gapY
			}
			if len(sub) > 0 {
				h -= gapY
			}
			if h > height {
				height = h
			}
		}
		geoms[l] = layerGeom{width: width, height: height, subs: subs}
		if height > maxHeight {
			maxHeight = height
		}
	}

	for l := 0; l <= maxLayer; l++ {
		g := geoms[l]
		yStart := topPad + (maxHeight-g.height)/2
		for sc, sub := range g.subs {
			y := yStart
			for _, i := range sub {
				t := s.Tables[i]
				node := &Node{Table: t, X: x + float64(sc)*(nodeW+gapX), Y: y, W: nodeW, H: nodeH[i], Visible: nodeVisible[i], Hidden: len(t.Columns) - nodeVisible[i], ColY: map[string]float64{}}
				for c := 0; c < node.Visible; c++ {
					name := ""
					if c < len(t.Columns) {
						name = t.Columns[c].Name
					}
					node.ColY[name] = y + headerH + float64(c)*rowH + rowH/2
				}
				d.Nodes = append(d.Nodes, node)
				y += nodeH[i] + gapY
			}
		}
		x += g.width + gapX
	}
	d.Width = x - gapX + padX
	d.Height = topPad + maxHeight + padBottom
	if d.Width < 720 {
		d.Width = 720
	}

	// Group boxes behind nodes.
	groupOrder := make([]string, 0, len(s.Groups))
	for _, g := range s.Groups {
		groupOrder = append(groupOrder, g.Name)
	}
	for gi, g := range s.Groups {
		var minX, minY, maxX, maxY float64
		found := false
		for _, node := range d.Nodes {
			if node.Table.Group != g.Name {
				continue
			}
			if !found {
				minX, minY, maxX, maxY = node.X, node.Y, node.X+node.W, node.Y+node.H
				found = true
			} else {
				minX = math.Min(minX, node.X)
				minY = math.Min(minY, node.Y)
				maxX = math.Max(maxX, node.X+node.W)
				maxY = math.Max(maxY, node.Y+node.H)
			}
		}
		if !found {
			continue
		}
		color := g.Color
		if color == "" {
			color = groupColor(gi, g.Name)
		}
		d.Groups = append(d.Groups, GroupBox{Group: g, X: minX - 16, Y: minY - 30, W: maxX - minX + 32, H: maxY - minY + 46, Color: color})
	}

	// Route refs. Top lanes are reserved by topPad.
	lane := 0
	for _, r := range s.Refs {
		fi, ti := lookup(r.FromTable), lookup(r.ToTable)
		if fi < 0 || ti < 0 {
			continue
		}
		from, to := nodeByTable(d.Nodes, s.Tables[fi]), nodeByTable(d.Nodes, s.Tables[ti])
		if from == nil || to == nil {
			continue
		}
		y1 := from.ColY[r.FromCol]
		if y1 == 0 {
			y1 = from.Y + from.H/2
		}
		y2 := to.ColY[r.ToCol]
		if y2 == 0 {
			y2 = to.Y + to.H/2
		}
		back := from.X >= to.X
		var x1, x2 float64
		if back {
			x1, x2 = from.X, to.X+to.W
		} else {
			x1, x2 = from.X+from.W, to.X
		}
		var path string
		if back {
			laneY := 34.0 + float64(lane%7)*13
			path = roundedPath([][2]float64{{x1, y1}, {x1, laneY}, {x2, laneY}, {x2, y2}}, 10)
			lane++
		} else if math.Abs(from.X-to.X) < 1 {
			side := math.Max(x1, x2) + 34 + float64(lane%5)*12
			path = roundedPath([][2]float64{{x1, y1}, {side, y1}, {side, y2}, {x2, y2}}, 10)
			lane++
		} else {
			mid := (x1 + x2) / 2
			path = roundedPath([][2]float64{{x1, y1}, {mid, y1}, {mid, y2}, {x2, y2}}, 10)
		}
		fromMarker, toMarker := "many", "one"
		switch r.Rel {
		case "<":
			fromMarker, toMarker = "one", "many"
		case "-":
			fromMarker, toMarker = "one", "one"
		case "<>":
			fromMarker, toMarker = "many", "many"
		}
		d.Edges = append(d.Edges, &Edge{Ref: r, Path: path, X1: x1, Y1: y1, X2: x2, Y2: y2, Back: back, FromMarker: fromMarker, ToMarker: toMarker})
	}
	return d
}

// roundedPath draws an orthogonal polyline with a small radius at each corner.
func roundedPath(points [][2]float64, radius float64) string {
	if len(points) < 2 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "M%.1f %.1f", points[0][0], points[0][1])
	for i := 1; i < len(points)-1; i++ {
		prev, corner, next := points[i-1], points[i], points[i+1]
		d1 := math.Hypot(corner[0]-prev[0], corner[1]-prev[1])
		d2 := math.Hypot(next[0]-corner[0], next[1]-corner[1])
		r := math.Min(radius, math.Min(d1, d2)/2)
		if r < 0.5 {
			fmt.Fprintf(&b, " L%.1f %.1f", corner[0], corner[1])
			continue
		}
		ax := corner[0] + (prev[0]-corner[0])*r/d1
		ay := corner[1] + (prev[1]-corner[1])*r/d1
		bx := corner[0] + (next[0]-corner[0])*r/d2
		by := corner[1] + (next[1]-corner[1])*r/d2
		fmt.Fprintf(&b, " L%.1f %.1f Q%.1f %.1f %.1f %.1f", ax, ay, corner[0], corner[1], bx, by)
	}
	last := points[len(points)-1]
	fmt.Fprintf(&b, " L%.1f %.1f", last[0], last[1])
	return b.String()
}

func nodeByTable(nodes []*Node, t *Table) *Node {
	for _, n := range nodes {
		if n.Table == t {
			return n
		}
	}
	return nil
}

var palette = []string{"#4c8dff", "#22a06b", "#d97706", "#a855f7", "#e5484d", "#0891b2", "#db2777", "#65a30d"}

func groupColor(i int, name string) string {
	if i < len(palette) {
		return palette[i]
	}
	h := 0
	for _, r := range name {
		h = (h*31 + int(r)) % len(palette)
	}
	return palette[h]
}
