// Package heatmap keeps key press totals in files.
package heatmap

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"zsaview/internal/atomicfile"
)

// Counts holds presses by layout ID, month ("2006-01"), layer and key index.
// Nothing finer is kept, so that a file can't reveal what was typed.
type Counts map[string]map[string]map[int]map[int]int

type file struct {
	Version int    `json:"zsaview_heatmap"`
	Layouts Counts `json:"layouts"`
}

const version = 1

func (c Counts) add(layout, month string, layer, key, n int) {
	if c[layout] == nil {
		c[layout] = map[string]map[int]map[int]int{}
	}
	if c[layout][month] == nil {
		c[layout][month] = map[int]map[int]int{}
	}
	if c[layout][month][layer] == nil {
		c[layout][month][layer] = map[int]int{}
	}
	c[layout][month][layer][key] += n
}

// each calls f for every count.
func (c Counts) each(f func(layout, month string, layer, key, n int)) {
	for layout, months := range c {
		for month, layers := range months {
			for layer, keys := range layers {
				for key, n := range keys {
					f(layout, month, layer, key, n)
				}
			}
		}
	}
}

// DefaultPath is used when no file is configured.
func DefaultPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "zsaview", "heatmap.json")
}

// Load reads a heatmap file. An empty file has no counts.
func Load(path string) (Counts, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(bytes.TrimSpace(b)) == 0 {
		return Counts{}, nil
	}
	var f file
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if f.Version != version {
		return nil, fmt.Errorf("%s is not a heatmap file this version can read", path)
	}
	if f.Layouts == nil {
		f.Layouts = Counts{}
	}
	return f.Layouts, nil
}

// Add adds counts to the file at path, creating it if needed. It reads the file
// again each time, so edits and other writers are respected, and it never
// replaces a file it can't read.
func Add(path string, counts Counts) error {
	total, err := Load(path)
	if errors.Is(err, fs.ErrNotExist) {
		total, err = Counts{}, nil
	}
	if err != nil {
		return err
	}
	counts.each(total.add)
	b, err := json.Marshal(file{Version: version, Layouts: total})
	if err != nil {
		return err
	}
	return atomicfile.Write(path, append(b, '\n'))
}
