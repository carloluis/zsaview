package gui

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log"
	"math"
	"strconv"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"

	"zsaview/internal/keyboard"
	"zsaview/internal/state"
)

var (
	trayScales  = []float64{0.6, 0.8, 1, 1.25, 1.5, 2}
	trayBgs     = []float64{0, 0.3, 0.6, 0.85, 1}
	trayFades   = []time.Duration{0, 3 * time.Second, 5 * time.Second, 10 * time.Second}
	trayNoColor = color.NRGBA{R: 0x8a, G: 0x8f, B: 0x98, A: 0xff}
	trayGaps    = []float64{0, 0.5, 1, 2, 3, keyboard.DefaultSplitGap}
)

// tray is the menu bar icon: it shows the current layer and exposes the same
// actions as the CLI. All methods must run on the Fyne main goroutine.
type tray struct {
	app          desktop.App
	v            *view
	handle       func(action, arg string) error
	applyOverlay func(OverlayUpdate) error
	visible      func() bool
	theme        func() string

	// root is updated in place: Fyne re-applies the first menu it was given
	// once the status item exists, which must not restore stale entries.
	root *fyne.Menu

	iconLayer int
	iconColor color.NRGBA
	hasIcon   bool
}

func (t *tray) update() {
	snap := t.v.store.Snapshot()
	c, ok := swatchColor(t.v.opts.Swatch, snap.Layer.Index, snap.Layer.Color, t.v.opts.LayerColors, t.v.st.LayerPalette)
	if !ok {
		c = trayNoColor
	}
	iconLayer := snap.Layer.Index
	if !snap.Device.Paired { // the last known layer may be out of date
		iconLayer, c = -1, trayNoColor
	}
	if t.root == nil {
		t.root = fyne.NewMenu("zsaview")
	}
	t.root.Items = t.menuItems(snap)
	t.app.SetSystemTrayMenu(t.root)
	if !t.hasIcon || t.iconLayer != iconLayer || t.iconColor != c {
		t.hasIcon, t.iconLayer, t.iconColor = true, iconLayer, c
		t.app.SetSystemTrayIcon(fyne.NewStaticResource("layer.png", layerIcon(iconLayer, c)))
	}
}

func (t *tray) item(label string, checked bool, f func() error) *fyne.MenuItem {
	it := fyne.NewMenuItem(label, func() {
		fyne.Do(func() {
			if err := f(); err != nil {
				log.Printf("tray: %v", err)
			}
			t.update()
		})
	})
	it.Checked = checked
	return it
}

func (t *tray) setOverlay(f func(u *OverlayUpdate)) func() error {
	return func() error {
		var u OverlayUpdate
		f(&u)
		return t.applyOverlay(u)
	}
}

func submenu(label string, items ...*fyne.MenuItem) *fyne.MenuItem {
	it := fyne.NewMenuItem(label, nil)
	it.ChildMenu = fyne.NewMenu(label, items...)
	return it
}

// problems describes what keeps the live layout from working, if anything.
// The overlay has no status line, so the menu is where these errors show.
func problems(snap state.Snapshot) []string {
	var out []string
	if !snap.Device.Paired {
		out = append(out, "Keyboard: "+snap.Device.Status)
	}
	if snap.Layout.Error != "" {
		out = append(out, "Layout: "+snap.Layout.Error)
	}
	if snap.Heatmap.Error != "" {
		out = append(out, "Heatmap: "+strings.ReplaceAll(snap.Heatmap.Error, "\n", "; "))
	}
	return out
}

func (t *tray) menuItems(snap state.Snapshot) []*fyne.MenuItem {
	layer := snap.Layer
	name := layer.Title
	if name == "" {
		name = fmt.Sprintf("Layer %d", layer.Index)
	}
	head := fyne.NewMenuItem(fmt.Sprintf("%d · %s", layer.Index, name), nil)
	head.Disabled = true

	overlay := t.v.opts.Overlay.Enabled
	label := "Show window"
	if overlay {
		label = "Show overlay"
	}
	items := []*fyne.MenuItem{head}
	for _, p := range problems(snap) {
		if r := []rune(p); len(r) > 80 { // keep the menu from getting very wide
			p = string(r[:80]) + "…"
		}
		it := fyne.NewMenuItem("⚠ "+p, nil)
		it.Disabled = true
		items = append(items, it)
	}
	items = append(items,
		fyne.NewMenuItemSeparator(),
		t.item(label, t.visible(), func() error { return t.handle("toggle", "") }),
		t.item("Overlay mode", overlay, func() error { return t.handle("mode", "toggle") }),
		t.item("Private mode", snap.Private, func() error {
			t.v.store.SetPrivate(!snap.Private)
			return nil
		}),
		t.heatmapMenu(),
		t.item("Key icons", t.v.opts.KeyIcons.Enabled, func() error { return t.handle("key-icons", "") }))

	var themes []*fyne.MenuItem
	for _, n := range ThemeNames() {
		themes = append(themes, t.item(n, n == t.theme(), func() error { return t.handle("theme", n) }))
	}
	items = append(items, submenu("Theme", themes...))

	var gaps []*fyne.MenuItem
	for _, g := range trayGaps {
		label := strconv.FormatFloat(g, 'f', -1, 64)
		gaps = append(gaps, t.item(label, t.v.opts.SplitGap == g, func() error { return t.handle("gap", label) }))
	}
	items = append(items, submenu("Split gap", gaps...))

	if overlay {
		o := t.v.opts.Overlay
		var pos []*fyne.MenuItem
		for _, n := range OverlayPositionNames {
			p := overlayPositions[n]
			pos = append(pos, t.item(n, o.PosX == p[0] && o.PosY == p[1],
				t.setOverlay(func(u *OverlayUpdate) { u.PosX, u.PosY = &p[0], &p[1] })))
		}
		var scales []*fyne.MenuItem
		for _, s := range trayScales {
			scales = append(scales, t.item(strconv.FormatFloat(s, 'f', -1, 64)+"×", math.Abs(o.Scale-s) < 1e-9,
				t.setOverlay(func(u *OverlayUpdate) { u.Scale = &s })))
		}
		var bgs []*fyne.MenuItem
		for _, b := range trayBgs {
			bgs = append(bgs, t.item(strconv.FormatFloat(b*100, 'f', -1, 64)+"%", math.Abs(o.BgAlpha-b) < 1e-9,
				t.setOverlay(func(u *OverlayUpdate) { u.BgAlpha = &b })))
		}
		var fades []*fyne.MenuItem
		for _, d := range trayFades {
			l := "Never"
			if d > 0 {
				l = d.String()
			}
			fades = append(fades, t.item(l, o.Fade == d, t.setOverlay(func(u *OverlayUpdate) { u.Fade = &d })))
		}
		follow, showName, showSwatch := !o.Follow, !o.ShowName, !o.ShowSwatch
		items = append(items, fyne.NewMenuItemSeparator(),
			submenu("Position", pos...),
			submenu("Scale", scales...),
			submenu("Backdrop", bgs...),
			submenu("Auto-hide", fades...),
			t.item("Follow focused app", o.Follow, t.setOverlay(func(u *OverlayUpdate) { u.Follow = &follow })),
			t.item("Show layer name", o.ShowName, t.setOverlay(func(u *OverlayUpdate) { u.ShowName = &showName })),
			t.item("Show layer colour", o.ShowSwatch, t.setOverlay(func(u *OverlayUpdate) { u.ShowSwatch = &showSwatch })))
	}
	items = append(items, fyne.NewMenuItemSeparator(),
		t.item("Reset to config", false, func() error { return t.handle("reset", "") }))
	// Fyne only appends its own Quit after building the menu, so it never shows.
	quit := t.item("Quit", false, func() error { return t.handle("quit", "") })
	quit.IsQuit = true
	return append(items, fyne.NewMenuItemSeparator(), quit)
}

func (t *tray) heatmapMenu() *fyne.MenuItem {
	o := t.v.opts.Heatmap
	set := func(change string) func() error {
		return func() error { return t.handle("heatmap", change) }
	}
	items := []*fyne.MenuItem{t.item("Show", o.Visible, set("toggle")), fyne.NewMenuItemSeparator()}
	for i, s := range HeatStyles {
		items = append(items, t.item([]string{"Tint keys", "Bars"}[i],
			o.Style == s || o.Style == "" && i == 0, set("style="+s)))
	}
	items = append(items, fyne.NewMenuItemSeparator())
	for i, s := range HeatScales {
		items = append(items, t.item([]string{"Square root", "Linear", "Logarithmic", "Rank"}[i],
			o.Scale == s || o.Scale == "" && i == 0, set("scale="+s)))
	}
	return submenu("Heatmap", items...)
}

// digits is a 3x5 bitmap font, row-major, '#' = set.
var digits = [10]string{
	"###" + "#.#" + "#.#" + "#.#" + "###",
	".#." + "##." + ".#." + ".#." + "###",
	"###" + "..#" + "###" + "#.." + "###",
	"###" + "..#" + "###" + "..#" + "###",
	"#.#" + "#.#" + "###" + "..#" + "..#",
	"###" + "#.." + "###" + "..#" + "###",
	"###" + "#.." + "###" + "#.#" + "###",
	"###" + "..#" + "..#" + "..#" + "..#",
	"###" + "#.#" + "###" + "#.#" + "###",
	"###" + "#.#" + "###" + "..#" + "###",
}

const dash = "..." + "..." + "###" + "..." + "..."

// layerIcon renders a rounded square in the layer colour with the layer
// number on it, or a dash if layer is negative. macOS draws tray icons at
// 16pt, so 32px is 1:1 on Retina.
func layerIcon(layer int, bg color.NRGBA) []byte {
	const size, radius, cell, gap = 32, 7, 4, 4
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			dx := math.Max(math.Max(radius-float64(x)-0.5, float64(x)+0.5-(size-radius)), 0)
			dy := math.Max(math.Max(radius-float64(y)-0.5, float64(y)+0.5-(size-radius)), 0)
			if dx*dx+dy*dy <= radius*radius {
				img.SetNRGBA(x, y, bg)
			}
		}
	}
	fg := textOn(bg)
	s := strconv.Itoa(layer)
	if layer < 0 {
		s = "-"
	} else if len(s) > 2 {
		s = "99"
	}
	w := len(s)*3*cell + (len(s)-1)*gap
	x0, y0 := (size-w)/2, (size-5*cell)/2
	for i, ch := range s {
		glyph := dash
		if ch != '-' {
			glyph = digits[ch-'0']
		}
		for k, on := range glyph {
			if on != '#' {
				continue
			}
			gx := x0 + i*(3*cell+gap) + (k%3)*cell
			gy := y0 + (k/3)*cell
			for yy := 0; yy < cell; yy++ {
				for xx := 0; xx < cell; xx++ {
					img.SetNRGBA(gx+xx, gy+yy, fg)
				}
			}
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}
