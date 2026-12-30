package gui

import (
	"bytes"
	"slices"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"
	"github.com/go-text/typesetting/font"

	"zsaview/internal/keyboard"
	"zsaview/internal/layout"
	"zsaview/internal/state"
)

type fakeCmap map[rune]bool

func (c fakeCmap) Iter() font.CmapIter            { return nil }
func (c fakeCmap) Lookup(r rune) (font.GID, bool) { return 1, c[r] }

func fakeFace(icons ...string) *font.Face {
	c := fakeCmap{}
	for _, s := range icons {
		for _, r := range s {
			c[r] = true
		}
	}
	return font.NewFace(&font.Font{Cmap: c})
}

func iconFont() Font {
	var all []string
	for _, icon := range defaultIcons {
		all = append(all, icon)
	}
	return Font{faces: []*font.Face{fakeFace(all...)}}
}

func TestKeyIcons(t *testing.T) {
	test.NewApp()
	act := func(code string) *layout.Action { return &layout.Action{Code: code} }
	keys := []layout.Key{
		{Tap: act("KC_SPACE"), Hold: act("KC_LEFT_SHIFT")},
		{Tap: act("KC_ENTER"), CustomLabel: "Enter"},
		{Tap: &layout.Action{Code: "KC_SPACE", Modifiers: &layout.Modifiers{LeftCtrl: true}}},
		{Tap: act("KC_V"), Hold: act("MEH_T")},
		{Tap: act("KC_PGUP"), Hold: act("KC_HYPR")},
	}
	store := state.New(keyboard.Voyager)
	store.SetLayout(&layout.Layout{Layers: []layout.Layer{{Keys: keys}}}, "test")
	space, shift := defaultIcons["Space"], defaultIcons["Shift"]

	type labels [5][2]string // tap and hold
	text := labels{{"Space", "Shift"}, {"Enter"}, {"Ctrl+Space"}, {"V", "Meh"}, {"PgUp", "Hyper"}}
	icons := labels{{space, shift}, {"Enter"}, {"Ctrl+Space"}, {"V", defaultIcons["Meh"]}, {"PgUp", defaultIcons["Hyper"]}}
	custom := icons
	custom[0], custom[3][1], custom[4] = [2]string{"␣", "Shift"}, "M", [2]string{"⇞", "H"}

	overrides := map[string]string{"space": "␣", "Shift": "", "Meh": "M", "Hyper": "H", "PgUp": "⇞"}
	regularOnly := iconFont()
	regularOnly.faces = append(regularOnly.faces, fakeFace())
	for _, tc := range []struct {
		name  string
		icons KeyIcons
		font  Font
		want  labels
	}{
		{"icon font", KeyIcons{Enabled: true}, iconFont(), icons},
		{"built-in font", KeyIcons{Enabled: true}, Font{}, text},
		{"custom icons, built-in font", KeyIcons{Enabled: true, Custom: map[string]string{"Space": "␣", "Meh": "\U000F0001"}},
			Font{}, labels{{"␣", "Shift"}, text[1], text[2], text[3], text[4]}},
		{"bold face without icons", KeyIcons{Enabled: true}, regularOnly, text},
		{"custom icons", KeyIcons{Enabled: true, Custom: overrides}, iconFont(), custom},
		{"disabled", KeyIcons{Custom: overrides}, iconFont(), text},
	} {
		st, _ := Preset("dark")
		v := newView(store, Options{Style: st, SplitGap: keyboard.DefaultSplitGap, KeyIcons: tc.icons, Font: tc.font})
		v.refresh()
		var got labels
		for i := range got {
			got[i] = [2]string{v.caps[i].tap.Text, v.caps[i].holdLabel}
		}
		if got != tc.want {
			t.Errorf("%s:\n got %q\nwant %q", tc.name, got, tc.want)
		}
	}
	if _, stored := store.Keys(0); stored[0].Tap != "Space" || stored[3].Hold != "Meh" {
		t.Errorf("the CLI must keep the text labels: %+v", stored[0])
	}
}

// Icons wider than their advance would be cut off.
func TestFitIcon(t *testing.T) {
	face, err := font.ParseTTF(bytes.NewReader(theme.DefaultTextItalicFont().Content()))
	if err != nil {
		t.Fatal(err)
	}
	f := Font{faces: []*font.Face{face}}
	if got := f.fitIcon("a"); got != (icon{text: "a"}) {
		t.Errorf("a fits its space, but got %+v", got)
	}
	got := f.fitIcon("f") // leans out of its space on the right
	if got.text != "f " {
		t.Fatalf("got %q, want room added", got.text)
	}
	g, _ := face.NominalGlyph('f')
	blank, _ := face.NominalGlyph(' ')
	e, _ := face.GlyphExtents(g)
	middle := (face.HorizontalAdvance(g) + face.HorizontalAdvance(blank)) / 2
	center := e.XBearing + e.Width/2 + got.shift*float32(face.Upem())
	if d := center - middle; d < -1 || d > 1 {
		t.Errorf("drawn %g units off center", d)
	}
}

func TestSwitchKeyIcons(t *testing.T) {
	test.NewApp()
	store := state.New(keyboard.Voyager)
	store.SetLayout(&layout.Layout{Layers: []layout.Layer{{Keys: []layout.Key{
		{Tap: &layout.Action{Code: "KC_SPACE"}}}}}}, "test")
	st, _ := Preset("dark")
	v := newView(store, Options{Style: st, SplitGap: keyboard.DefaultSplitGap,
		KeyIcons: KeyIcons{Enabled: true, Custom: map[string]string{"Space": "␣"}}})
	tr := &tray{app: &fakeTrayApp{}, v: v,
		visible: func() bool { return true }, theme: func() string { return "dark" }}
	for _, on := range []bool{false, true} {
		v.showKeyIcons(on)
		tr.update()
		want := "Space"
		if on {
			want = "␣" // still the custom icon
		}
		if got := v.caps[0].tap.Text; got != want {
			t.Errorf("icons %v: key shows %q, want %q", on, got, want)
		}
		i := slices.IndexFunc(tr.root.Items, func(it *fyne.MenuItem) bool { return it.Label == "Key icons" })
		if i < 0 || tr.root.Items[i].Checked != on {
			t.Errorf("icons %v: menu item missing or wrong", on)
		}
	}
}

func TestKeyIconsFollowFont(t *testing.T) {
	test.NewApp()
	store := state.New(keyboard.Voyager)
	store.SetLayout(&layout.Layout{Layers: []layout.Layer{{Keys: []layout.Key{
		{Tap: &layout.Action{Code: "KC_SPACE"}}}}}}, "test")
	st, _ := Preset("dark")
	v := newView(store, Options{Style: st, SplitGap: keyboard.DefaultSplitGap, KeyIcons: KeyIcons{Enabled: true}})
	for _, tc := range []struct {
		font Font
		want string
	}{{iconFont(), defaultIcons["Space"]}, {Font{}, "Space"}} {
		v.setFont(tc.font)
		v.setStyle(st)
		if got := v.caps[0].tap.Text; got != tc.want {
			t.Errorf("got %q, want %q", got, tc.want)
		}
	}
}

func TestSecondLabel(t *testing.T) {
	icons := KeyIcons{Enabled: true, Custom: map[string]string{"Tab": "⇥"}}.resolve(Font{})
	for _, tc := range []struct{ hold, doubleTap, want string }{
		{"", "", ""},
		{"Shift", "", "Shift"},
		{"", ")", ")²"},
		{"", "Tab", "⇥²"},
		{"Shift", ")", "Shift"},
	} {
		_, got := icons.labels(state.KeyView{Tap: "(", Hold: tc.hold, DoubleTap: tc.doubleTap})
		if got.text != tc.want {
			t.Errorf("hold %q, double tap %q: got %q, want %q", tc.hold, tc.doubleTap, got.text, tc.want)
		}
	}
}
