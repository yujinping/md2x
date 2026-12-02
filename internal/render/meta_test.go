package render

import (
	"encoding/json"
	"strings"
	"testing"

	md2x "github.com/yujinping/md2x"
)

func TestExcerptStripsMarkup(t *testing.T) {
	body := `<style>.a{color:red}</style>
<h2 id="x">标题</h2><p>第一段 <code>md2x</code> &amp; 文字。</p><script>var a = 1;</script><p>第二段。</p>`
	got := excerpt(body, metaDescRunes)
	want := "标题 第一段 md2x & 文字。第二段。"
	if got != want {
		t.Fatalf("excerpt = %q, want %q", got, want)
	}
}

func TestExcerptTruncatesAtRuneBoundary(t *testing.T) {
	body := "<p>" + strings.Repeat("文档", 200) + "</p>"
	got := excerpt(body, 20)
	runes := []rune(got)
	if !strings.HasSuffix(got, "…") {
		t.Fatalf("expected ellipsis, got %q", got)
	}
	if len(runes) != 21 { // 20 runes + the ellipsis
		t.Fatalf("excerpt length = %d runes, want 21: %q", len(runes), got)
	}
}

func TestExcerptCutsOnTagBoundary(t *testing.T) {
	// A body far longer than the scan window must not leak a half-written tag
	// into the description.
	body := "<p>开头。</p>" + strings.Repeat(`<p class="x">正文段落内容。</p>`, 400)
	got := excerpt(body, metaDescRunes)
	if strings.Contains(got, "class=") || strings.Contains(got, "<") {
		t.Fatalf("excerpt leaked markup: %q", got)
	}
}

func TestExcerptDropsBundleCallNumber(t *testing.T) {
	got := excerpt(`<div class="folio">README.md</div><h1>md2x</h1><p>正文。</p>`, metaDescRunes)
	if strings.HasPrefix(got, "README.md") {
		t.Fatalf("call number leaked into description: %q", got)
	}
	if !strings.Contains(got, "md2x") || !strings.Contains(got, "正文。") {
		t.Fatalf("description lost prose: %q", got)
	}
}

func TestExcerptKeepsChineseProseTight(t *testing.T) {
	got := excerpt(`<p>渲染成<strong>自包含</strong>单<code>文件</code></p>`, metaDescRunes)
	if got != "渲染成自包含单文件" {
		t.Fatalf("inline tags left spacing behind: %q", got)
	}
}

func TestInjectHeadMeta(t *testing.T) {
	doc := "<html><head><title>T</title></head><body></body></html>"
	got := InjectHeadMeta(doc, "标题 \"引号\"", "描述 & 内容")
	for _, want := range []string{
		`<meta name="generator" content="md2x v` + md2x.Version + `">`,
		`<meta name="description" content="描述 &amp; 内容">`,
		`<meta name="keywords" content="md2x, Markdown, DBML, 自包含 HTML">`,
		`<link rel="help" href="https://github.com/yujinping/md2x" title="md2x 文档与源码">`,
		`<meta property="og:title" content="标题 &#34;引号&#34;">`,
		`<meta property="og:description" content="描述 &amp; 内容">`,
		`<meta property="og:site_name" content="md2x">`,
		`<meta property="og:type" content="article">`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in\n%s", want, got)
		}
	}
	if strings.Count(got, "</head>") != 1 {
		t.Errorf("head tag duplicated: %s", got)
	}
	// The block must sit inside the head, not after it.
	if strings.Index(got, `name="generator"`) > strings.Index(got, "</head>") {
		t.Error("meta block injected after </head>")
	}
}

func TestInjectHeadMetaKeepsTemplateTags(t *testing.T) {
	doc := `<html><head><meta name="description" content="自带描述"></head><body></body></html>`
	got := InjectHeadMeta(doc, "T", "渲染出来的描述")
	if strings.Count(got, `name="description"`) != 1 {
		t.Errorf("duplicate description: %s", got)
	}
	if !strings.Contains(got, "自带描述") {
		t.Error("template description was overwritten")
	}
	if !strings.Contains(got, `name="generator"`) {
		t.Error("generator missing")
	}
}

func TestInjectHeadMetaWithoutHead(t *testing.T) {
	doc := "<div>没有 head 的模版</div>"
	if got := InjectHeadMeta(doc, "T", "D"); got != doc {
		t.Fatalf("doc changed without a head: %q", got)
	}
}

func TestRenderedPageHasMeta(t *testing.T) {
	res, err := MarkdownFile("testdata/a.md", Options{Theme: "light", Diagram: "mermaid"})
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	page := string(res.HTML)
	head := page[:strings.Index(page, "</head>")]
	for _, want := range []string{
		`<meta name="generator" content="md2x v`,
		`<meta name="description" content="`,
		`<link rel="help" href="https://github.com/yujinping/md2x"`,
		`<meta property="og:title"`,
	} {
		if !strings.Contains(head, want) {
			t.Errorf("head missing %s", want)
		}
	}
	if strings.Contains(head, `content="`+fallbackDescription+`"`) {
		t.Error("description fell back although the document has prose")
	}
}
func TestExcerptClosesCJKGap(t *testing.T) {
	got := excerpt(`<p>第一段。</p><p>第二段，接上</p>`, metaDescRunes)
	if got != "第一段。第二段，接上" {
		t.Fatalf("paragraph gap left behind: %q", got)
	}
}

func TestStructuredDataGraph(t *testing.T) {
	doc := "<html><head></head><body></body></html>"
	got := InjectHeadMeta(doc, "架构说明", "一段描述")
	const open = `<script type="application/ld+json">`
	i := strings.Index(got, open)
	if i < 0 {
		t.Fatalf("no JSON-LD block in\n%s", got)
	}
	raw := got[i+len(open):]
	raw = raw[:strings.Index(raw, "</script>")]

	var graph struct {
		Context string           `json:"@context"`
		Graph   []map[string]any `json:"@graph"`
	}
	if err := json.Unmarshal([]byte(raw), &graph); err != nil {
		t.Fatalf("invalid JSON-LD: %v\n%s", err, raw)
	}
	if graph.Context != "https://schema.org" || len(graph.Graph) != 2 {
		t.Fatalf("unexpected graph: %s", raw)
	}
	article, app := graph.Graph[0], graph.Graph[1]
	if article["@type"] != "TechArticle" || article["headline"] != "架构说明" {
		t.Errorf("article node wrong: %v", article)
	}
	if producer, _ := article["producer"].(map[string]any); producer["@id"] != app["@id"] {
		t.Errorf("article not linked to the app node: %v", article["producer"])
	}
	if app["@type"] != "SoftwareApplication" || app["name"] != "md2x" {
		t.Errorf("app node wrong: %v", app)
	}
	if app["softwareVersion"] != md2x.Version || app["url"] != projectURL || app["codeRepository"] != projectURL {
		t.Errorf("app identity wrong: %v", app)
	}
}

func TestStructuredDataCannotEscapeScript(t *testing.T) {
	got := InjectHeadMeta("<html><head></head><body></body></html>", `标题</script><b>x`, "描述")
	if strings.Contains(got, "</script><b>x") {
		t.Fatalf("title broke out of the JSON-LD block:\n%s", got)
	}
}

func TestStructuredDataSkippedWhenPresent(t *testing.T) {
	doc := `<html><head><script type="application/ld+json">{"@type":"Thing"}</script></head><body></body></html>`
	if got := InjectHeadMeta(doc, "T", "D"); strings.Count(got, "application/ld+json") != 1 {
		t.Fatalf("duplicate JSON-LD: %s", got)
	}
}
