package render

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

// diagramCSS is injected once per page when at least one diagram was baked.
// Diagrams fit the content column by default; the toolbar scales them up on
// demand and switches the frame to drag-to-pan instead of a permanent
// horizontal scrollbar.
const diagramCSS = `<style>
.md2x-diagram{position:relative;margin:1.6em 0;text-align:center}
.md2x-diagram-frame{position:relative;text-align:center}
.md2x-diagram-frame svg{display:block;margin:0 auto;max-width:100%;height:auto}
.md2x-diagram.is-zoomed .md2x-diagram-frame{overflow:auto;overscroll-behavior:contain;cursor:grab;scrollbar-width:thin;scrollbar-color:rgba(128,136,124,.45) transparent}
.md2x-diagram.is-zoomed .md2x-diagram-frame.is-panning{cursor:grabbing;user-select:none}
.md2x-diagram-tools{display:flex;justify-content:center;gap:4px;margin-top:10px;opacity:.5;transition:opacity .15s ease}
.md2x-diagram:hover .md2x-diagram-tools,.md2x-diagram:focus-within .md2x-diagram-tools{opacity:1}
.md2x-diagram-tools button{appearance:none;display:inline-flex;align-items:center;justify-content:center;min-width:30px;height:26px;padding:0 9px;border:1px solid;border-color:color-mix(in srgb,currentColor 28%,transparent);border-radius:7px;background:transparent;color:inherit;font:inherit;font-size:12px;line-height:1;letter-spacing:.02em;cursor:pointer;transition:background .12s ease}
.md2x-diagram-tools button:hover{background:color-mix(in srgb,currentColor 10%,transparent)}
.md2x-diagram-tools button:active{transform:translateY(1px)}
.md2x-diagram-tools button:disabled{opacity:.3;cursor:default;background:transparent}
.md2x-zoom-label{min-width:58px;font-variant-numeric:tabular-nums}
.md2x-diagram-dark{display:none}
html[data-theme="dark"] .md2x-diagram-light{display:none}
html[data-theme="dark"] .md2x-diagram-dark{display:block}
@media print{.md2x-diagram{break-inside:avoid}.md2x-diagram-tools{display:none!important}.md2x-diagram-frame{overflow:visible!important}.md2x-diagram-frame svg{width:100%!important;height:auto!important;max-width:100%!important}}
</style>
<script>
(function(){
  var MIN=0.5,MAX=4,STEP=0.25;
  function naturalWidth(svg){
    var raw=svg.getAttribute('width')||'';
    var n=parseFloat(raw);
    if(isFinite(n)&&n>0&&raw.indexOf('%')<0)return n;
    var vb=(svg.getAttribute('viewBox')||'').split(/[\s,]+/);
    if(vb.length===4){n=parseFloat(vb[2]);if(isFinite(n)&&n>0)return n;}
    return 0;
  }
  function setup(fig){
    if(fig.getAttribute('data-md2x-zoom-ready'))return;
    fig.setAttribute('data-md2x-zoom-ready','1');
    var frame=fig.querySelector('.md2x-diagram-frame');
    if(!frame)return;
    var svgs=Array.prototype.slice.call(frame.querySelectorAll('.md2x-diagram-light > svg,.md2x-diagram-dark > svg'));
    if(!svgs.length)return;
    var label=fig.querySelector('.md2x-zoom-label');
    var btnOut=fig.querySelector('[data-md2x-zoom="out"]');
    var btnIn=fig.querySelector('[data-md2x-zoom="in"]');
    var naturals=svgs.map(naturalWidth);
    var zoom=1;
    function apply(){
      var avail=fig.clientWidth;
      if(!avail)return;
      for(var i=0;i<svgs.length;i++){
        var base=naturals[i]?Math.min(naturals[i],avail):avail;
        var px=Math.round(base*zoom);
        if(zoom<=1.001)px=Math.min(px,Math.floor(avail));
        var s=svgs[i];
        s.style.width=px+'px';
        s.style.height='auto';
        s.style.maxWidth=zoom>1.001?'none':'100%';
      }
      fig.classList.toggle('is-zoomed',zoom>1.001);
      if(label){
        label.textContent=Math.round(zoom*100)+'%';
        label.title=zoom>1.001?'恢复自适应宽度':'当前已自适应正文宽度';
      }
      if(btnOut)btnOut.disabled=zoom<=MIN+0.001;
      if(btnIn)btnIn.disabled=zoom>=MAX-0.001;
    }
    function setZoom(next,keepAnchor){
      next=Math.min(MAX,Math.max(MIN,Math.round(next*100)/100));
      if(Math.abs(next-zoom)<0.001)return;
      var prev=zoom;
      zoom=next;
      apply();
      if(!keepAnchor||prev<=1.001){frame.scrollLeft=0;frame.scrollTop=0;return;}
      var ratio=zoom/prev;
      frame.scrollLeft=frame.scrollLeft*ratio+(frame.clientWidth*(ratio-1))/2;
      frame.scrollTop=frame.scrollTop*ratio+(frame.clientHeight*(ratio-1))/2;
    }
    if(btnOut)btnOut.addEventListener('click',function(){setZoom(zoom-STEP,true);});
    if(btnIn)btnIn.addEventListener('click',function(){setZoom(zoom+STEP,true);});
    if(label)label.addEventListener('click',function(){setZoom(1);});
    frame.addEventListener('dblclick',function(e){
      if(e.target&&e.target.closest&&e.target.closest('a,button'))return;
      setZoom(zoom>1.001?1:2,true);
    });
    var pan=null;
    frame.addEventListener('pointerdown',function(e){
      if(zoom<=1.001||e.button!==0)return;
      pan={id:e.pointerId,x:e.clientX,y:e.clientY,left:frame.scrollLeft,top:frame.scrollTop};
      frame.classList.add('is-panning');
      try{frame.setPointerCapture(e.pointerId);}catch(err){}
    });
    frame.addEventListener('pointermove',function(e){
      if(!pan||pan.id!==e.pointerId)return;
      var dx=e.clientX-pan.x,dy=e.clientY-pan.y;
      frame.scrollLeft=pan.left-dx;
      frame.scrollTop=pan.top-dy;
      if(Math.abs(dx)+Math.abs(dy)>4)e.preventDefault();
    });
    function endPan(e){
      if(!pan||(e&&pan.id!==e.pointerId))return;
      pan=null;
      frame.classList.remove('is-panning');
      if(e&&frame.hasPointerCapture&&frame.hasPointerCapture(e.pointerId)){
        try{frame.releasePointerCapture(e.pointerId);}catch(err){}
      }
    }
    frame.addEventListener('pointerup',endPan);
    frame.addEventListener('pointercancel',endPan);
    frame.addEventListener('lostpointercapture',endPan);
    if(window.ResizeObserver){new ResizeObserver(function(){apply();}).observe(fig);}
    else{window.addEventListener('resize',apply);}
    apply();
  }
  function init(){
    var figs=document.querySelectorAll('.md2x-diagram');
    for(var i=0;i<figs.length;i++)setup(figs[i]);
  }
  if(document.readyState==='loading'){document.addEventListener('DOMContentLoaded',init);}else{init();}
})();
</script>`

type diagramSVG struct {
	light string
	dark  string
}

type diagramBlock struct {
	start  int
	end    int
	source string // HTML-unescaped Mermaid source
	flow   bool
}

// bakeDiagrams replaces Mermaid fenced blocks with static SVGs. Flowcharts go
// through D2 when it is available; remaining Mermaid diagrams are baked with
// the local headless Chrome. Anything that cannot be baked stays a runtime
// Mermaid block, so a missing tool never breaks an export.
func bakeDiagrams(doc string, opts Options) (string, bool, bool, []string) {
	mode, err := NormalizeDiagramMode(opts.Diagram)
	if err != nil {
		mode = "auto"
	}
	blocks := extractMermaidBlocks(doc)
	if len(blocks) == 0 || mode == "mermaid" {
		if len(blocks) == 0 {
			return doc, false, false, nil
		}
		return convertMermaidRuntime(doc, blocks), true, false, nil
	}

	warnings := []string{}
	d2Bin := ""
	chromeBin := ""
	if mode == "auto" || mode == "d2" {
		d2Bin = findD2()
	}
	if mode == "auto" || mode == "d2" || mode == "svg" {
		chromeBin = findChrome()
	}
	if mode == "d2" && d2Bin == "" {
		warnings = append(warnings, "d2 CLI not found; flowcharts fall back to Mermaid")
	}
	if mode == "svg" && chromeBin == "" {
		warnings = append(warnings, "Chrome not found; Mermaid diagrams fall back to runtime rendering")
	}

	replacements := make([]string, len(blocks))
	fallbacks := map[int]string{}
	var bakeIdx []int
	var bakeSources []string
	anyBaked := false

	for i, block := range blocks {
		if d2Bin != "" && (mode == "auto" || mode == "d2") && block.flow {
			d2light, ok := mermaidToD2(block.source)
			d2dark, _ := mermaidToD2Theme(block.source, true)
			if ok {
				if svg, err := renderD2Cached(d2Bin, d2light, d2dark); err == nil && svg.light != "" {
					replacements[i] = diagramFigure(svg)
					anyBaked = true
					continue
				} else if mode == "d2" {
					warnings = append(warnings, "d2 render failed; falling back to Mermaid: "+err.Error())
				}
			}
		}
		if chromeBin != "" {
			bakeIdx = append(bakeIdx, i)
			bakeSources = append(bakeSources, block.source)
			continue
		}
		fallbacks[i] = block.source
	}

	if len(bakeSources) > 0 {
		results, err := bakeMermaidBatch(chromeBin, bakeSources)
		if err != nil {
			warnings = append(warnings, "Mermaid baking unavailable: "+err.Error())
		}
		for k, idx := range bakeIdx {
			if err == nil {
				if svg, ok := results[k]; ok && svg.light != "" {
					replacements[idx] = diagramFigure(svg)
					anyBaked = true
					continue
				}
			}
			fallbacks[idx] = blocks[idx].source
		}
	}

	var out strings.Builder
	pos := 0
	hasRuntime := false
	for i, block := range blocks {
		out.WriteString(doc[pos:block.start])
		replacement := replacements[i]
		if replacement == "" {
			// Use the same escaped source the runtime path expects.
			src := fallbacks[i]
			replacement = `<div class="mermaid">` + html.EscapeString(src) + `</div>`
			hasRuntime = true
		}
		out.WriteString(replacement)
		pos = block.end
	}
	out.WriteString(doc[pos:])
	return out.String(), hasRuntime, anyBaked, warnings
}

func convertMermaidRuntime(doc string, blocks []diagramBlock) string {
	var out strings.Builder
	pos := 0
	for _, block := range blocks {
		out.WriteString(doc[pos:block.start])
		out.WriteString(`<div class="mermaid">` + html.EscapeString(block.source) + `</div>`)
		pos = block.end
	}
	out.WriteString(doc[pos:])
	return out.String()
}

func extractMermaidBlocks(doc string) []diagramBlock {
	positions := mermaidRE.FindAllStringSubmatchIndex(doc, -1)
	blocks := make([]diagramBlock, 0, len(positions))
	for _, m := range positions {
		source := html.UnescapeString(doc[m[2]:m[3]])
		blocks = append(blocks, diagramBlock{
			start:  m[0],
			end:    m[1],
			source: source,
			flow:   isFlowchartSource(source),
		})
	}
	return blocks
}

func isFlowchartSource(src string) bool {
	for _, line := range strings.Split(src, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		lower := strings.ToLower(line)
		return strings.HasPrefix(lower, "flowchart") || strings.HasPrefix(lower, "graph")
	}
	return false
}

func diagramFigure(svg diagramSVG) string {
	dark := svg.dark
	if dark == "" {
		dark = svg.light
	}
	return `<figure class="md2x-diagram">` +
		`<div class="md2x-diagram-frame">` +
		`<div class="md2x-diagram-light">` + svg.light + `</div>` +
		`<div class="md2x-diagram-dark">` + dark + `</div>` +
		`</div>` +
		`<div class="md2x-diagram-tools" role="group" aria-label="图表缩放">` +
		`<button type="button" data-md2x-zoom="out" aria-label="缩小图表" title="缩小">−</button>` +
		`<button type="button" data-md2x-zoom="fit" class="md2x-zoom-label" title="恢复自适应宽度">100%</button>` +
		`<button type="button" data-md2x-zoom="in" aria-label="放大图表" title="放大">+</button>` +
		`</div>` +
		`</figure>`
}

// NormalizeDiagramMode validates the --diagram value.
func NormalizeDiagramMode(mode string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "", "auto":
		return "auto", nil
	case "d2", "mermaid", "svg":
		return strings.ToLower(strings.TrimSpace(mode)), nil
	default:
		return "", fmt.Errorf("invalid diagram mode %q (want auto, d2, mermaid or svg)", mode)
	}
}

func findD2() string {
	if p := strings.TrimSpace(os.Getenv("MD2X_D2")); p != "" {
		return p
	}
	if p, err := exec.LookPath("d2"); err == nil {
		return p
	}
	return ""
}

func findChrome() string {
	if p := strings.TrimSpace(os.Getenv("MD2X_CHROME")); p != "" {
		return p
	}
	for _, name := range []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "chrome", "msedge"} {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	switch runtime.GOOS {
	case "darwin":
		for _, p := range []string{
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Chromium.app/Contents/MacOS/Chromium",
			"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
		} {
			if _, err := os.Stat(p); err == nil {
				return p
			}
		}
	case "windows":
		for _, p := range []string{
			`C:\Program Files\Google\Chrome\Application\chrome.exe`,
			`C:\Program Files (x86)\Google\Chrome\Application\chrome.exe`,
			`C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe`,
		} {
			if _, err := os.Stat(p); err == nil {
				return p
			}
		}
	}
	return ""
}

func diagramCacheRoot() string {
	if dir := strings.TrimSpace(os.Getenv("MD2X_CACHE_DIR")); dir != "" {
		return filepath.Join(dir, "diagrams")
	}
	if base, err := os.UserCacheDir(); err == nil {
		return filepath.Join(base, "md2x", "diagrams")
	}
	return filepath.Join(os.TempDir(), "md2x", "diagrams")
}

func writeIfMissing(path, content string) error {
	if info, err := os.Stat(path); err == nil && info.Size() == int64(len(content)) {
		return nil
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(content), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func diagramCachePath(prefix, theme, source string) string {
	sum := sha256.Sum256([]byte(prefix + "|" + theme + "|" + source))
	return filepath.Join(diagramCacheRoot(), hex.EncodeToString(sum[:12])+".svg")
}

func readDiagramCache(prefix, theme, source string) string {
	data, err := os.ReadFile(diagramCachePath(prefix, theme, source))
	if err != nil || !strings.Contains(string(data), "<svg") {
		return ""
	}
	return string(data)
}

func writeDiagramCache(prefix, theme, source, svg string) {
	path := diagramCachePath(prefix, theme, source)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(svg), 0o644); err == nil {
		_ = os.Rename(tmp, path)
	}
}

func renderD2Cached(d2Bin, src, darkSrc string) (diagramSVG, error) {
	var svg diagramSVG
	key := src + "\x00" + darkSrc
	light := readDiagramCache("d2-light", "v7", key)
	dark := readDiagramCache("d2-dark", "v7", key)
	if light != "" {
		svg.light = light
		svg.dark = dark
		if svg.dark == "" {
			svg.dark = light
		}
		return svg, nil
	}
	var err error
	svg.light, err = runD2(d2Bin, src, 1)
	if err != nil {
		return svg, err
	}
	writeDiagramCache("d2-light", "v7", key, svg.light)
	svg.dark, _ = runD2(d2Bin, darkSrc, 200)
	if svg.dark == "" {
		svg.dark = svg.light
	} else {
		writeDiagramCache("d2-dark", "v7", key, svg.dark)
	}
	return svg, nil
}

// d2ELKPadding is ELK's per-parent padding, with extra room under a subgraph's
// title. D2 draws the container label inside the top padding; the ELK default
// (50px) leaves only ~17px between the label baseline and the first child, so
// an edge that enters a module from above ends right under its title. Keeping
// the other three sides at their default keeps the container width compact.
const d2ELKPadding = "[top=64,left=50,bottom=50,right=50]"

func runD2(d2Bin, src string, theme int) (string, error) {
	dir, err := os.MkdirTemp("", "md2x-d2-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	input := filepath.Join(dir, "diagram.d2")
	output := filepath.Join(dir, "diagram.svg")
	if err := os.WriteFile(input, []byte(src), 0o644); err != nil {
		return "", err
	}
	args := []string{"--theme=" + fmt.Sprint(theme), "--pad=20", "--layout=elk", "--elk-padding=" + d2ELKPadding, input, output}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, d2Bin, args...)
	if out, err := cmd.CombinedOutput(); err != nil {
		// Some D2 builds omit ELK (and its flags); dagre is the default and
		// still works, just with tighter container titles.
		args = []string{"--theme=" + fmt.Sprint(theme), "--pad=20", input, output}
		ctx2, cancel2 := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel2()
		cmd = exec.CommandContext(ctx2, d2Bin, args...)
		if out2, err2 := cmd.CombinedOutput(); err2 != nil {
			return "", fmt.Errorf("d2: %v: %s", err, strings.TrimSpace(string(out2)))
		} else {
			_ = out
		}
	}
	svg, err := os.ReadFile(output)
	if err != nil {
		return "", err
	}
	text := string(svg)
	if !strings.Contains(text, "<svg") {
		return "", fmt.Errorf("d2 produced no SVG")
	}
	return spaceD2ModuleTitles(nudgeD2EdgeLabels(normalizeD2SVG(text))), nil
}

var (
	d2XMLDeclRE = regexp.MustCompile(`(?s)^\s*<\?xml[^>]*\?>\s*`)
	d2ViewBoxRE = regexp.MustCompile(`viewBox="([-0-9.]+) ([-0-9.]+) ([-0-9.]+) ([-0-9.]+)"`)
)

// normalizeD2SVG drops the XML declaration (invalid inside an HTML body) and
// records the SVG's natural pixel size. The page scales the diagram down to
// the content column and lets readers zoom back in, so the explicit size is
// kept as the reference for the zoom controls rather than a scroll width.
func normalizeD2SVG(svg string) string {
	svg = d2XMLDeclRE.ReplaceAllString(svg, "")
	i := strings.Index(svg, "<svg")
	if i < 0 {
		return svg
	}
	end := strings.Index(svg[i:], ">")
	if end < 0 {
		return svg
	}
	root := svg[i : i+end]
	if strings.Contains(root, " width=") {
		return svg
	}
	m := d2ViewBoxRE.FindStringSubmatch(root)
	if m == nil {
		return svg
	}
	return svg[:i+4] + ` width="` + m[3] + `" height="` + m[4] + `"` + svg[i+4:]
}

// bakeMermaidBatch renders a batch of Mermaid sources through headless Chrome.
// Results are keyed by their position in sources.
func bakeMermaidBatch(chromeBin string, sources []string) (map[int]diagramSVG, error) {
	out := map[int]diagramSVG{}
	var misses []string
	var missIdx []int
	for i, src := range sources {
		light := readDiagramCache("mermaid-light", "v4", src)
		dark := readDiagramCache("mermaid-dark", "v4", src)
		if light != "" {
			if dark == "" {
				dark = light
			}
			out[i] = diagramSVG{light: light, dark: dark}
			continue
		}
		misses = append(misses, src)
		missIdx = append(missIdx, i)
	}
	if len(misses) == 0 {
		return out, nil
	}
	results, err := runChromeBake(chromeBin, misses)
	if err != nil {
		return out, err
	}
	for k, res := range results {
		if res.light == "" {
			continue
		}
		if res.dark == "" {
			res.dark = res.light
		}
		idx := missIdx[k]
		out[idx] = res
		writeDiagramCache("mermaid-light", "v4", misses[k], res.light)
		writeDiagramCache("mermaid-dark", "v4", misses[k], res.dark)
	}
	return out, nil
}

type chromeDiagramResult struct {
	I     int    `json:"i"`
	Light string `json:"light"`
	Dark  string `json:"dark"`
}

func runChromeBake(chromeBin string, sources []string) (map[int]diagramSVG, error) {
	runtimeDir := filepath.Join(diagramCacheRoot(), "runtime")
	if err := os.MkdirAll(runtimeDir, 0o755); err != nil {
		return nil, err
	}
	mermaidJS, elkJS, err := mermaidJS("elk")
	if err != nil {
		return nil, err
	}
	if err := writeIfMissing(filepath.Join(runtimeDir, "mermaid.min.js"), mermaidJS); err != nil {
		return nil, err
	}
	if elkJS != "" {
		_ = writeIfMissing(filepath.Join(runtimeDir, "mermaid-layout-elk.min.js"), elkJS)
	}
	harnessPath := filepath.Join(runtimeDir, "harness.html")
	harness, err := buildChromeHarness(sources)
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(harnessPath, []byte(harness), 0o644); err != nil {
		return nil, err
	}
	fileURL := (&url.URL{Scheme: "file", Path: harnessPath}).String()
	budget := "20000"
	for attempt := 0; attempt < 2; attempt++ {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		cmd := exec.CommandContext(ctx, chromeBin,
			"--headless=new", "--no-sandbox", "--disable-gpu", "--disable-dev-shm-usage",
			"--hide-scrollbars", "--virtual-time-budget="+budget, "--dump-dom", fileURL)
		output, err := cmd.Output()
		cancel()
		if err != nil {
			return nil, fmt.Errorf("chrome: %w", err)
		}
		dom := string(output)
		results, parseErr := parseChromeResults(dom)
		if parseErr == nil {
			return results, nil
		}
		if !strings.Contains(dom, `data-status="done"`) && attempt == 0 {
			budget = "40000"
			continue
		}
		return nil, parseErr
	}
	return nil, fmt.Errorf("chrome render did not finish")
}

func buildChromeHarness(sources []string) (string, error) {
	items, err := json.Marshal(sources)
	if err != nil {
		return "", err
	}
	light, _ := json.Marshal(mermaidTheme(true))
	dark, _ := json.Marshal(mermaidTheme(false))
	return `<!DOCTYPE html>
<html lang="zh-CN"><head><meta charset="utf-8">
<script src="mermaid.min.js"></script>
<script src="mermaid-layout-elk.min.js"></script>
</head><body>
<script>
const diagrams = ` + string(items) + `;
const lightVars = ` + string(light) + `;
const darkVars = ` + string(dark) + `;

async function renderSet(theme, vars, suffix) {
  const out = {};
  mermaid.initialize({
    startOnLoad: false,
    securityLevel: 'loose',
    theme: 'base',
    themeVariables: vars,
    layout: window.__md2xElkReady ? 'elk' : 'dagre',
    flowchart: { htmlLabels: true, curve: 'basis', useMaxWidth: false },
    sequence: { useMaxWidth: false },
  });
  for (let i = 0; i < diagrams.length; i++) {
    try {
      const { svg } = await mermaid.render('mmd-' + i + '-' + suffix, diagrams[i]);
      out[i] = svg;
    } catch (e) {
      out[i] = '';
    }
  }
  return out;
}

(async () => {
  const light = await renderSet('default', lightVars, 'light');
  const dark = await renderSet('dark', darkVars, 'dark');
  const results = diagrams.map((_, i) => ({ i: i, light: light[i] || '', dark: dark[i] || '' }));
  const s = document.createElement('script');
  s.id = '__mermaid_data';
  s.type = 'application/json';
  s.textContent = JSON.stringify(results);
  document.body.appendChild(s);
  document.body.setAttribute('data-status', 'done');
})();
</script>
</body></html>`, nil
}

func mermaidTheme(light bool) map[string]string {
	if light {
		return map[string]string{
			"fontFamily":          `"PingFang SC","Hiragino Sans GB","Source Han Sans SC","Microsoft YaHei",sans-serif`,
			"fontSize":            "14px",
			"primaryColor":        "#E7E9DF",
			"primaryTextColor":    "#1B201B",
			"primaryBorderColor":  "#2E4A3C",
			"secondaryColor":      "#F5F6F1",
			"tertiaryColor":       "#FFFFFF",
			"lineColor":           "#59624F",
			"textColor":           "#1B201B",
			"mainBkg":             "#E7E9DF",
			"nodeBorder":          "#2E4A3C",
			"clusterBkg":          "#F0F1EA",
			"clusterBorder":       "#CBD0C3",
			"edgeLabelBackground": "#F5F6F1",
			"actorBkg":            "#E7E9DF",
			"actorBorder":         "#2E4A3C",
			"signalColor":         "#1B201B",
			"signalTextColor":     "#1B201B",
			"labelBoxBkgColor":    "#E7E9DF",
			"labelBoxBorderColor": "#2E4A3C",
			"noteBkgColor":        "#F0F1EA",
			"noteBorderColor":     "#CBD0C3",
		}
	}
	return map[string]string{
		"fontFamily":          `"PingFang SC","Hiragino Sans GB","Source Han Sans SC","Microsoft YaHei",sans-serif`,
		"fontSize":            "14px",
		"primaryColor":        "#26312A",
		"primaryTextColor":    "#E3E7DC",
		"primaryBorderColor":  "#9FBFAA",
		"secondaryColor":      "#141814",
		"tertiaryColor":       "#1B201A",
		"lineColor":           "#98A291",
		"textColor":           "#E3E7DC",
		"mainBkg":             "#26312A",
		"nodeBorder":          "#9FBFAA",
		"clusterBkg":          "#1B201A",
		"clusterBorder":       "#303A30",
		"edgeLabelBackground": "#141814",
		"actorBkg":            "#26312A",
		"actorBorder":         "#9FBFAA",
		"signalColor":         "#E3E7DC",
		"signalTextColor":     "#E3E7DC",
		"labelBoxBkgColor":    "#26312A",
		"labelBoxBorderColor": "#9FBFAA",
		"noteBkgColor":        "#1B201A",
		"noteBorderColor":     "#303A30",
	}
}

var chromeDataRE = regexp.MustCompile(`(?s)<script id="__mermaid_data"[^>]*>(.*?)</script>`)

func parseChromeResults(dom string) (map[int]diagramSVG, error) {
	m := chromeDataRE.FindStringSubmatch(dom)
	if m == nil {
		return nil, fmt.Errorf("chrome output has no diagram data")
	}
	var raw []chromeDiagramResult
	if err := json.Unmarshal([]byte(m[1]), &raw); err != nil {
		return nil, fmt.Errorf("parse chrome diagrams: %w", err)
	}
	out := make(map[int]diagramSVG, len(raw))
	for _, r := range raw {
		if strings.Contains(r.Light, "<svg") {
			out[r.I] = diagramSVG{light: r.Light, dark: r.Dark}
		}
	}
	return out, nil
}
