package gui

import (
	"math"
	"slices"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"zsaview/internal/keyboard"
	"zsaview/internal/state"
)

func TestHeatLevels(t *testing.T) {
	totals := []int{0, 1, 100, 100, 10000}
	for scale, want := range map[string][]float64{
		HeatSqrt:   {0, 0.01, 0.1, 0.1, 1},
		"":         {0, 0.01, 0.1, 0.1, 1},
		HeatLinear: {0, 0.0001, 0.01, 0.01, 1},
		HeatLog:    {0, 0.0753, 0.5011, 0.5011, 1},
		HeatRank:   {0, 1.0 / 3, 2.0 / 3, 2.0 / 3, 1},
	} {
		got := heatLevels(scale, totals)
		if !slices.EqualFunc(got, want, func(a, b float64) bool { return math.Abs(a-b) < 1e-4 }) {
			t.Errorf("%q: got %v, want %v", scale, got, want)
		}
	}
	for _, scale := range HeatScales {
		if got := heatLevels(scale, []int{0, 0}); !slices.Equal(got, []float64{0, 0}) {
			t.Errorf("%s: nothing pressed yet: got %v", scale, got)
		}
	}
}

func TestHeatmapUpdate(t *testing.T) {
	o, changes, err := HeatmapOptions{Scale: HeatSqrt}.Update("toggle scale=log style=bar")
	if want := (HeatmapOptions{Visible: true, Scale: HeatLog, Style: HeatBar}); err != nil || o != want {
		t.Errorf("got %+v, %v", o, err)
	}
	if len(changes) != 3 || changes["heatmap-visible"] != true || changes["heatmap-scale"] != "log" ||
		changes["heatmap-style"] != "bar" {
		t.Errorf("changes to save = %v", changes)
	}
	if _, changes, _ = o.Update("scale=rank"); len(changes) != 1 {
		t.Errorf("only what changed should be saved, got %v", changes)
	}
	for _, bad := range []string{"scale=cube", "style=", "scale", "colour=red", "show scale=cube"} {
		if _, _, err := o.Update(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestHeatmapBarKeepsKeyColors(t *testing.T) {
	test.NewApp()
	st, _ := Preset("dark")
	store := state.New(keyboard.Voyager)
	v := newView(store, Options{Style: st, SplitGap: keyboard.DefaultSplitGap,
		Heatmap: HeatmapOptions{Visible: true, Style: HeatBar, Scale: HeatLinear}})
	store.AddTotals(map[state.HeatKey]int{{Layout: "unknown", Key: 0}: 100, {Layout: "unknown", Key: 1}: 50})
	v.board.Resize(fyne.NewSize(960, 400))
	v.refresh()
	full, half, unused := v.caps[0], v.caps[1], v.caps[2]
	for i, k := range []*keyCap{full, half, unused} {
		test.WidgetRenderer(k).Refresh()
		if k.bg.FillColor != st.Key.NRGBA || k.tap.Color != st.Text.NRGBA {
			t.Errorf("key %d changed its colors", i)
		}
	}
	if full.bar.Hidden || half.bar.Hidden || !unused.bar.Hidden {
		t.Error("used keys should have a bar, unused ones none")
	}
	if a, b := full.bar.Size().Width, half.bar.Size().Width; math.Abs(float64(a-2*b)) > 0.1 {
		t.Errorf("bar lengths %g and %g, want 2:1", a, b)
	}
	if end := full.bar.Position().Y + full.bar.Size().Height; end > full.Size().Height {
		t.Errorf("bar ends at %g, below the key (%g)", end, full.Size().Height)
	}

	v.opts.Heatmap.Visible = false
	v.refresh()
	if test.WidgetRenderer(full).Refresh(); !full.bar.Hidden {
		t.Error("bar still visible after hiding the heatmap")
	}
}

func TestHeatmapMenuMarksCurrentChoice(t *testing.T) {
	st, _ := Preset("dark")
	tr := &tray{v: &view{store: state.New(keyboard.Voyager), st: &st}}
	checked := func() (labels []string) {
		for _, it := range tr.heatmapMenu().ChildMenu.Items {
			if it.Checked {
				labels = append(labels, it.Label)
			}
		}
		return labels
	}
	if got, want := checked(), []string{"Tint keys", "Square root"}; !slices.Equal(got, want) {
		t.Errorf("defaults: checked %q, want %q", got, want)
	}
	tr.v.opts.Heatmap = HeatmapOptions{Visible: true, Style: HeatBar, Scale: HeatRank}
	if got, want := checked(), []string{"Show", "Bars", "Rank"}; !slices.Equal(got, want) {
		t.Errorf("checked %q, want %q", got, want)
	}
}
