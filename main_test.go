package main

import (
	"flag"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"zsaview/internal/config"
	"zsaview/internal/gui"
)

func TestCommand(t *testing.T) {
	for _, tc := range []struct {
		in, want []string
		cmd      string
	}{
		{nil, nil, "run"},
		{[]string{"--overlay=false"}, []string{"--overlay=false"}, "run"},
		{[]string{"run", "--sim"}, []string{"--sim"}, "run"},
		{[]string{"mode", "overlay"}, []string{"overlay"}, "mode"},
	} {
		cmd, args := command(tc.in)
		if cmd != tc.cmd || !slices.Equal(args, tc.want) {
			t.Errorf("%v: got %s %v, want %s %v", tc.in, cmd, args, tc.cmd, tc.want)
		}
	}
}

// The app reopens in the mode last switched to, unless the command line says otherwise.
func TestModePrecedence(t *testing.T) {
	t.Cleanup(func() { appArgs = "" })
	const unset = ""
	for _, tc := range []struct {
		app, config, saved, arg string
		want                    bool
	}{
		{unset, unset, unset, unset, false},
		{unset, "true", unset, unset, true},
		{unset, "true", "false", unset, false},
		{unset, "false", "true", unset, true},
		{unset, "true", "true", "--overlay=false", false},
		{unset, "false", "false", "--overlay", true},
		{"--overlay", "false", unset, unset, true},
		{"--overlay", "true", "false", unset, false},
		{"--overlay", unset, "false", "--overlay", true},
		{"--overlay", unset, "true", "--overlay=false", false},
	} {
		appArgs = tc.app
		body := "{}"
		if tc.config != unset {
			body = `{"overlay": ` + tc.config + `}`
		}
		cfgPath := writeConfig(t, body)
		if tc.saved != unset {
			if err := config.Save(config.SavedPath(cfgPath), map[string]any{"overlay": tc.saved == "true"}); err != nil {
				t.Fatal(err)
			}
		}
		var args []string
		if tc.arg != unset {
			args = []string{tc.arg}
		}
		if got := load(t, cfgPath, args...).gui.Overlay.Enabled; got != tc.want {
			t.Errorf("%+v: overlay = %v", tc, got)
		}
	}
}

func TestWantsHelp(t *testing.T) {
	for _, args := range [][]string{{"--help"}, {"-h"}, {"--overlay", "-help"}, {"keys", "--help"}} {
		if !wantsHelp(args) {
			t.Errorf("%v: want help", args)
		}
	}
	for _, args := range [][]string{nil, {"help-me"}, {"--overlay"}, {"--", "--help"}} {
		if wantsHelp(args) {
			t.Errorf("%v: unexpected help", args)
		}
	}
}

func TestParseMixed(t *testing.T) {
	parse := func(args []string) (string, []string, error) {
		fs := flag.NewFlagSet("", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		socket := fs.String("socket", "default", "")
		rest, err := parseMixed(fs, args)
		return *socket, rest, err
	}
	for _, tc := range []struct {
		in     []string
		socket string
		want   []string
	}{
		{[]string{"--socket", "X", "1"}, "X", []string{"1"}},
		{[]string{"1", "--socket", "X"}, "X", []string{"1"}},
		{[]string{"tap", "-socket=X", "3"}, "X", []string{"tap", "3"}},
		{[]string{"-1"}, "default", []string{"-1"}},
		{[]string{"--socket", "X", "-1"}, "X", []string{"-1"}},
		{[]string{"--socket", "X", "--", "--socket", "Y"}, "X", []string{"--socket", "Y"}},
	} {
		socket, rest, err := parse(tc.in)
		if err != nil || socket != tc.socket || !slices.Equal(rest, tc.want) {
			t.Errorf("%q: got socket %q, args %q, error %v; want %q, %q", tc.in, socket, rest, err, tc.socket, tc.want)
		}
	}
	for _, args := range [][]string{{"1", "--sokcet", "X"}, {"1", "--socket"}} {
		if _, _, err := parse(args); err == nil {
			t.Errorf("%q: accepted", args)
		}
	}
}

// writeConfig returns the path of a config file with the given contents.
func writeConfig(t *testing.T, body string) string {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func load(t *testing.T, cfgPath string, args ...string) *settings {
	t.Helper()
	cfg, err := config.Load(cfgPath, true)
	if err != nil {
		t.Fatal(err)
	}
	s, err := loadWithSaved(args, cfg, config.SavedPath(cfgPath))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// Every live overlay change must come back unchanged on the next start.
func TestOverlayChangesSurviveRestart(t *testing.T) {
	cfgPath := writeConfig(t, `{"overlay": true, "overlay-scale": 2}`)
	for _, pos := range []string{"top-right", "33.3,7"} {
		u, err := gui.ParseOverlayUpdate([]string{"pos=" + pos, "scale=0.6", "fade=1m30s", "opacity=0.5", "bg=0",
			"follow=false", "name=false", "swatch=false"})
		if err != nil {
			t.Fatal(err)
		}
		want, err := u.Apply(load(t, cfgPath).gui.Overlay)
		if err != nil {
			t.Fatal(err)
		}
		if err := config.Save(config.SavedPath(cfgPath), u.Settings(want)); err != nil {
			t.Fatal(err)
		}
		if got := load(t, cfgPath).gui.Overlay; got != want {
			t.Errorf("pos=%s: got %+v, want %+v", pos, got, want)
		}
	}
}

func TestSavedChangesPrecedenceAndReset(t *testing.T) {
	cfgPath := writeConfig(t, `{"theme": {"extends": "light"}, "split-gap": 1, "overlay-scale": 2}`)
	savedPath := config.SavedPath(cfgPath)
	if err := config.Save(savedPath, map[string]any{"theme": "nord", "split-gap": 3.0}); err != nil {
		t.Fatal(err)
	}
	s := load(t, cfgPath, "--split-gap", "0").gui
	if s.ThemeName != "nord" {
		t.Errorf("theme = %q, the saved one should beat the config's inline theme", s.ThemeName)
	}
	if s.SplitGap != 0 {
		t.Errorf("split gap = %g, the command line should beat the saved value", s.SplitGap)
	}
	if s.Overlay.Scale != 2 {
		t.Errorf("scale = %g, settings that weren't changed should come from the config", s.Overlay.Scale)
	}

	o, err := resetSaved(nil, cfgPath, true, savedPath)
	if err != nil {
		t.Fatal(err)
	}
	if o.ThemeName != "" || o.SplitGap != 1 {
		t.Errorf("after reset: theme %q, split gap %g; want the config's", o.ThemeName, o.SplitGap)
	}
	if _, err := os.Stat(savedPath); !os.IsNotExist(err) {
		t.Errorf("saved changes still exist: %v", err)
	}
	if _, err := resetSaved(nil, cfgPath, true, savedPath); err != nil {
		t.Errorf("reset with nothing saved: %v", err)
	}
}

// E.g. the LaunchAgent would otherwise restart the app in a loop.
func TestBadSavedChangesDoNotStopTheApp(t *testing.T) {
	cfgPath := writeConfig(t, `{"split-gap": 1}`)
	savedPath := config.SavedPath(cfgPath)
	for name, body := range map[string]string{
		"missing theme file": `{"theme": "/no/such/theme.json", "split-gap": 3}`,
		"out of range":       `{"split-gap": 99}`,
		"wrong type":         `{"split-gap": []}`,
		"syntax error":       `{`,
	} {
		if err := os.WriteFile(savedPath, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := load(t, cfgPath).gui.SplitGap; got != 1 {
			t.Errorf("%s: split gap = %g, want the config's", name, got)
		}
	}
	// A bad config file is still an error, saved changes or not.
	cfg, err := config.Load(writeConfig(t, `{"split-gap": 99}`), true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := loadWithSaved(nil, cfg, savedPath); err == nil {
		t.Error("bad config accepted")
	}
}

func TestKeyIconSettings(t *testing.T) {
	for _, tc := range []struct {
		config  string
		args    []string
		enabled bool
		space   string
	}{
		{`{}`, nil, true, ""},
		{`{"key-icons": false}`, nil, false, ""},
		{`{"key-icons": false}`, []string{"--key-icons"}, true, ""},
		{`{"key-icons": {"Space": "␣"}}`, nil, true, "␣"},
		{`{"key-icons": {"Space": "␣"}}`, []string{"--key-icons=false"}, false, "␣"},
	} {
		got := load(t, writeConfig(t, tc.config), tc.args...).gui.KeyIcons
		if got.Enabled != tc.enabled || got.Custom["Space"] != tc.space {
			t.Errorf("%s %v: got %+v", tc.config, tc.args, got)
		}
	}
	// Switched off and on again in the menu bar.
	cfgPath := writeConfig(t, `{"key-icons": {"Space": "␣"}}`)
	for _, on := range []bool{false, true} {
		if err := config.Save(config.SavedPath(cfgPath), map[string]any{"key-icons": on}); err != nil {
			t.Fatal(err)
		}
		if got := load(t, cfgPath).gui.KeyIcons; got.Enabled != on || got.Custom["Space"] != "␣" {
			t.Errorf("saved %v: got %+v", on, got)
		}
	}
	cfg, err := config.Load(writeConfig(t, `{"key-icons": {"Space": 1}}`), true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := loadSettings(nil, cfg, &config.File{}); err == nil {
		t.Error("an icon that is not a string was accepted")
	}
}

func TestLabelSettings(t *testing.T) {
	cfgPath := writeConfig(t, `{"tap-size": 0.4, "hold-size": 0.25, "tap-weight": "bold", "hold-weight": "normal"}`)
	if err := config.Save(config.SavedPath(cfgPath), map[string]any{"theme": "nord"}); err != nil {
		t.Fatal(err)
	}
	want := gui.LabelOptions{TapSize: 0.4, HoldSize: 0.25, TapWeight: "bold", HoldWeight: "normal"}
	if got := load(t, cfgPath).gui.Labels; got != want {
		t.Errorf("with a saved theme: got %+v, want the config's", got)
	}
	for _, bad := range []string{`"tap-size": 0.05`, `"tap-size": 0.7`, `"hold-size": 0.01`, `"hold-size": 0.5`,
		`"hold-size": -1`, `"tap-weight": "heavy"`, `"hold-weight": true`} {
		cfg, err := config.Load(writeConfig(t, `{`+bad+`}`), true)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := loadSettings(nil, cfg, &config.File{}); err == nil {
			t.Errorf("%s accepted", bad)
		}
	}
}

func TestHeatmapSettings(t *testing.T) {
	cfgPath := writeConfig(t, `{"heatmap": ["mine.json", "/old.json"], "heatmap-enable": true}`)
	s := load(t, cfgPath)
	want := []string{filepath.Join(filepath.Dir(cfgPath), "mine.json"), "/old.json"}
	if !slices.Equal(s.app.Heatmap, want) || !s.app.HeatmapRecord || s.gui.Heatmap.Visible {
		t.Errorf("files %q, record %v, visible %v", s.app.Heatmap, s.app.HeatmapRecord, s.gui.Heatmap.Visible)
	}
	if s = load(t, cfgPath, "--heatmap", "/x.json"); !slices.Equal(s.app.Heatmap, []string{"/x.json"}) {
		t.Errorf("the command line should replace the config's files, got %q", s.app.Heatmap)
	}
	if err := config.Save(config.SavedPath(cfgPath), map[string]any{"heatmap-visible": true}); err != nil {
		t.Fatal(err)
	}
	if s = load(t, cfgPath); !s.gui.Heatmap.Visible || !s.app.HeatmapRecord {
		t.Error("showing the heatmap should be remembered without affecting recording")
	}
	_, changes, err := s.gui.Heatmap.Update("style=bar scale=log")
	if err != nil {
		t.Fatal(err)
	}
	if err := config.Save(config.SavedPath(cfgPath), changes); err != nil {
		t.Fatal(err)
	}
	look := gui.HeatmapOptions{Visible: true, Style: "bar", Scale: "log"}
	if s = load(t, cfgPath); s.gui.Heatmap != look {
		t.Errorf("after a restart: %+v, want %+v", s.gui.Heatmap, look)
	}
	cfg, err := config.Load(writeConfig(t, `{"heatmap": [], "heatmap-enable": true}`), true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := loadSettings(nil, cfg, &config.File{}); err == nil {
		t.Error("recording without a file accepted")
	}
}
