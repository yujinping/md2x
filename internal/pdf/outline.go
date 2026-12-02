package pdf

import (
	"bytes"
	"encoding/hex"
	"html"
	"regexp"
	"strings"
	"unicode/utf16"
)

// Chromium builds the PDF outline from the page's headings, but when a heading
// sits at a pagination seam it occasionally writes the same label twice
// ("5. 构建与测试5. 构建与测试"). The duplicate is in the PDF itself, not in the
// DOM, so it cannot be fixed from CSS. We repair it here: a title that is
// exactly one known heading text repeated twice is rewritten to a single copy,
// padded with spaces so every byte offset in the file stays valid.

var (
	headingTextRE = regexp.MustCompile(`(?s)<h([1-6])[^>]*>(.*?)</h[1-6]>`)
	tagStripRE    = regexp.MustCompile(`<[^>]*>`)
	pdfTitleRE    = regexp.MustCompile(`/Title\s*(<[0-9A-Fa-f\s]*>|\((?:[^()\\]|\\.)*\))`)
)

// HeadingTexts returns the visible text of every heading in the document, with
// whitespace collapsed the way the outline shows it.
func HeadingTexts(document []byte) []string {
	seen := make(map[string]bool)
	var texts []string
	for _, match := range headingTextRE.FindAllSubmatch(document, -1) {
		text := strings.TrimSpace(html.UnescapeString(tagStripRE.ReplaceAllString(string(match[2]), "")))
		text = strings.Join(strings.Fields(text), " ")
		if text == "" || seen[text] {
			continue
		}
		seen[text] = true
		texts = append(texts, text)
	}
	return texts
}

// RepairOutlineTitles removes doubled outline labels and reports how many were
// fixed.
func RepairOutlineTitles(data []byte, headings []string) ([]byte, int) {
	if len(headings) == 0 {
		return data, 0
	}
	known := make(map[string]bool, len(headings))
	for _, text := range headings {
		known[text] = true
	}

	repaired := 0
	out := pdfTitleRE.ReplaceAllFunc(data, func(match []byte) []byte {
		open := bytes.IndexByte(match, '<')
		isHex := open >= 0
		if !isHex {
			open = bytes.IndexByte(match, '(')
		}
		if open < 0 {
			return match
		}
		body := match[open+1 : len(match)-1]
		text, ok := decodePDFText(body, isHex)
		if !ok {
			return match
		}
		half, ok := doubledHalf(text)
		if !ok || !known[half] {
			return match
		}
		encoded, ok := encodePDFText(half, body, isHex)
		if !ok || len(encoded) != len(body) {
			return match
		}
		repaired++
		out := append([]byte{}, match[:open+1]...)
		out = append(out, encoded...)
		out = append(out, match[len(match)-1])
		return out
	})
	if repaired == 0 {
		return data, 0
	}
	return out, repaired
}

// doubledHalf returns s when text is exactly s+s.
func doubledHalf(text string) (string, bool) {
	runes := []rune(text)
	if len(runes) < 4 || len(runes)%2 != 0 {
		return "", false
	}
	half := string(runes[:len(runes)/2])
	if half != string(runes[len(runes)/2:]) {
		return "", false
	}
	return half, true
}

func decodePDFText(body []byte, isHex bool) (string, bool) {
	if !isHex {
		if bytes.ContainsAny(body, `\()`) {
			return "", false
		}
		return string(body), true
	}
	clean := bytes.Map(func(r rune) rune {
		if r == ' ' || r == '\n' || r == '\r' || r == '\t' {
			return -1
		}
		return r
	}, body)
	raw, err := hex.DecodeString(string(clean))
	if err != nil || len(raw) < 2 {
		return "", false
	}
	if raw[0] == 0xFE && raw[1] == 0xFF {
		raw = raw[2:]
	}
	if len(raw)%2 != 0 {
		return "", false
	}
	units := make([]uint16, 0, len(raw)/2)
	for i := 0; i < len(raw); i += 2 {
		units = append(units, uint16(raw[i])<<8|uint16(raw[i+1]))
	}
	return string(utf16.Decode(units)), true
}

// encodePDFText writes text back in the same representation and length budget
// as the original: trailing spaces keep the byte count identical.
func encodePDFText(text string, original []byte, isHex bool) ([]byte, bool) {
	if !isHex {
		padded := text + strings.Repeat(" ", len(original)-len(text))
		if len(padded) != len(original) {
			return nil, false
		}
		return []byte(padded), true
	}
	units := utf16.Encode([]rune(text))
	var buf bytes.Buffer
	for _, unit := range units {
		buf.WriteByte(byte(unit >> 8))
		buf.WriteByte(byte(unit))
	}
	encoded := hex.EncodeToString(append([]byte{0xFE, 0xFF}, buf.Bytes()...))
	if len(encoded) > len(original) {
		return nil, false
	}
	// Hex strings ignore embedded white space, so the leftover bytes can be
	// filled with spaces without changing the decoded label.
	for len(encoded) < len(original) {
		encoded += " "
	}
	return []byte(encoded), true
}

// OutlineTitles lists the labels the PDF will show in its bookmarks. Only used
// by tests and diagnostics.
func OutlineTitles(data []byte) []string {
	var titles []string
	for _, match := range pdfTitleRE.FindAllSubmatch(data, -1) {
		body := match[1]
		isHex := len(body) > 0 && body[0] == '<'
		inner := body[1 : len(body)-1]
		if text, ok := decodePDFText(inner, isHex); ok {
			titles = append(titles, strings.TrimRight(text, " "))
		}
	}
	return titles
}
