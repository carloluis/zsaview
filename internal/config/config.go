// Package config loads the zsaview config file: JSON with comments and
// trailing commas allowed. Its keys are the names of the `zsaview run` flags,
// so every flag can be set from the file; flags given on the command line
// still win.
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"zsaview/internal/jsonc"
)

// File is a loaded config file.
type File struct {
	Path     string
	Settings map[string]json.RawMessage
}

// DefaultPath is $XDG_CONFIG_HOME/zsaview/config.json, falling back to
// ~/.config/zsaview/config.json (on every OS, including macOS).
func DefaultPath() string {
	dir := os.Getenv("XDG_CONFIG_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "zsaview", "config.json")
}

// PathFromArgs finds --config/-config in args. explicit is false when the
// default path is returned.
func PathFromArgs(args []string) (path string, explicit bool) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			break
		}
		name, val, hasVal := strings.Cut(strings.TrimLeft(a, "-"), "=")
		if !strings.HasPrefix(a, "-") || name != "config" {
			continue
		}
		if hasVal {
			return expandHome(val), true
		}
		if i+1 < len(args) {
			return expandHome(args[i+1]), true
		}
	}
	return DefaultPath(), false
}

// Load reads a config file. A missing file is not an error unless explicit;
// it yields an empty File.
func Load(path string, explicit bool) (*File, error) {
	f := &File{Settings: map[string]json.RawMessage{}}
	if path == "" {
		return f, nil
	}
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) && !explicit {
		return f, nil
	}
	if err != nil {
		return nil, fmt.Errorf("config: %w", err)
	}
	if err := jsonc.Unmarshal(b, &f.Settings); err != nil {
		return nil, fmt.Errorf("config %s:%w", path, err)
	}
	if f.Settings == nil {
		f.Settings = map[string]json.RawMessage{}
	}
	f.Path = path
	return f, nil
}

// pathKeys hold file paths, resolved relative to the config file's directory.
var pathKeys = map[string]bool{"layout-file": true, "socket": true, "theme": true, "font": true}

// File extensions of the settings that take either a name or a path.
var nameOrPathExts = map[string][]string{"theme": {".json"}, "font": {".ttf", ".otf", ".ttc"}}

// Settings that take one path or a list of them.
var pathListKeys = map[string]bool{"heatmap": true}

// String returns a setting as a flag value string. Lists of paths are joined
// like $PATH.
func (f *File) String(key string) (string, bool, error) {
	raw, ok := f.Settings[key]
	if !ok {
		return "", false, nil
	}
	var v any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&v); err != nil {
		return "", false, err
	}
	if pathListKeys[key] {
		s, err := f.pathList(key, v)
		return s, err == nil, err
	}
	var s string
	switch t := v.(type) {
	case string:
		s = t
	case bool:
		s = fmt.Sprint(t)
	case json.Number:
		s = t.String()
	default:
		return "", false, fmt.Errorf("config %s: %q must be a string, number or boolean", f.Path, key)
	}
	if pathKeys[key] {
		s = f.resolvePath(key, s)
	}
	return s, true, nil
}

func (f *File) pathList(key string, v any) (string, error) {
	list, ok := v.([]any)
	if !ok {
		list = []any{v}
	}
	var paths []string
	for _, e := range list {
		s, ok := e.(string)
		if !ok || s == "" || strings.ContainsRune(s, filepath.ListSeparator) {
			return "", fmt.Errorf("config %s: %q must be a path or a list of paths (without %q), got %v",
				f.Path, key, filepath.ListSeparator, e)
		}
		paths = append(paths, f.resolvePath(key, s))
	}
	return strings.Join(paths, string(filepath.ListSeparator)), nil
}

func (f *File) resolvePath(key, s string) string {
	s = expandHome(s)
	if s == "" || filepath.IsAbs(s) || f.Path == "" {
		return s
	}
	// "theme" and "font" may also be names; only treat them as paths if they look like one.
	if exts, ok := nameOrPathExts[key]; ok && !strings.ContainsRune(s, filepath.Separator) &&
		!slices.Contains(exts, strings.ToLower(filepath.Ext(s))) {
		return s
	}
	return filepath.Join(filepath.Dir(f.Path), s)
}

// Object returns a setting that is a JSON object (e.g. an inline theme).
func (f *File) Object(key string) ([]byte, bool) {
	raw := bytes.TrimSpace(f.Settings[key])
	if len(raw) > 0 && raw[0] == '{' {
		return raw, true
	}
	return nil, false
}

// Apply sets flags in fs from the file. Call it before fs.Parse so the
// command line overrides the file. skip lists keys handled by the caller
// (e.g. object values). Unknown keys don't fail: they are returned as
// warnings so a typo or an outdated key doesn't stop the app.
func (f *File) Apply(fs *flag.FlagSet, skip ...string) (warnings []string, err error) {
	for _, k := range f.keys() {
		if slices.Contains(skip, k) {
			continue
		}
		if !known(fs, k) {
			warnings = append(warnings, f.unknownMsg(k))
			continue
		}
		s, _, err := f.String(k)
		if err != nil {
			return warnings, err
		}
		if err := fs.Set(k, s); err != nil {
			return warnings, fmt.Errorf("config %s: %q: %w", f.Path, k, err)
		}
	}
	return warnings, nil
}

// Unknown returns warnings for keys that are not flags in fs.
func (f *File) Unknown(fs *flag.FlagSet) []string {
	var out []string
	for _, k := range f.keys() {
		if !known(fs, k) {
			out = append(out, f.unknownMsg(k))
		}
	}
	return out
}

func (f *File) keys() []string {
	keys := make([]string, 0, len(f.Settings))
	for k := range f.Settings {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// "config" can't point at another config file from inside one.
func known(fs *flag.FlagSet, k string) bool { return k != "config" && fs.Lookup(k) != nil }

func (f *File) unknownMsg(k string) string {
	return fmt.Sprintf("config %s: ignoring unknown setting %q", f.Path, k)
}

// FlagGiven reports whether args set the named flag on the command line.
func FlagGiven(args []string, name string) bool {
	for _, a := range args {
		if a == "--" {
			break
		}
		n, _, _ := strings.Cut(strings.TrimLeft(a, "-"), "=")
		if strings.HasPrefix(a, "-") && n == name {
			return true
		}
	}
	return false
}

func expandHome(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, strings.TrimPrefix(p, "~"))
		}
	}
	return p
}
