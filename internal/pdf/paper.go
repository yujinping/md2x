package pdf

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Size is a page size in CSS millimetres, the unit @page speaks.
type Size struct {
	WidthMM  float64
	HeightMM float64
}

// Named paper sizes, portrait orientation.
var papers = map[string]Size{
	"a3":      {WidthMM: 297, HeightMM: 420},
	"a4":      {WidthMM: 210, HeightMM: 297},
	"a5":      {WidthMM: 148, HeightMM: 210},
	"b5":      {WidthMM: 176, HeightMM: 250},
	"letter":  {WidthMM: 215.9, HeightMM: 279.4},
	"legal":   {WidthMM: 215.9, HeightMM: 355.6},
	"tabloid": {WidthMM: 279.4, HeightMM: 431.8},
}

// DefaultPaper is what an unspecified --paper resolves to.
const DefaultPaper = "a4"

// MarginMM is the default printable margin used for generated @page rules.
// It leaves room for binding and keeps Chrome's header/footer space free.
const MarginMM = 16

// ParsePaper accepts a name (A4, letter, …) or an explicit "210x297" size in
// millimetres. Landscape flips the axes.
func ParsePaper(name string, landscape bool) (Size, error) {
	raw := strings.ToLower(strings.TrimSpace(name))
	if raw == "" || raw == "auto" {
		raw = DefaultPaper
	}
	size, ok := papers[raw]
	if !ok {
		w, h, err := parseCustom(raw)
		if err != nil {
			return Size{}, fmt.Errorf("invalid paper %q (want A3, A4, A5, B5, Letter, Legal, Tabloid or 210x297)", name)
		}
		size = Size{WidthMM: w, HeightMM: h}
	}
	if size.WidthMM <= 0 || size.HeightMM <= 0 {
		return Size{}, fmt.Errorf("invalid paper %q: size must be positive", name)
	}
	if landscape {
		size.WidthMM, size.HeightMM = size.HeightMM, size.WidthMM
	}
	return size, nil
}

func parseCustom(raw string) (float64, float64, error) {
	left, right, ok := strings.Cut(raw, "x")
	if !ok {
		return 0, 0, fmt.Errorf("missing x")
	}
	w, err := strconv.ParseFloat(strings.TrimSpace(left), 64)
	if err != nil {
		return 0, 0, err
	}
	h, err := strconv.ParseFloat(strings.TrimSpace(right), 64)
	if err != nil {
		return 0, 0, err
	}
	if w < 10 || h < 10 || w > 1000 || h > 1000 {
		return 0, 0, fmt.Errorf("size out of range")
	}
	return w, h, nil
}

// CSS returns the @page size value in millimetres.
func (s Size) CSS() string {
	return fmt.Sprintf("%smm %smm", trimFloat(s.WidthMM), trimFloat(s.HeightMM))
}

// Inches converts the size for the DevTools printToPDF parameters.
func (s Size) Inches() (float64, float64) {
	return s.WidthMM / 25.4, s.HeightMM / 25.4
}

func trimFloat(v float64) string {
	if math.Abs(v-math.Round(v)) < 0.01 {
		return strconv.FormatFloat(math.Round(v), 'f', -1, 64)
	}
	return strconv.FormatFloat(math.Round(v*100)/100, 'f', -1, 64)
}
