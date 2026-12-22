package gui

import (
	"bytes"
	"image/color"
	"image/png"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"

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
}

func (f *fakeTrayApp) SetSystemTrayMenu(m *fyne.Menu)  { f.menus = append(f.menus, m) }
func (f *fakeTrayApp) SetSystemTrayIcon(fyne.Resource) {}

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
