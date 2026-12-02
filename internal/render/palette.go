package render

import "strconv"

// Module palettes for D2-rendered flowcharts.
//
// A Mermaid flowchart usually expresses architecture as subgraphs; drawing each
// top-level subgraph in its own hue makes module boundaries and the flows that
// cross them readable at a glance. Two palettes exist because md2x bakes every
// D2 diagram twice (light and dark) and a single set of fills cannot stay
// legible on both backgrounds.

// moduleStyle is one colour family: node fill/stroke/text, the tint used for
// the module container, and the muted colour for edges leaving the module.
type moduleStyle struct {
	Fill      string
	Stroke    string
	Text      string
	Container string
	Edge      string
}

type palette struct {
	Name  string
	Nodes []moduleStyle
}

// lightPalette keeps fills close to white so text stays the darkest element.
var lightPalette = palette{
	Name: "light",
	Nodes: []moduleStyle{
		{Fill: "#EAF1FE", Stroke: "#2F6FEB", Text: "#16325C", Container: "#F6F9FF", Edge: "#6E93D8"}, // blue
		{Fill: "#E8F6EE", Stroke: "#1F8A4C", Text: "#0E3B24", Container: "#F5FBF7", Edge: "#5DAE84"}, // green
		{Fill: "#FDF2E1", Stroke: "#B26A00", Text: "#452703", Container: "#FEF8EE", Edge: "#C89444"}, // amber
		{Fill: "#F2ECFE", Stroke: "#6D4ACF", Text: "#2C1A57", Container: "#F8F5FF", Edge: "#9277D6"}, // violet
		{Fill: "#E3F4F5", Stroke: "#0E7C86", Text: "#06373B", Container: "#F3FBFB", Edge: "#4FA5AC"}, // teal
		{Fill: "#FDEBEE", Stroke: "#C0354B", Text: "#4A111C", Container: "#FEF5F6", Edge: "#CD7080"}, // rose
	},
}

// darkPalette uses deep fills with bright strokes so the same module keeps its
// identity on a dark page.
var darkPalette = palette{
	Name: "dark",
	Nodes: []moduleStyle{
		{Fill: "#16233B", Stroke: "#6EA8FF", Text: "#D9E7FF", Container: "#101B2C", Edge: "#3E5E93"}, // blue
		{Fill: "#12291D", Stroke: "#5BC98C", Text: "#D6F5E3", Container: "#0E1F17", Edge: "#2F6B48"}, // green
		{Fill: "#2E2110", Stroke: "#E0A44A", Text: "#FBEAD1", Container: "#211809", Edge: "#7A5A28"}, // amber
		{Fill: "#221A38", Stroke: "#A98BFF", Text: "#E7DEFF", Container: "#191330", Edge: "#54418A"}, // violet
		{Fill: "#0F2729", Stroke: "#4FC3CB", Text: "#D6F2F4", Container: "#0B1D1F", Edge: "#2A6D72"}, // teal
		{Fill: "#2C1620", Stroke: "#F2748C", Text: "#FBDCE3", Container: "#201016", Edge: "#7A3644"}, // rose
	},
}

// slot returns the colour family for the n-th module, wrapping around.
func (p palette) slot(n int) moduleStyle {
	return p.Nodes[n%len(p.Nodes)]
}

// moduleClassName is the D2 class a module slot maps to.
func moduleClassName(slot int) string {
	return "mod" + strconv.Itoa(slot)
}
