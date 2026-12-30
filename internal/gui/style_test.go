package gui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fyne.io/fyne/v2/test"

	"zsaview/internal/keyboard"
	"zsaview/internal/layout"
	"zsaview/internal/state"
)

func TestParseColor(t *testing.T) {
	cases := map[string]string{
		"#ff8800":     "#ff8800",
		"#FF880080":   "#ff880080",
		"#f80":        "#ff8800",
		"transparent": "#00000000",
	}
	for in, want := range cases {
		c, err := ParseColor(in)
		if err != nil || c.String() != want {
			t.Errorf("ParseColor(%q) = %v, %v; want %s", in, c, err, want)
		}
	}
	for _, bad := range []string{"", "red", "#12345", "#gggggg"} {
		if _, err := ParseColor(bad); err == nil {
			t.Errorf("%q: expected error", bad)
		}
	}
}

func TestPresetsAreValid(t *testing.T) {
	for _, name := range ThemeNames() {
		s, _ := Preset(name)
		if err := s.Validate(); err != nil {
			t.Errorf("preset %s: %v", name, err)
		}
	}
	if d, _ := Preset("dark"); d.isLight() {
		t.Error("dark preset must use the dark Fyne variant")
	}
	if l, _ := Preset("light"); !l.isLight() {
		t.Error("light preset must use the light Fyne variant")
	}
}

func writeTheme(t *testing.T, body string) string {
	p := filepath.Join(t.TempDir(), "theme.json")
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoadStyleInheritsFromExtends(t *testing.T) {
	p := writeTheme(t, `{"extends":"light","key_border":"#ff0000","key_border_width":3}`)
	s, err := LoadStyle(p)
	if err != nil {
		t.Fatal(err)
	}
	light, _ := Preset("light")
	if s.KeyBorder.String() != "#ff0000" || s.KeyBorderWidth != 3 {
		t.Errorf("overrides not applied: %+v", s)
	}
	if s.Background != light.Background || s.TapSize != light.TapSize {
		t.Errorf("unset fields should come from the light preset")
	}

	s, err = LoadStyle(writeTheme(t, `{"background":"#000000"}`))
	dark, _ := Preset("dark")
	if err != nil || s.Key != dark.Key {
		t.Errorf("theme without extends should inherit dark: %v", err)
	}
}

func TestLoadStyleAcceptsComments(t *testing.T) {
	s, err := LoadStyle(writeTheme(t, `{
  // softer borders
  "extends": "light",
  "key_border_width": 2, /* px */
}`))
	if err != nil || s.KeyBorderWidth != 2 {
		t.Fatalf("theme with comments/trailing comma: %+v %v", s.KeyBorderWidth, err)
	}
}

func TestLoadStyleRejectsBadFiles(t *testing.T) {
	cases := map[string]string{
		`{"extends":"nope"}`:   "unknown preset",
		`{"keyborder":"#fff"}`: "unknown field",
		`{"key_radius":0.9}`:   "key_radius",
		`{"text":"blue"}`:      "bad color",
		`{"layer_palette":[]}`: "layer_palette",
	}
	for body, want := range cases {
		if _, err := LoadStyle(writeTheme(t, body)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v, want error containing %q", body, err, want)
		}
	}
	if _, err := LoadStyle("/does/not/exist.json"); err == nil {
		t.Error("missing file should fail")
	}
}

func TestLabelOptionsOutliveThemeChange(t *testing.T) {
	test.NewApp()
	type look struct {
		tap, hold         float32
		boldTap, boldHold bool
	}
	dark, _ := Preset("dark")
	contrast, _ := Preset("contrast") // has bold tap labels
	own := func(s Style) look { return look{s.TapSize, s.HoldSize, s.BoldTap, s.BoldHold} }
	for _, tc := range []struct {
		opts                LabelOptions
		dark, afterContrast look
	}{
		{LabelOptions{}, own(dark), own(contrast)},
		{LabelOptions{0.4, 0.3, "normal", "bold"}, look{0.4, 0.3, false, true}, look{0.4, 0.3, false, true}},
		{LabelOptions{TapWeight: "bold"}, look{dark.TapSize, dark.HoldSize, true, false}, own(contrast)},
	} {
		v := newView(state.New(keyboard.Voyager), Options{Style: dark, Labels: tc.opts})
		check := func(when string, want look) {
			t.Helper()
			v.refresh()
			k := v.caps[0]
			if got := (look{v.st.TapSize, v.st.HoldSize, k.tap.TextStyle.Bold, k.hold.TextStyle.Bold}); got != want {
				t.Errorf("%+v, %s: got %+v, want %+v", tc.opts, when, got, want)
			}
		}
		check("at the start", tc.dark)
		v.setStyle(contrast)
		check("after a theme change", tc.afterContrast)
	}
}

func TestKeyTypeColors(t *testing.T) {
	test.NewApp()
	on, _ := Preset("dark")
	off := on
	off.KeyTypes = false
	dual := state.KeyView{Kind: layout.KindDual}
	for _, tc := range []struct {
		name string
		key  state.KeyView
		want Color
		off  Color // with key_types false
	}{
		{"plain", state.KeyView{}, on.Key, on.Key},
		{"modifier", state.KeyView{Kind: layout.KindModifier}, on.KeyModifier, on.Key},
		{"dual", dual, on.KeyDual, on.Key},
		{"macro", state.KeyView{Kind: layout.KindMacro}, on.KeyMacro, on.Key},
		{"lighting", state.KeyView{Kind: layout.KindLighting}, on.KeyLighting, on.Key},
		{"custom", state.KeyView{Kind: layout.KindCustom}, on.KeyCustom, on.Key},
		{"layer key", state.KeyView{LayerSwitch: true}, on.KeyLayer, on.KeyLayer},
		{"renamed layer key", state.KeyView{Kind: layout.KindCustom, LayerSwitch: true}, on.KeyLayer, on.KeyLayer},
		{"dual layer key", state.KeyView{Kind: dual.Kind, LayerSwitch: true}, on.KeyDual, on.KeyLayer},
		{"transparent dual layer key", state.KeyView{Kind: dual.Kind, LayerSwitch: true, Transparent: true}, on.Key, on.KeyLayer},
		{"transparent", state.KeyView{Kind: dual.Kind, Transparent: true}, on.Key, on.Key},
		{"held", state.KeyView{Kind: dual.Kind, Pressed: true}, on.KeyPressed, on.KeyPressed},
	} {
		for _, c := range []struct {
			st   *Style
			want Color
		}{{&on, tc.want}, {&off, tc.off}} {
			k := newKeyCap(c.st)
			k.set(tc.key, nil, 0, "")
			if k.bg.FillColor != c.want.NRGBA {
				t.Errorf("%s, key_types %v: got %v, want %v", tc.name, c.st.KeyTypes, k.bg.FillColor, c.want)
			}
		}
	}
}
