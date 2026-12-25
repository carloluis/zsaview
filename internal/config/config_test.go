package config

import (
	"flag"
	"os"
	"path/filepath"
	"slices"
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
	if _, err := f.Apply(fs); err != nil {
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
		`{"overlay-scale": "big"}`: "overlay-scale",
		`{"overlay-scale": [1]}`:   "must be a string",
	} {
		f, err := Load(write(t, body), true)
		if err == nil {
			_, err = f.Apply(fs)
		}
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v, want %q", body, err, want)
		}
	}
	if _, err := Load(write(t, "{\n  \"a\": 1\n  \"b\": 2\n}"), true); err == nil ||
		!strings.Contains(err.Error(), ":3:3:") {
		t.Errorf("invalid JSON must fail with line:col, got %v", err)
	}
}

func TestUnknownKeysWarnAndContinue(t *testing.T) {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	scale := fs.Float64("overlay-scale", 1, "")
	f, err := Load(write(t, `{"cl": 1, "overlay-scale": 2, "config": "/x.json"}`), true)
	if err != nil {
		t.Fatal(err)
	}
	warnings, err := f.Apply(fs)
	if err != nil {
		t.Fatal(err)
	}
	if *scale != 2 {
		t.Errorf("known keys must still apply, got %v", *scale)
	}
	if len(warnings) != 2 || !strings.Contains(warnings[0], `"cl"`) || !strings.Contains(warnings[1], `"config"`) {
		t.Errorf("want warnings for cl and config, got %q", warnings)
	}
	if got := f.Unknown(fs); len(got) != 2 {
		t.Errorf("Unknown() = %q", got)
	}
}

func TestCommentsAndTrailingCommas(t *testing.T) {
	f, err := Load(write(t, `{
  // window
  "overlay-scale": 0.5, /* half size */
  "layout": "https://configure.zsa.io/voyager/layouts/Q5rEz/latest/0",
  "theme": { "extends": "nord", }, // inline theme
}`), true)
	if err != nil {
		t.Fatal(err)
	}
	if s, _, _ := f.String("layout"); s != "https://configure.zsa.io/voyager/layouts/Q5rEz/latest/0" {
		t.Errorf("URL with // must survive, got %q", s)
	}
	if obj, ok := f.Object("theme"); !ok || !strings.Contains(string(obj), "nord") {
		t.Errorf("inline theme lost: %s", obj)
	}
}

func TestFontNameIsNotAPath(t *testing.T) {
	for in, isPath := range map[string]bool{"JetBrains Mono": false, "default": false,
		"mine.TTF": true, "fonts/mine": true} {
		f, _ := Load(write(t, `{"font": "`+in+`"}`), true)
		want := in
		if isPath {
			want = filepath.Join(filepath.Dir(f.Path), in)
		}
		if s, _, _ := f.String("font"); s != want {
			t.Errorf("%s: got %q, want %q", in, s, want)
		}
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

func TestPathList(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	for body, want := range map[string]func(dir string) []string{
		`{"heatmap": ["~/a.json", "/b.json", "sub/c.json"]}`: func(dir string) []string {
			return []string{filepath.Join(home, "a.json"), "/b.json", filepath.Join(dir, "sub/c.json")}
		},
		`{"heatmap": "one.json"}`: func(dir string) []string { return []string{filepath.Join(dir, "one.json")} },
		`{"heatmap": []}`:         func(string) []string { return nil },
	} {
		p := write(t, body)
		f, err := Load(p, true)
		if err != nil {
			t.Fatal(err)
		}
		s, ok, err := f.String("heatmap")
		if got := filepath.SplitList(s); err != nil || !ok || !slices.Equal(got, want(filepath.Dir(p))) {
			t.Errorf("%s: got %q, %v", body, got, err)
		}
	}
	for _, body := range []string{`{"heatmap": [1]}`, `{"heatmap": [""]}`, `{"heatmap": true}`,
		`{"heatmap": ["a` + string(filepath.ListSeparator) + `b"]}`, `{"theme": ["dark"]}`} {
		f, err := Load(write(t, body), true)
		if err != nil {
			t.Fatal(err)
		}
		for key := range f.Settings {
			if s, _, err := f.String(key); err == nil {
				t.Errorf("%s: accepted as %q", body, s)
			}
		}
	}
}
