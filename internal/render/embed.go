package render

import (
	"fmt"
	"html"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// BridgeVersion is the postMessage protocol version reported by capabilities
// and the embed bridge. Bump it only for a breaking message change.
const BridgeVersion = 1

// DefaultEmbedMaxSize is the output cap applied to --embed when the caller does
// not pass --max-output.
const DefaultEmbedMaxSize = 16 << 20

// Link modes accepted by --link-mode.
const (
	LinkModeHTML    = "html"
	LinkModeMessage = "message"
)

// NormalizeLinkMode validates --link-mode. An empty value selects "html".
func NormalizeLinkMode(mode string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "", LinkModeHTML:
		return LinkModeHTML, nil
	case LinkModeMessage:
		return LinkModeMessage, nil
	default:
		return "", fmt.Errorf("invalid link mode %q (want html or message)", mode)
	}
}

// rootChecker bounds local asset resolution to one directory. A nil checker
// means no boundary was requested.
type rootChecker struct {
	root   string
	strict bool
}

// newRootChecker resolves root once (absolute path + symlinks) so every asset
// can be compared against the same canonical prefix. An explicitly given root
// that does not exist is an input error, not a silent no-op.
func newRootChecker(root string, strict bool) (*rootChecker, error) {
	root = strings.TrimSpace(root)
	if root == "" {
		return nil, nil
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, NewError(CodeInput, "root: "+err.Error(), map[string]string{"root": root})
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return nil, NewError(CodeInput, "root directory not found: "+root, map[string]string{"root": root})
	}
	info, err := os.Stat(real)
	if err != nil || !info.IsDir() {
		return nil, NewError(CodeInput, "root is not a directory: "+root, map[string]string{"root": root})
	}
	return &rootChecker{root: real, strict: strict}, nil
}

// allows reports whether path resolves inside the root. Missing paths are
// resolved lexically: a dangling link must still be checked for ".." escapes.
func (c *rootChecker) allows(path string) bool {
	if c == nil {
		return true
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	real := canonicalPath(abs)
	return real == c.root || strings.HasPrefix(real, c.root+string(filepath.Separator))
}

// canonicalPath resolves symlinks on the longest existing prefix, so a missing
// file under a symlinked directory is still classified by where it would land.
func canonicalPath(path string) string {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		return real
	}
	dir, base := filepath.Split(path)
	dir = filepath.Clean(dir)
	if dir == filepath.Clean(path) {
		return filepath.Clean(path)
	}
	return filepath.Join(canonicalPath(dir), base)
}

// escapeError returns a root_escape error in strict mode, nil otherwise.
func (c *rootChecker) escapeError(kind, display string) error {
	if c == nil || !c.strict {
		return nil
	}
	return NewError(CodeRootEscape, kind+" outside root: "+display, map[string]string{"path": display})
}

var (
	anchorTagRE  = regexp.MustCompile(`(?is)<a\b([^>]*)>`)
	hrefAttrRE   = regexp.MustCompile(`(?is)\bhref\s*=\s*(["'])(.*?)["']`)
	targetAttrRE = regexp.MustCompile(`(?i)\btarget\s*=`)
	relAttrRE    = regexp.MustCompile(`(?i)\brel\s*=`)
)

// markMessageLinks prepares links for a host frame: local Markdown/DBML links
// keep a readable href plus data-md2x-href for the bridge, external links open
// in a new tab, and pure anchors stay untouched.
func markMessageLinks(doc, baseDir string, checker *rootChecker) (string, []string, error) {
	var warnings []string
	var firstErr error
	out := anchorTagRE.ReplaceAllStringFunc(doc, func(tag string) string {
		if firstErr != nil {
			return tag
		}
		attrs := tag[len("<a") : len(tag)-1]
		m := hrefAttrRE.FindStringSubmatch(attrs)
		if len(m) != 3 {
			return tag
		}
		raw := strings.TrimSpace(html.UnescapeString(m[2]))
		if raw == "" || strings.HasPrefix(raw, "#") {
			return tag
		}

		u, err := url.Parse(raw)
		if err == nil && (u.Scheme != "" || u.Host != "") {
			if isExternalLink(u) {
				if !targetAttrRE.MatchString(attrs) {
					attrs += ` target="_blank"`
				}
				if !relAttrRE.MatchString(attrs) {
					attrs += ` rel="noopener noreferrer"`
				}
				return "<a" + attrs + ">"
			}
			return tag
		}

		clean := raw
		if i := strings.IndexAny(clean, "?#"); i >= 0 {
			clean = clean[:i]
		}
		if decoded, err := url.PathUnescape(clean); err == nil {
			clean = decoded
		}
		if clean == "" {
			return tag
		}
		path := clean
		if !filepath.IsAbs(path) {
			path = filepath.Join(baseDir, filepath.FromSlash(clean))
		}
		if !checker.allows(path) {
			if err := checker.escapeError("link", raw); err != nil {
				firstErr = err
				return tag
			}
			warnings = append(warnings, "link outside root: "+raw)
			return tag
		}
		if kindFromPath(clean) == "" {
			return tag
		}
		if !strings.Contains(strings.ToLower(attrs), "data-md2x-href") {
			attrs += ` data-md2x-href="` + html.EscapeString(raw) + `"`
		}
		return "<a" + attrs + ">"
	})
	return out, warnings, firstErr
}

func isExternalLink(u *url.URL) bool {
	switch strings.ToLower(u.Scheme) {
	case "http", "https", "mailto":
		return true
	}
	// Protocol-relative URLs parse with an empty scheme but a host.
	return u.Scheme == "" && u.Host != ""
}

// kindFromPath classifies a local link target for the bridge payload.
func kindFromPath(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".md", ".markdown":
		return "markdown"
	case ".dbml":
		return "dbml"
	default:
		return ""
	}
}

// embedTheme resolves auto to light: an embedded page must not depend on the
// host OS, the parent decides the theme explicitly.
func embedTheme(theme string) string {
	if t := normalizeTheme(theme); t == "dark" {
		return "dark"
	}
	return "light"
}

// bridgeScript builds the self-contained postMessage bridge injected into
// embedded pages. It never touches localStorage and never fetches anything.
// md2x:theme accepts an optional vars object with host palette overrides; the
// vars are applied as inline custom properties and cleared on a light switch.
func bridgeScript(version, theme, linkMode string) string {
	return fmt.Sprintf(`<script>
(function () {
  var VERSION = %q;
  var LINK_MODE = %q;
  var root = document.documentElement;
  var parentWin = window.parent;
  function post(msg) {
    try { if (parentWin && parentWin !== window) parentWin.postMessage(msg, '*'); } catch (e) {}
  }
  function theme() { return root.getAttribute('data-theme') === 'dark' ? 'dark' : 'light'; }
  function sendHeight() {
    var body = document.body;
    var h = body ? Math.ceil(body.getBoundingClientRect().height) : 0;
    if (!h || h < 1) h = root.scrollHeight;
    post({ type: 'md2x:height', height: h });
  }
  function kindOf(href) {
    var clean = String(href).split('#')[0].split('?')[0];
    var dot = clean.lastIndexOf('.');
    var ext = dot < 0 ? '' : clean.slice(dot + 1).toLowerCase();
    if (ext === 'md' || ext === 'markdown') return 'markdown';
    if (ext === 'dbml') return 'dbml';
    return 'external';
  }
  function anchorOf(href) {
    var i = String(href).indexOf('#');
    return i < 0 ? '' : String(href).slice(i + 1);
  }
  function onClick(e) {
    if (LINK_MODE !== 'message') return;
    var node = e.target;
    var a = node && node.closest ? node.closest('a[data-md2x-href]') : null;
    if (!a) return;
    var href = a.getAttribute('data-md2x-href');
    if (!href) return;
    e.preventDefault();
    post({ type: 'md2x:link', href: href, kind: kindOf(href), anchor: anchorOf(href), external: false });
  }
  var appliedVars = [];
  var VAR_NAME_RE = /^--[a-z][a-z0-9-]*$/;
  var VAR_BAD_RE = /[;{}<>]/;
  var VAR_CTRL_RE = /[\u0000-\u001f\u007f]/;
  function clearVars() {
    for (var i = 0; i < appliedVars.length; i++) root.style.removeProperty(appliedVars[i]);
    appliedVars = [];
  }
  function validVarValue(v) {
    return typeof v === 'string' && v.length > 0 && v.length <= 200 &&
      !VAR_BAD_RE.test(v) && !VAR_CTRL_RE.test(v);
  }
  function applyVars(vars) {
    clearVars();
    if (!vars || typeof vars !== 'object') return;
    var names;
    try { names = Object.keys(vars); } catch (e) { return; }
    for (var i = 0; i < names.length; i++) {
      var name = names[i], value = vars[name];
      if (!VAR_NAME_RE.test(name) || !validVarValue(value)) continue;
      root.style.setProperty(name, value);
      appliedVars.push(name);
    }
  }
  function applyTheme(t) {
    if (t !== 'light' && t !== 'dark') return;
    root.setAttribute('data-theme', t);
    sendHeight();
  }
  document.addEventListener('click', onClick, true);
  window.addEventListener('message', function (e) {
    if (!e || !e.data || e.data.type !== 'md2x:theme') return;
    var t = e.data.theme;
    if (t !== 'light' && t !== 'dark') return;
    // Vars are host palette overrides for the dark theme; a light switch drops
    // them so the built-in light palette stays exactly as rendered.
    if (t === 'dark') applyVars(e.data.vars); else clearVars();
    applyTheme(t);
  });
  function ready() {
    post({ type: 'md2x:ready', version: VERSION, theme: theme(), embed: true, bridge_version: %d });
    sendHeight();
  }
  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', ready); else ready();
  window.addEventListener('load', sendHeight);
  if (typeof ResizeObserver === 'function') { new ResizeObserver(sendHeight).observe(root); }
  if (document.fonts && document.fonts.ready && document.fonts.ready.then) { document.fonts.ready.then(sendHeight); }
})();
</script>`, version, linkMode, BridgeVersion)
}
