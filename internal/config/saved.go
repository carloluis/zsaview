package config

import (
	"encoding/json"
	"path/filepath"
	"strings"

	"zsaview/internal/atomicfile"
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
	return atomicfile.Write(path, append(b, '\n'))
}
