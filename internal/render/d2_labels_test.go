package render

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

var testBlackRectRE = regexp.MustCompile(`<rect x="([-0-9.]+)" y="([-0-9.]+)" width="([-0-9.]+)" height="([-0-9.]+)" fill="black"`)

func testHole(t *testing.T, svg string) (x, y, w, h float64) {
	t.Helper()
	m := testBlackRectRE.FindStringSubmatch(svg)
	if m == nil {
		t.Fatal("no label mask hole")
	}
	vals := make([]float64, 4)
	for i := range vals {
		vals[i], _ = strconv.ParseFloat(m[i+1], 64)
	}
	return vals[0], vals[1], vals[2], vals[3]
}

func TestNudgeD2EdgeLabelOffCorner(t *testing.T) {
	src := `<svg xmlns="http://www.w3.org/2000/svg"><mask id="m" maskUnits="userSpaceOnUse" x="-9" y="-9" width="500" height="500"><rect x="-9" y="-9" width="500" height="500" fill="white"/><rect x="22" y="244" width="274" height="21" fill="black"/></mask>` +
		`<path d="M 147 80 L 147 244 S 147 254 157 254 L 246.5 254" stroke="#0A0F25" class="connection stroke-B1" style="stroke-width:2;"/>` +
		`<text x="159" y="260" fill="#BAC2DE" class="text-italic fill-N2" style="text-anchor:middle;font-size:16px">这是一段比较长的连线说明文字</text></svg>`

	out := nudgeD2EdgeLabels(src)
	if out == src {
		t.Fatal("label sitting on the bend was not moved")
	}
	if !strings.Contains(out, `transform="translate(`) {
		t.Fatalf("text did not get a translate transform:\n%s", out)
	}
	_, y, _, h := testHole(t, out)
	if y+h/2 >= 254-4 {
		t.Fatalf("hole center %.1f is still on the corner (hole y=%.1f h=%.1f)", y+h/2, y, h)
	}
	// The label follows the vertical run, so its box moves left with it.
	x, _, w, _ := testHole(t, out)
	if math.Abs(x+w/2-159) < 1 {
		t.Fatalf("hole did not follow the route: x=%.1f w=%.1f", x, w)
	}
}

func TestNudgeD2EdgeLabelKeepsStraightLabel(t *testing.T) {
	src := `<svg xmlns="http://www.w3.org/2000/svg"><mask id="m"><rect x="0" y="0" width="400" height="200" fill="white"/><rect x="100" y="90" width="80" height="21" fill="black"/></mask>` +
		`<path d="M 0 100 L 400 100" class="connection stroke-B1"/>` +
		`<text x="140" y="105" class="text-italic fill-N2" style="text-anchor:middle;font-size:16px">说明</text></svg>`

	if out := nudgeD2EdgeLabels(src); out != src {
		t.Fatalf("straight-edge label should not move:\n%s", out)
	}
}

func TestNudgeD2EdgeLabelPreservesTransform(t *testing.T) {
	src := `<svg xmlns="http://www.w3.org/2000/svg"><mask id="m"><rect x="0" y="0" width="400" height="400" fill="white"/><rect x="80" y="190" width="120" height="21" fill="black"/></mask>` +
		`<path d="M 140 60 L 140 190 S 140 200 150 200 L 300 200" class="connection stroke-B1"/>` +
		`<text x="140" y="206" transform="rotate(0)" class="text-italic" style="text-anchor:middle;font-size:16px">说明</text></svg>`

	out := nudgeD2EdgeLabels(src)
	if !strings.Contains(out, `transform="translate(`) || !strings.Contains(out, `rotate(0)`) {
		t.Fatalf("existing transform was not preserved:\n%s", out)
	}
}
