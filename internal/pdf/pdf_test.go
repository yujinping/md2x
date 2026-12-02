package pdf

import (
	"bytes"
	"context"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
)

func TestParsePaper(t *testing.T) {
	cases := []struct {
		name      string
		landscape bool
		want      string
	}{
		{"", false, "210mm 297mm"},
		{"auto", false, "210mm 297mm"},
		{"A4", false, "210mm 297mm"},
		{"a4", true, "297mm 210mm"},
		{"Letter", false, "215.9mm 279.4mm"},
		{"210x297", false, "210mm 297mm"},
		{"100x200", true, "200mm 100mm"},
	}
	for _, tc := range cases {
		got, err := ParsePaper(tc.name, tc.landscape)
		if err != nil {
			t.Fatalf("ParsePaper(%q): %v", tc.name, err)
		}
		if got.CSS() != tc.want {
			t.Fatalf("ParsePaper(%q, %v) = %s, want %s", tc.name, tc.landscape, got.CSS(), tc.want)
		}
	}
	for _, bad := range []string{"A9", "0x0", "wide", "10x", "210x2000"} {
		if _, err := ParsePaper(bad, false); err == nil {
			t.Fatalf("ParsePaper(%q) should fail", bad)
		}
	}
}

func TestFindBrowserExplicit(t *testing.T) {
	if _, err := FindBrowser(filepath.Join(t.TempDir(), "nope")); err == nil {
		t.Fatal("missing explicit browser should fail")
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	got, err := FindBrowser(self)
	if err != nil {
		t.Fatalf("explicit browser: %v", err)
	}
	if got != self {
		t.Fatalf("FindBrowser = %q, want %q", got, self)
	}
}

func TestCountPages(t *testing.T) {
	data := []byte("<< /Type /Pages /Count 2 /Kids [3 0 R] >> 1 0 obj\n<< /Type /Page >> endobj\n3 0 obj\n<< /Type /Page >> endobj")
	if got := countPages(data); got != 2 {
		t.Fatalf("countPages = %d, want 2", got)
	}
}

func TestWithPageCSS(t *testing.T) {
	size, err := ParsePaper("A4", false)
	if err != nil {
		t.Fatal(err)
	}
	html := []byte("<html><head><title>x</title></head><body>hi</body></html>")
	out := string(withPageCSS(html, size))
	if !strings.Contains(out, "@page{size:210mm 297mm;margin:16mm 16mm}") {
		t.Fatalf("page rule missing: %s", out)
	}
	if strings.Index(out, "@page") > strings.Index(out, "</head>") {
		t.Fatal("page rule must sit inside <head>")
	}
}

func TestHeadingTexts(t *testing.T) {
	doc := []byte(`<h1 id="a">Title &amp; More</h1><h2 id="b">5.  构建与测试</h2><h2 id="c">5. 构建与测试</h2><h3><code>x</code></h3>`)
	got := HeadingTexts(doc)
	want := []string{"Title & More", "5. 构建与测试", "x"}
	if len(got) != len(want) {
		t.Fatalf("HeadingTexts = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("HeadingTexts[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func utf16Hex(text string) string {
	var buf bytes.Buffer
	buf.Write([]byte{0xFE, 0xFF})
	for _, unit := range utf16.Encode([]rune(text)) {
		buf.WriteByte(byte(unit >> 8))
		buf.WriteByte(byte(unit))
	}
	return hex.EncodeToString(buf.Bytes())
}

func TestRepairOutlineTitles(t *testing.T) {
	doubled := utf16Hex("5. 构建与测试5. 构建与测试")
	clean := utf16Hex("7. 验收清单")
	pdf := []byte("%PDF-1.4\n1 0 obj\n<< /Title <" + doubled + "> >>\nendobj\n2 0 obj\n<< /Title <" + clean + "> >>\nendobj\n" +
		"3 0 obj\n<< /Title (previewpreview) >>\nendobj\n4 0 obj\n<< /Title (unknownunknown) >>\nendobj\n%%EOF")
	before := len(pdf)

	out, repaired := RepairOutlineTitles(pdf, []string{"5. 构建与测试", "7. 验收清单", "preview"})
	if repaired != 2 {
		t.Fatalf("repaired = %d, want 2", repaired)
	}
	if len(out) != before {
		t.Fatalf("length changed: %d -> %d (byte offsets would break)", before, len(out))
	}
	titles := OutlineTitles(out)
	want := []string{"5. 构建与测试", "7. 验收清单", "preview", "unknownunknown"}
	if len(titles) != len(want) {
		t.Fatalf("titles = %v", titles)
	}
	for i := range want {
		if titles[i] != want[i] {
			t.Fatalf("titles[%d] = %q, want %q", i, titles[i], want[i])
		}
	}
}

func TestConvertWithoutBrowser(t *testing.T) {
	t.Setenv(EnvBrowser, filepath.Join(t.TempDir(), "definitely-missing"))
	_, err := Convert(context.Background(), []byte("<html><body><h1>x</h1></body></html>"), Options{Outline: true})
	if err == nil || !strings.Contains(err.Error(), "browser") {
		t.Fatalf("Convert error = %v, want a browser error", err)
	}
}

// TestConvert prints a tiny document with the locally installed browser. It is
// skipped when no Chromium build is available.
func TestConvert(t *testing.T) {
	browser, err := FindBrowser("")
	if err != nil {
		t.Skipf("no Chromium browser: %v", err)
	}
	html := []byte(`<!doctype html><html><head><meta charset="utf-8"></head><body>
<h1>导出验收 🚀</h1>
<p>中文正文。</p>
<h2>第一章 环境准备</h2><p>内容</p>
<h2>第二章 验收</h2><p>内容</p>
</body></html>`)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	res, err := Convert(ctx, html, Options{Browser: browser, Paper: "A4", Outline: true, Tagged: true})
	if err != nil {
		t.Fatalf("Convert: %v", err)
	}
	if !bytes.HasPrefix(res.Bytes, []byte("%PDF-")) {
		t.Fatalf("not a PDF: %q", res.Bytes[:min(8, len(res.Bytes))])
	}
	if res.Pages != 1 {
		t.Fatalf("pages = %d, want 1", res.Pages)
	}
	if !res.Outline || !bytes.Contains(res.Bytes, []byte("/Outlines")) {
		t.Fatal("document outline missing")
	}
	if !res.Tagged || !bytes.Contains(res.Bytes, []byte("/StructTreeRoot")) {
		t.Fatal("tagged PDF structure missing")
	}
	titles := OutlineTitles(res.Bytes)
	if len(titles) < 3 {
		t.Fatalf("outline titles = %v", titles)
	}
	for _, want := range []string{"导出验收 🚀", "第一章 环境准备", "第二章 验收"} {
		if !contains(titles, want) {
			t.Fatalf("outline %v missing %q", titles, want)
		}
	}
	if res.Paper.WidthMM != 210 {
		t.Fatalf("paper = %+v", res.Paper)
	}
}

func contains(list []string, want string) bool {
	for _, item := range list {
		if strings.TrimSpace(item) == want {
			return true
		}
	}
	return false
}

func TestBrowserIsExecutable(t *testing.T) {
	browser, err := FindBrowser("")
	if err != nil {
		t.Skipf("no Chromium browser: %v", err)
	}
	info, err := os.Stat(browser)
	if err != nil || info.Mode()&0o111 == 0 {
		t.Fatalf("%s is not executable: %v", browser, err)
	}
	if _, err := exec.LookPath(browser); err != nil {
		t.Logf("browser resolved outside PATH: %v", err)
	}
}
