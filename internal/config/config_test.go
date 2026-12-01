package config

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func write(t *testing.T, body string) string {
	p := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPathFromArgs(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "/xdg")
	cases := []struct {
		args     []string
		path     string
		explicit bool
	}{
		{nil, "/xdg/zsaview/config.json", false},
		{[]string{"--overlay", "--config", "/a.json"}, "/a.json", true},
		{[]string{"-config=/b.json"}, "/b.json", true},
		{[]string{"--", "--config", "/c.json"}, "/xdg/zsaview/config.json", false},
	}
	for _, c := range cases {
		p, e := PathFromArgs(c.args)
		if p != c.path || e != c.explicit {
			t.Errorf("%v: got %s,%v", c.args, p, e)
		}
	}
}

func TestLoadMissing(t *testing.T) {
	f, err := Load(filepath.Join(t.TempDir(), "nope.json"), false)
	if err != nil || len(f.Settings) != 0 || f.Path != "" {
		t.Fatalf("missing default config should be empty, got %+v %v", f, err)
	}
	if _, err := Load(filepath.Join(t.TempDir(), "nope.json"), true); err == nil {
		t.Fatal("missing explicit config must fail")
	}
}

func TestApplyThenCommandLineWins(t *testing.T) {
	p := write(t, `{"overlay": true, "overlay-scale": 0.6, "overlay-fade": "3s",
		"theme": "themes/mine.json", "layout": "Q5rEz"}`)
	f, err := Load(p, true)
	if err != nil {
		t.Fatal(err)
	}
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	overlay := fs.Bool("overlay", false, "")
	scale := fs.Float64("overlay-scale", 1, "")
	fade := fs.Duration("overlay-fade", 0, "")
	theme := fs.String("theme", "dark", "")
	lay := fs.String("layout", "", "")
	if err := f.Apply(fs); err != nil {
		t.Fatal(err)
	}
	if err := fs.Parse([]string{"--layout", "abc"}); err != nil {
		t.Fatal(err)
	}
	if !*overlay || *scale != 0.6 || *fade != 3*time.Second {
		t.Errorf("config values not applied: %v %v %v", *overlay, *scale, *fade)
	}
	if want := filepath.Join(filepath.Dir(p), "themes/mine.json"); *theme != want {
		t.Errorf("theme path should resolve against the config dir: %s", *theme)
	}
	if *lay != "abc" {
		t.Errorf("command line should override config, got %q", *lay)
	}
}

func TestApplyErrors(t *testing.T) {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.Float64("overlay-scale", 1, "")
	fs.String("theme", "dark", "")
	for body, want := range map[string]string{
		`{"overlay-scal": 1}`:       "unknown setting",
		`{"overlay-scale": "big"}`:  "overlay-scale",
		`{"overlay-scale": [1]}`:    "must be a string",
		`{"config": "/other.json"}`: "unknown setting",
	} {
		f, err := Load(write(t, body), true)
		if err == nil {
			err = f.Apply(fs)
		}
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v, want %q", body, err, want)
		}
	}
	if _, err := Load(write(t, `{bad`), true); err == nil {
		t.Error("invalid JSON must fail")
	}
}

func TestThemePresetNameIsNotAPath(t *testing.T) {
	f, _ := Load(write(t, `{"theme": "nord"}`), true)
	if s, _, _ := f.String("theme"); s != "nord" {
		t.Errorf("preset name must stay as-is, got %q", s)
	}
	f, _ = Load(write(t, `{"theme": {"extends": "light"}}`), true)
	if _, ok := f.Object("theme"); !ok {
		t.Error("inline theme object should be detected")
	}
}
