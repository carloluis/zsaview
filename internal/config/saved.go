package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// SavedPath is the file for changes made while the app runs, next to the
// config file: state.json for config.json, NAME.state.json for NAME.json. It
// has the same keys as the config file and overrides it.
func SavedPath(cfgPath string) string {
	if cfgPath == "" {
		return ""
	}
	dir, base := filepath.Split(cfgPath)
	if base == "config.json" {
		return filepath.Join(dir, "state.json")
	}
	return filepath.Join(dir, strings.TrimSuffix(base, filepath.Ext(base))+".state.json")
}

// Save merges changes into the file at path. An unreadable file is replaced.
func Save(path string, changes map[string]any) error {
	f, err := Load(path, false)
	if err != nil {
		f = &File{Settings: map[string]json.RawMessage{}}
	}
	for k, v := range changes {
		raw, err := json.Marshal(v)
		if err != nil {
			return err
		}
		f.Settings[k] = raw
	}
	b, err := json.MarshalIndent(f.Settings, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	// Write aside and rename, so a crash can't leave half a file.
	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }() // fails once renamed
	_, err = tmp.Write(append(b, '\n'))
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
