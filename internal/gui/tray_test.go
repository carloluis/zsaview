package gui

import (
	"bytes"
	"errors"
	"image/color"
	"image/png"
	"slices"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/test"

	"zsaview/internal/keyboard"
	"zsaview/internal/state"
)

func TestLayerIconIsDecodablePNG(t *testing.T) {
	for _, layer := range []int{0, 7, 12, 123, -1} {
		img, err := png.Decode(bytes.NewReader(layerIcon(layer, color.NRGBA{R: 0x5e, G: 0x81, B: 0xac, A: 0xff})))
		if err != nil {
			t.Fatalf("layer %d: %v", layer, err)
		}
		if b := img.Bounds(); b.Dx() != 32 || b.Dy() != 32 {
			t.Fatalf("layer %d: unexpected size %v", layer, b)
		}
	}
}

type fakeTrayApp struct {
	desktop.App
	menus []*fyne.Menu
	icon  []byte
}

func (f *fakeTrayApp) SetSystemTrayMenu(m *fyne.Menu)    { f.menus = append(f.menus, m) }
func (f *fakeTrayApp) SetSystemTrayIcon(r fyne.Resource) { f.icon = r.Content() }

// Fyne holds on to the first menu and re-applies it when the status item appears.
func TestTrayUpdateKeepsFirstMenuCurrent(t *testing.T) {
	app := &fakeTrayApp{}
	st, _ := Preset("dark")
	visible := true
	tr := &tray{app: app, v: &view{store: state.New(keyboard.Voyager), st: &st},
		visible: func() bool { return visible }, theme: func() string { return "dark" }}
	tr.update()
	first := app.menus[0]
	visible = false
	tr.update()

	if last := first.Items[len(first.Items)-1]; !last.IsQuit || last.Action == nil {
		t.Fatalf("menu must end with a working Quit item, got %q", last.Label)
	}
	for _, it := range first.Items {
		if it.Label == "Show window" {
			if it.Checked {
				t.Fatal("first menu still shows the window as visible")
			}
			return
		}
	}
	t.Fatal("no \"Show window\" item")
}

func TestTrayShowsProblems(t *testing.T) {
	app := &fakeTrayApp{}
	st, _ := Preset("dark")
	store := state.New(keyboard.Voyager)
	tr := &tray{app: app, v: &view{store: store, st: &st},
		visible: func() bool { return true }, theme: func() string { return "dark" }}
	warnings := func() []string {
		tr.update()
		var out []string
		for _, it := range tr.root.Items {
			if strings.HasPrefix(it.Label, "⚠") {
				if !it.Disabled {
					t.Errorf("%q should not be clickable", it.Label)
				}
				out = append(out, it.Label)
			}
		}
		return out
	}

	store.UpdateDevice(func(d *state.Device) { d.Status = "disconnected: cannot open keyboard" })
	if got := warnings(); len(got) != 1 || got[0] != "⚠ Keyboard: disconnected: cannot open keyboard" {
		t.Errorf("offline: warnings = %q", got)
	}
	offline := app.icon

	store.UpdateDevice(func(d *state.Device) { d.Connected, d.Paired, d.Status = true, true, "connected" })
	if got := warnings(); len(got) != 0 {
		t.Errorf("connected: warnings = %q", got)
	}
	if bytes.Equal(offline, app.icon) {
		t.Error("icon looks the same with and without a keyboard")
	}

	store.SetHeatmap(state.Heatmap{Error: "a: bad\nb: bad"})
	if got := warnings(); len(got) != 1 || got[0] != "⚠ Heatmap: a: bad; b: bad" {
		t.Errorf("heatmap error: warnings = %q", got)
	}
	store.SetHeatmap(state.Heatmap{})

	store.SetLayoutError(errors.New(strings.Repeat("é", 500)))
	got := warnings()
	if len(got) != 1 || !strings.HasPrefix(got[0], "⚠ Layout: é") {
		t.Fatalf("layout error: warnings = %q", got)
	}
	if n := len([]rune(got[0])); n > 100 {
		t.Errorf("label is %d characters long, too wide for a menu", n)
	}
}

func TestPrivateModeIsVisible(t *testing.T) {
	test.NewApp()
	st, _ := Preset("dark")
	store := state.New(keyboard.Voyager)
	v := newView(store, Options{Style: st, SplitGap: keyboard.DefaultSplitGap})
	tr := &tray{app: &fakeTrayApp{}, v: v,
		visible: func() bool { return true }, theme: func() string { return "dark" }}
	for _, on := range []bool{true, false} {
		store.SetPrivate(on)
		v.refresh()
		tr.update()
		if got := strings.Contains(v.layer.Text, "private"); got != on {
			t.Errorf("private %v: header = %q", on, v.layer.Text)
		}
		i := slices.IndexFunc(tr.root.Items, func(it *fyne.MenuItem) bool { return it.Label == "Private mode" })
		if i < 0 || tr.root.Items[i].Checked != on {
			t.Errorf("private %v: menu item missing or wrong", on)
		}
	}
}

func TestTrayMenuFollowsMode(t *testing.T) {
	st, _ := Preset("dark")
	v := &view{store: state.New(keyboard.Voyager), st: &st}
	tr := &tray{app: &fakeTrayApp{}, v: v,
		visible: func() bool { return true }, theme: func() string { return "dark" }}
	for _, overlay := range []bool{false, true, false} {
		v.opts.Overlay.Enabled = overlay
		tr.update()
		for _, it := range tr.root.Items {
			if it.Label == "Overlay mode" && it.Checked != overlay {
				t.Errorf("overlay %v: mode item checked = %v", overlay, it.Checked)
			}
		}
		if got := slices.ContainsFunc(tr.root.Items, func(it *fyne.MenuItem) bool { return it.Label == "Position" }); got != overlay {
			t.Errorf("overlay %v: overlay settings in the menu = %v", overlay, got)
		}
	}
}
