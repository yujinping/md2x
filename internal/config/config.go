// Package config reads md2x's optional user configuration.
//
// md2x uses a deliberately small TOML subset: top-level key = "value" pairs,
// comments, and quoted or bare values. Only template, theme, diagram and bundle
// are understood; unknown keys are ignored so the file stays forward compatible.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Config holds the user defaults applied when a flag is not given.
type Config struct {
	Template string
	Theme    string
	Diagram  string

	// Bundle keeps folder previews as one bundled HTML page. It defaults to
	// true; "bundle = false" restores one page per document.
	Bundle bool
}

// Load reads the first config file that exists and returns its parsed content
// together with the path that was used. No file means an empty config.
//
// Search order:
//  1. $MD2X_CONFIG (an explicit path; missing file is an error)
//  2. $XDG_CONFIG_HOME/md2x/config.toml
//  3. ~/.config/md2x/config.toml
//  4. os.UserConfigDir()/md2x/config.toml (macOS: ~/Library/Application Support)
func Load() (Config, string, error) {
	for _, path := range candidates() {
		data, err := os.ReadFile(path)
		if errors.Is(err, fs.ErrNotExist) {
			if path == strings.TrimSpace(os.Getenv("MD2X_CONFIG")) {
				return Config{}, path, fmt.Errorf("config file not found: %s", path)
			}
			continue
		}
		if err != nil {
			return Config{}, path, fmt.Errorf("read config %s: %w", path, err)
		}
		cfg, err := Parse(data)
		if err != nil {
			return Config{}, path, fmt.Errorf("%s: %w", path, err)
		}
		return cfg, path, nil
	}
	return Config{}, "", nil
}

func candidates() []string {
	if explicit := strings.TrimSpace(os.Getenv("MD2X_CONFIG")); explicit != "" {
		return []string{explicit}
	}
	var out []string
	if dir := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME")); dir != "" {
		out = append(out, filepath.Join(dir, "md2x", "config.toml"))
	}
	if home, err := os.UserHomeDir(); err == nil {
		out = append(out, filepath.Join(home, ".config", "md2x", "config.toml"))
	}
	if dir, err := os.UserConfigDir(); err == nil {
		out = append(out, filepath.Join(dir, "md2x", "config.toml"))
	}
	seen := map[string]bool{}
	unique := out[:0]
	for _, path := range out {
		if seen[path] {
			continue
		}
		seen[path] = true
		unique = append(unique, path)
	}
	return unique
}

// Parse reads the supported TOML subset. Unknown keys are ignored, section
// headers are skipped (keys always stay top-level), and malformed lines are
// reported with their line number.
func Parse(data []byte) (Config, error) {
	cfg := Config{Bundle: true}
	data = []byte(strings.TrimPrefix(string(data), "\ufeff"))
	for i, raw := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(stripComment(raw))
		if line == "" || strings.HasPrefix(line, "[") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			return cfg, fmt.Errorf("line %d: expected key = value", i+1)
		}
		key = strings.ToLower(strings.TrimSpace(key))
		value, err := unquote(strings.TrimSpace(value))
		if err != nil {
			return cfg, fmt.Errorf("line %d: %w", i+1, err)
		}
		if value == "" {
			continue
		}
		switch key {
		case "template":
			cfg.Template = value
		case "theme":
			cfg.Theme = value
		case "diagram":
			cfg.Diagram = value
		case "bundle":
			cfg.Bundle = truthy(value)
		}
	}
	return cfg, nil
}

// stripComment removes a trailing # comment while leaving quoted # intact.
func stripComment(line string) string {
	var quote byte
	escaped := false
	for i := 0; i < len(line); i++ {
		c := line[i]
		if quote != 0 {
			if escaped {
				escaped = false
				continue
			}
			if c == '\\' && quote == '"' {
				escaped = true
				continue
			}
			if c == quote {
				quote = 0
			}
			continue
		}
		if c == '"' || c == '\'' {
			quote = c
			continue
		}
		if c == '#' {
			return line[:i]
		}
	}
	return line
}

func unquote(value string) (string, error) {
	if value == "" {
		return "", nil
	}
	if value[0] != '"' && value[0] != '\'' {
		if strings.ContainsAny(value, " \t") {
			return "", fmt.Errorf("unquoted value %q", value)
		}
		return value, nil
	}
	quote := value[0]
	if len(value) < 2 || value[len(value)-1] != quote {
		return "", errors.New("unterminated quoted value")
	}
	inner := value[1 : len(value)-1]
	if quote == '"' {
		inner = strings.ReplaceAll(inner, `\"`, `"`)
		inner = strings.ReplaceAll(inner, `\\`, `\`)
	}
	return inner, nil
}

// truthy reports whether value means "on" in a config file.
func truthy(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "0", "false", "no", "off", "disabled":
		return false
	}
	return true
}
