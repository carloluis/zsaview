package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSavedPath(t *testing.T) {
	for in, want := range map[string]string{
		"":                "",
		"/c/config.json":  "/c/state.json",
		"/c/work.json":    "/c/work.state.json",
		"/c/work.v2.json": "/c/work.v2.state.json",
	} {
		if got := SavedPath(in); got != want {
			t.Errorf("SavedPath(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSaveMerges(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "new")
	path := filepath.Join(dir, "state.json")
	check := func(want map[string]string) {
		t.Helper()
		f, err := Load(path, true)
		if err != nil {
			t.Fatal(err)
		}
		if len(f.Settings) != len(want) {
			t.Errorf("settings = %s, want %v", f.Settings, want)
		}
		for k, w := range want {
			if got, _, err := f.String(k); err != nil || got != w {
				t.Errorf("%s = %q, %v; want %q", k, got, err, w)
			}
		}
	}
	save := func(changes map[string]any) {
		t.Helper()
		if err := Save(path, changes); err != nil {
			t.Fatal(err)
		}
	}
	save(map[string]any{"theme": "nord", "overlay-scale": 0.6})
	save(map[string]any{"overlay-scale": 1.25, "overlay-follow": false})
	check(map[string]string{"theme": "nord", "overlay-scale": "1.25", "overlay-follow": "false"})

	if err := os.WriteFile(path, []byte("{ broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	save(map[string]any{"theme": "light"})
	check(map[string]string{"theme": "light"})

	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("temporary files left behind: %v", entries)
	}
}
