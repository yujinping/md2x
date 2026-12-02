package pdf

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Options controls one HTML-to-PDF conversion.
type Options struct {
	// Browser is an explicit executable path; empty triggers discovery.
	Browser string
	// Paper is a name (A4, Letter, …) or "210x297"; empty means A4.
	Paper string
	// Landscape rotates the page.
	Landscape bool
	// Outline embeds the heading tree as PDF bookmarks.
	Outline bool
	// Tagged embeds the accessibility structure tree.
	Tagged bool
	// Timeout bounds the whole conversion; zero means DefaultTimeout.
	Timeout time.Duration
}

// DefaultTimeout bounds browser start-up, rendering and printing.
const DefaultTimeout = 90 * time.Second

// Result is the finished PDF plus what had to be discovered on the way.
type Result struct {
	Bytes    []byte
	Pages    int
	Browser  string
	Paper    Size
	Outline  bool
	Tagged   bool
	Duration time.Duration
	Warnings []string
}

// Convert prints html to a PDF with the first Chromium-based browser found.
func Convert(ctx context.Context, html []byte, opts Options) (*Result, error) {
	started := time.Now()
	browser, err := FindBrowser(opts.Browser)
	if err != nil {
		return nil, err
	}
	size, err := ParsePaper(opts.Paper, opts.Landscape)
	if err != nil {
		return nil, err
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	work, err := os.MkdirTemp("", "md2x-pdf-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(work)

	htmlPath := filepath.Join(work, "document.html")
	if err := os.WriteFile(htmlPath, withPageCSS(html, size), 0o644); err != nil {
		return nil, err
	}

	session, err := startBrowser(ctx, browser, filepath.Join(work, "profile"))
	if err != nil {
		return nil, err
	}
	defer session.close()

	targetURL := fileURL(htmlPath)
	if err := session.load(ctx, targetURL); err != nil {
		return nil, err
	}
	warnings := session.waitReady(ctx)

	data, err := session.print(ctx, printParams(size, opts))
	if err != nil {
		return nil, err
	}
	if opts.Outline {
		data, _ = RepairOutlineTitles(data, HeadingTexts(html))
	}

	res := &Result{
		Bytes:    data,
		Pages:    countPages(data),
		Browser:  browser,
		Paper:    size,
		Outline:  opts.Outline && bytes.Contains(data, []byte("/Outlines")),
		Tagged:   opts.Tagged && bytes.Contains(data, []byte("/StructTreeRoot")),
		Duration: time.Since(started),
		Warnings: warnings,
	}
	if opts.Outline && !res.Outline {
		res.Warnings = append(res.Warnings, "the browser did not embed a document outline; Chrome 126+ (or an equivalent Chromium) is required")
	}
	if opts.Tagged && !res.Tagged {
		res.Warnings = append(res.Warnings, "the browser did not tag the PDF for accessibility")
	}
	return res, nil
}

func printParams(size Size, opts Options) map[string]any {
	width, height := size.Inches()
	return map[string]any{
		"printBackground":         true,
		"preferCSSPageSize":       true,
		"generateDocumentOutline": opts.Outline,
		"generateTaggedPDF":       opts.Tagged,
		"paperWidth":              width,
		"paperHeight":             height,
		"marginTop":               0,
		"marginBottom":            0,
		"marginLeft":              0,
		"marginRight":             0,
		"displayHeaderFooter":     false,
		"transferMode":            "ReturnAsBase64",
	}
}

// withPageCSS pins the paper size and margins. The rule is appended last so it
// wins over a template's own @page without touching the shipped HTML.
func withPageCSS(html []byte, size Size) []byte {
	rule := fmt.Sprintf(`<style id="md2x-pdf-page">@page{size:%s;margin:%dmm %dmm}</style>`, size.CSS(), MarginMM, MarginMM)
	lower := bytes.ToLower(html)
	if idx := bytes.Index(lower, []byte("</head>")); idx >= 0 {
		out := make([]byte, 0, len(html)+len(rule))
		out = append(out, html[:idx]...)
		out = append(out, rule...)
		out = append(out, html[idx:]...)
		return out
	}
	return append(append([]byte{}, html...), []byte(rule)...)
}

func fileURL(path string) string {
	slash := filepath.ToSlash(path)
	if !strings.HasPrefix(slash, "/") {
		slash = "/" + slash
	}
	escaped := strings.NewReplacer(
		"%", "%25",
		" ", "%20",
		"#", "%23",
		"?", "%3F",
		"\"", "%22",
		"<", "%3C",
		">", "%3E",
	).Replace(slash)
	return "file://" + escaped
}

var pageObjectRE = regexp.MustCompile(`/Type\s*/Page\b`)

// countPages counts page objects in the generated PDF. Chrome writes page
// dictionaries uncompressed, so a scan is enough and avoids a PDF dependency.
func countPages(data []byte) int {
	return len(pageObjectRE.FindAll(data, -1))
}

// browserSession owns one headless browser process and its DevTools pipe.
type browserSession struct {
	cmd      *exec.Cmd
	conn     *cdpConn
	targetID string
	session  string
	stderr   *lockedBuffer
}

func startBrowser(ctx context.Context, browser, profile string) (*browserSession, error) {
	if err := os.MkdirAll(profile, 0o755); err != nil {
		return nil, err
	}
	args := []string{
		"--headless=new",
		"--disable-gpu",
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-extensions",
		"--disable-sync",
		"--disable-background-networking",
		"--mute-audio",
		"--hide-scrollbars",
		"--user-data-dir=" + profile,
		"--remote-debugging-pipe",
		"about:blank",
	}
	args = append(args, platformFlags()...)

	toBrowserR, toBrowserW, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	fromBrowserR, fromBrowserW, err := os.Pipe()
	if err != nil {
		toBrowserR.Close()
		toBrowserW.Close()
		return nil, err
	}

	stderr := &lockedBuffer{limit: 8 << 10}
	cmd := exec.CommandContext(ctx, browser, args...)
	cmd.ExtraFiles = []*os.File{toBrowserR, fromBrowserW}
	cmd.Stdout = nil
	cmd.Stderr = stderr
	cmd.WaitDelay = 5 * time.Second
	if err := cmd.Start(); err != nil {
		toBrowserR.Close()
		toBrowserW.Close()
		fromBrowserR.Close()
		fromBrowserW.Close()
		return nil, fmt.Errorf("start %s: %w", filepath.Base(browser), err)
	}
	// The child owns these ends now.
	toBrowserR.Close()
	fromBrowserW.Close()

	s := &browserSession{cmd: cmd, conn: newCDP(fromBrowserR, toBrowserW), stderr: stderr}

	var target struct {
		TargetID string `json:"targetId"`
	}
	if err := s.conn.call(ctx, "", "Target.createTarget", map[string]any{"url": "about:blank"}, &target); err != nil {
		s.close()
		return nil, fmt.Errorf("open browser tab: %w%s", err, stderr.suffix())
	}
	var attached struct {
		SessionID string `json:"sessionId"`
	}
	if err := s.conn.call(ctx, "", "Target.attachToTarget", map[string]any{"targetId": target.TargetID, "flatten": true}, &attached); err != nil {
		s.close()
		return nil, fmt.Errorf("attach to browser tab: %w%s", err, stderr.suffix())
	}
	s.targetID = target.TargetID
	s.session = attached.SessionID
	return s, nil
}

func (s *browserSession) load(ctx context.Context, url string) error {
	if err := s.conn.call(ctx, s.session, "Page.enable", nil, nil); err != nil {
		return fmt.Errorf("enable page domain: %w%s", err, s.stderr.suffix())
	}
	if err := s.conn.call(ctx, s.session, "Emulation.setEmulatedMedia", map[string]any{"media": "print"}, nil); err != nil {
		return fmt.Errorf("emulate print media: %w", err)
	}
	if err := s.conn.call(ctx, s.session, "Page.navigate", map[string]any{"url": url}, nil); err != nil {
		return fmt.Errorf("open %s: %w%s", url, err, s.stderr.suffix())
	}
	return nil
}

// readyExpression is true once the document has loaded, fonts and images have
// settled, and every Mermaid diagram has been replaced by its SVG.
const readyExpression = `(() => {
  if (document.readyState !== 'complete') return false;
  if (document.fonts && document.fonts.status === 'loading') return false;
  const images = document.images || [];
  for (let i = 0; i < images.length; i++) { if (!images[i].complete) return false; }
  const diagrams = Array.from(document.querySelectorAll('.mermaid'));
  return diagrams.every(n => n.querySelector('svg') || n.getAttribute('data-processed') === 'true');
})()`

func (s *browserSession) waitReady(ctx context.Context) []string {
	ticker := time.NewTicker(120 * time.Millisecond)
	defer ticker.Stop()
	for {
		var reply struct {
			Result struct {
				Value bool `json:"value"`
			} `json:"result"`
		}
		err := s.conn.call(ctx, s.session, "Runtime.evaluate", map[string]any{
			"expression":    readyExpression,
			"returnByValue": true,
			"awaitPromise":  false,
		}, &reply)
		if err == nil && reply.Result.Value {
			return nil
		}
		select {
		case <-ctx.Done():
			return []string{"the page did not finish rendering before the timeout; diagrams or fonts may be missing"}
		case <-ticker.C:
		}
	}
}

func (s *browserSession) print(ctx context.Context, params map[string]any) ([]byte, error) {
	var printed struct {
		Data string `json:"data"`
	}
	if err := s.conn.call(ctx, s.session, "Page.printToPDF", params, &printed); err != nil {
		return nil, fmt.Errorf("print PDF: %w%s", err, s.stderr.suffix())
	}
	data, err := base64.StdEncoding.DecodeString(printed.Data)
	if err != nil {
		return nil, fmt.Errorf("decode PDF: %w", err)
	}
	if len(data) == 0 {
		return nil, fmt.Errorf("the browser returned an empty PDF%s", s.stderr.suffix())
	}
	return data, nil
}

func (s *browserSession) close() {
	if s.conn != nil && s.targetID != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = s.conn.call(ctx, "", "Target.closeTarget", map[string]any{"targetId": s.targetID}, nil)
		cancel()
	}
	if s.cmd != nil && s.cmd.Process != nil {
		_ = s.cmd.Process.Kill()
	}
	if s.cmd != nil {
		_ = s.cmd.Wait()
	}
}

// lockedBuffer keeps the tail of the browser's stderr for error messages.
type lockedBuffer struct {
	mu    sync.Mutex
	data  []byte
	limit int
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.data = append(b.data, p...)
	if len(b.data) > b.limit {
		b.data = b.data[len(b.data)-b.limit:]
	}
	return len(p), nil
}

func (b *lockedBuffer) suffix() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	text := strings.TrimSpace(string(b.data))
	if text == "" {
		return ""
	}
	// Keep the last few lines: Chrome is noisy during start-up.
	lines := strings.Split(text, "\n")
	if len(lines) > 6 {
		lines = lines[len(lines)-6:]
	}
	return "\n  browser stderr: " + strings.Join(lines, "\n  ")
}
