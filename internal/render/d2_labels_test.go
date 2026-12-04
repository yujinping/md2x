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

const testD2ContainerSVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 266 499"><svg class="d2-svg" width="266" height="499" viewBox="-9 -9 266 499">` +
	`<rect x="-9" y="-9" width="266" height="499" fill="#FFFFFF" class=" fill-N7" stroke-width="0"/>` +
	`<g class="c_cloud"><g class="shape"><rect x="12" y="153" width="224" height="316" rx="12" stroke="#2d6cdf" fill="#f5f7fa" style="stroke-width:2;"/></g>` +
	`<text x="124" y="186" fill="#1f2d3d" class="text" style="text-anchor:middle;font-size:28px">边缘计量面</text></g>` +
	`<g class="c_cloud.n_A"><g class="shape"><rect x="62" y="217" width="124" height="66" fill="#DEE1EB" class=" fill-B5"/></g>` +
	`<text x="124" y="255.5" class="text-bold fill-N1" style="text-anchor:middle;font-size:16px">令牌缓存</text></g>` +
	`<g class="edge"><path d="M 124 80 L 124 213" stroke="#0A0F25" fill="none" class="connection stroke-B1"/></g>` +
	`<mask id="m"><rect x="-9" y="-9" width="266" height="499" fill="white"/></mask></svg></svg>`

func TestD2ModuleTitleDropsAndCoversCrossingRoute(t *testing.T) {
	out := spaceD2ModuleTitles(testD2ContainerSVG)
	if !strings.HasSuffix(out, ">边缘计量面</text></g></svg></svg>") {
		t.Fatalf("title was left under the route instead of being re-rendered last:\n%s", out)
	}
	if n := strings.Count(out, ">边缘计量面</text>"); n != 1 {
		t.Fatalf("title should be drawn once, got %d copies", n)
	}
	if !strings.Contains(out, `class="d2-title-plate" x="`) || !strings.Contains(out, `fill="#f5f7fa"`) {
		t.Fatalf("plate should reuse the container fill:\n%s", out)
	}
	if strings.Contains(out, `fill-opacity`) {
		t.Fatalf("plate must be opaque so the dashes sit on a clean fill:\n%s", out)
	}
	if !strings.Contains(out, `transform="translate(0 4)"`) {
		t.Fatalf("title was not dropped 4px:\n%s", out)
	}
	// The plate and the redrawn title must sit above the routes, i.e. after the
	// last connection and inside the diagram's own <svg>.
	plate := strings.Index(out, `class="d2-title-plate"`)
	lastPath := strings.LastIndex(out, `class="connection`)
	if plate < lastPath {
		t.Fatalf("plate is painted before the routes:\n%s", out)
	}
	if !strings.HasSuffix(out, `</g></svg></svg>`) {
		t.Fatalf("overlay should be the last child of the inner svg: %q", out[len(out)-40:])
	}
}

func TestD2ModuleTitleOffsetWithoutCrossing(t *testing.T) {
	src := strings.Replace(testD2ContainerSVG,
		`d="M 124 80 L 124 213"`, `d="M 300 80 L 300 213"`, 1)
	out := spaceD2ModuleTitles(src)
	if out == src {
		t.Fatal("title was not dropped")
	}
	if strings.Contains(out, "d2-title-plate") {
		t.Fatalf("nothing crosses the title, so no plate is needed:\n%s", out)
	}
	if !strings.Contains(out, `<text x="124" y="186" fill="#1f2d3d" class="text" style="text-anchor:middle;font-size:28px" transform="translate(0 4)">边缘计量面</text>`) {
		t.Fatalf("title should keep its place and only move 4px down:\n%s", out)
	}
}

func TestD2ModuleTitleCoverUsesAncestorFill(t *testing.T) {
	src := `<svg xmlns="http://www.w3.org/2000/svg"><svg class="d2-svg" width="400" height="400" viewBox="0 0 400 400">` +
		`<rect x="0" y="0" width="400" height="400" fill="#1E1E2E"/>` +
		`<g class="c_out"><g class="shape"><rect x="20" y="20" width="300" height="300" rx="12" fill="#232A3A"/></g>` +
		`<text x="170" y="53" class="text" style="text-anchor:middle;font-size:28px">外层模块</text></g>` +
		`<g class="c_out.c_in"><g class="shape"><rect x="60" y="120" width="200" height="160" rx="12" fill="transparent"/></g>` +
		`<text x="160" y="149" class="text" style="text-anchor:middle;font-size:24px">内层模块</text></g>` +
		`<g class="edge"><path d="M 160 60 L 160 250" class="connection stroke-B1"/></g></svg></svg>`
	out := spaceD2ModuleTitles(src)
	if n := strings.Count(out, `class="d2-title-plate"`); n != 2 {
		t.Fatalf("both titles are crossed by the route, got %d plates:\n%s", n, out)
	}
	if n := strings.Count(out, `class="d2-title-dash"`); n != 2 {
		t.Fatalf("both covers need a dashed pass, got %d:\n%s", n, out)
	}
	if !strings.Contains(out, `fill="#232A3A"`) {
		t.Fatalf("transparent container should borrow the ancestor fill:\n%s", out)
	}
}

func TestD2ModuleTitlePlateSpansBothLines(t *testing.T) {
	src := `<svg xmlns="http://www.w3.org/2000/svg"><svg class="d2-svg" width="300" height="300" viewBox="0 0 300 300">` +
		`<rect x="0" y="0" width="300" height="300" fill="#FFFFFF"/>` +
		`<g class="c"><g class="shape"><rect x="10" y="100" width="280" height="180" rx="12" fill="#f5f7fa"/></g>` +
		`<text x="150" y="133" class="text" style="text-anchor:middle;font-size:28px"><tspan x="150" dy="0">多行标题第一行</tspan><tspan x="150" dy="32">第二行文字</tspan></text></g>` +
		`<g class="edge"><path d="M 150 20 L 150 160" class="connection stroke-B1"/></g></svg></svg>`
	out := spaceD2ModuleTitles(src)
	m := regexp.MustCompile(`class="d2-title-plate" x="([-0-9.]+)" y="([-0-9.]+)" width="([-0-9.]+)" height="([-0-9.]+)"`).FindStringSubmatch(out)
	if m == nil {
		t.Fatalf("multi-line title was not covered:\n%s", out)
	}
	h, _ := strconv.ParseFloat(m[4], 64)
	if h < 50 {
		t.Fatalf("plate height %.1f only covers one line", h)
	}
	if !strings.Contains(out, `<tspan x="150" dy="0">多行标题第一行</tspan>`) {
		t.Fatalf("line structure was not preserved:\n%s", out)
	}
}

func TestD2ModuleTitlePlateStaysInsideContainer(t *testing.T) {
	src := `<svg xmlns="http://www.w3.org/2000/svg"><svg class="d2-svg" width="300" height="300" viewBox="0 0 300 300">` +
		`<rect x="0" y="0" width="300" height="300" fill="#FFFFFF"/>` +
		`<g class="c"><g class="shape"><rect x="100" y="100" width="100" height="160" rx="12" fill="#f5f7fa"/></g>` +
		`<text x="150" y="133" class="text" style="text-anchor:middle;font-size:28px">一个比容器还宽得多的模块标题文字</text></g>` +
		`<g class="edge"><path d="M 150 20 L 150 160" class="connection stroke-B1"/></g></svg></svg>`
	out := spaceD2ModuleTitles(src)
	m := regexp.MustCompile(`class="d2-title-plate" x="([-0-9.]+)" y="[-0-9.]+" width="([-0-9.]+)"`).FindStringSubmatch(out)
	if m == nil {
		t.Fatalf("no plate:\n%s", out)
	}
	x, _ := strconv.ParseFloat(m[1], 64)
	w, _ := strconv.ParseFloat(m[2], 64)
	if x < 100 || x+w > 200 {
		t.Fatalf("plate %.1f..%.1f must stay inside the module (100..200):\n%s", x, x+w, out)
	}
}

func TestD2ModuleTitleWidthIgnoresEscapedMarkup(t *testing.T) {
	src := `<svg xmlns="http://www.w3.org/2000/svg"><svg class="d2-svg" width="400" height="300" viewBox="0 0 400 300">` +
		`<rect x="0" y="0" width="400" height="300" fill="#FFFFFF"/>` +
		`<g class="c"><g class="shape"><rect x="20" y="100" width="360" height="160" rx="12" fill="#f5f7fa"/></g>` +
		`<text x="200" y="133" class="text" style="text-anchor:middle;font-size:28px">A &amp; B</text></g>` +
		`<g class="edge"><path d="M 200 20 L 200 160" class="connection stroke-B1"/></g></svg></svg>`
	out := spaceD2ModuleTitles(src)
	m := regexp.MustCompile(`class="d2-title-plate" x="[-0-9.]+" y="[-0-9.]+" width="([-0-9.]+)"`).FindStringSubmatch(out)
	if m == nil {
		t.Fatalf("no plate:\n%s", out)
	}
	w, _ := strconv.ParseFloat(m[1], 64)
	// "A & B" is five glyphs: a 28px run should stay well under 120px.
	if w > 120 {
		t.Fatalf("plate width %.1f measured the escaped entity, not the text", w)
	}
}

func TestD2ModuleTitleCoverRedrawsRouteAsDashes(t *testing.T) {
	out := spaceD2ModuleTitles(testD2ContainerSVG)
	dashRE := regexp.MustCompile(`<path class="d2-title-dash" d="([^"]*)" fill="none" stroke="([^"]*)" stroke-width="([^"]*)" stroke-dasharray="([-0-9.]+) ([-0-9.]+)"`)
	m := dashRE.FindStringSubmatch(out)
	if m == nil {
		t.Fatalf("covered route was not redrawn as a dash:\n%s", out)
	}
	if m[2] != "#0A0F25" || m[3] != "2" {
		t.Fatalf("dash should reuse the connection stroke, got %q/%q", m[2], m[3])
	}
	nums := regexp.MustCompile(`[-0-9.]+`).FindAllString(m[1], -1)
	if len(nums) < 4 {
		t.Fatalf("dash path has no geometry: %q", m[1])
	}
	top, _ := strconv.ParseFloat(nums[1], 64)
	bottom, _ := strconv.ParseFloat(nums[len(nums)-1], 64)

	plateRE := regexp.MustCompile(`class="d2-title-plate" x="[-0-9.]+" y="([-0-9.]+)" width="[-0-9.]+" height="([-0-9.]+)"`)
	plate := plateRE.FindStringSubmatch(out)
	if plate == nil {
		t.Fatal("no plate")
	}
	py, _ := strconv.ParseFloat(plate[1], 64)
	ph, _ := strconv.ParseFloat(plate[2], 64)
	if math.Abs(top-py) > 2 || math.Abs(bottom-(py+ph)) > 2 {
		t.Fatalf("dash %.1f..%.1f should span the plate %.1f..%.1f", top, bottom, py, py+ph)
	}

	dash, _ := strconv.ParseFloat(m[4], 64)
	gap, _ := strconv.ParseFloat(m[5], 64)
	if dashes := ph / (dash + gap); dashes < 3 {
		t.Fatalf("plate only fits %.2f dashes (dash %.1f gap %.1f, height %.1f)", dashes, dash, gap, ph)
	}

	// Paint order inside the cover group: plate, then the dashes, then the text.
	plateAt := strings.Index(out, `class="d2-title-plate"`)
	dashAt := strings.Index(out, `class="d2-title-dash"`)
	textAt := strings.Index(out, `>边缘计量面</text>`)
	if !(plateAt < dashAt && dashAt < textAt) {
		t.Fatalf("wrong stacking: plate %d dash %d text %d", plateAt, dashAt, textAt)
	}
}

func TestD2ModuleTitleDashCountGrowsWithPlate(t *testing.T) {
	for _, height := range []float64{18, 40, 90} {
		plate := d2Box{x1: 0, y1: 0, x2: 200, y2: height}
		route := d2Route{points: appendSegment(nil, d2Point{X: 100, Y: -50}, d2Point{X: 100, Y: height + 50})}
		dashes := d2CoverDashes([]d2Route{route}, plate)
		if len(dashes) != 1 {
			t.Fatalf("height %.0f: want one dash pass, got %d", height, len(dashes))
		}
		m := regexp.MustCompile(`stroke-dasharray="([-0-9.]+) ([-0-9.]+)"`).FindStringSubmatch(dashes[0])
		if m == nil {
			t.Fatalf("height %.0f: no dash pattern in %s", height, dashes[0])
		}
		dash, _ := strconv.ParseFloat(m[1], 64)
		gap, _ := strconv.ParseFloat(m[2], 64)
		if got := height / (dash + gap); got < 3 {
			t.Fatalf("height %.0f only fits %.2f dashes", height, got)
		}
	}
}
