package gui

import (
	"slices"
	"testing"

	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"zsaview/internal/keyboard"
	"zsaview/internal/layout"
	"zsaview/internal/state"
)

func TestLayerButtonsFollowReloadedLayout(t *testing.T) {
	test.NewApp()
	st, _ := Preset("dark")
	store := state.New(keyboard.Voyager)
	v := newView(store, Options{Style: st, SplitGap: keyboard.DefaultSplitGap})
	show := func(titles ...string) []string {
		l := &layout.Layout{}
		for i, title := range titles {
			l.Layers = append(l.Layers, layout.Layer{Title: title, Position: i})
		}
		store.SetLayout(l, "test")
		v.refresh()
		var labels []string
		for _, o := range v.chips.Objects {
			labels = append(labels, o.(*widget.Button).Text)
		}
		return labels
	}

	show("Base", "Nav")
	if got, want := show("Base", "Symbols"), []string{"0 Base", "1 Symbols"}; !slices.Equal(got, want) {
		t.Errorf("after a rename: buttons = %q, want %q", got, want)
	}

	v.preview = 1
	show("Base")
	if want := "0 · Base"; v.layer.Text != want {
		t.Errorf("after removing the previewed layer: header = %q, want %q", v.layer.Text, want)
	}
}

func TestHeatmapTintsKeysAndKeepsLabels(t *testing.T) {
	test.NewApp()
	for _, theme := range ThemeNames() {
		st, _ := Preset(theme)
		store := state.New(keyboard.Voyager)
		v := newView(store, Options{Style: st, SplitGap: keyboard.DefaultSplitGap})
		store.AddTotals(map[state.HeatKey]int{{Layout: "unknown", Key: 0}: 1000, {Layout: "unknown", Key: 1}: 30})
		v.refresh()
		if got := v.caps[0].bg.FillColor; got != st.Key.NRGBA {
			t.Errorf("%s: key tinted while the heatmap is hidden: %v", theme, got)
		}
		label := v.caps[0].tap.Text

		v.opts.Heatmap.Visible = true
		v.refresh()
		if got := v.caps[0].bg.FillColor; got != st.Heat.NRGBA {
			t.Errorf("%s: most used key = %v, want %v", theme, got, st.Heat)
		}
		if got := v.caps[1].bg.FillColor; got == st.Heat.NRGBA || got == st.Key.NRGBA {
			t.Errorf("%s: less used key = %v, want something in between", theme, got)
		}
		if got := v.caps[2].bg.FillColor; got != st.Key.NRGBA {
			t.Errorf("%s: unused key = %v, want the theme's color", theme, got)
		}
		if got := v.caps[0].tap.Text; got != label || got == "" {
			t.Errorf("%s: label changed from %q to %q", theme, label, got)
		}

		store.Key(0, 1, true) // hold k00
		v.refresh()
		if got := v.caps[0].bg.FillColor; got != st.KeyPressed.NRGBA {
			t.Errorf("%s: held key = %v, want the theme's highlight", theme, got)
		}
	}
}
