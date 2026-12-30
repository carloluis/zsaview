// Package gui renders the live keyboard with Fyne.
package gui

import (
	"encoding/json"
	"errors"
	"fmt"
	"image/color"
	"log"
	"os"
	"os/signal"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"zsaview/internal/keyboard"
	"zsaview/internal/layout"
	"zsaview/internal/state"
)

func rgb(v uint32) color.NRGBA {
	return color.NRGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 0xff}
}

// parseHex parses Oryx colors like "#ff8800"; ok is false for empty/invalid.
func parseHex(s string) (color.NRGBA, bool) {
	s = strings.TrimPrefix(s, "#")
	if len(s) != 6 {
		return color.NRGBA{}, false
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return color.NRGBA{}, false
	}
	return rgb(uint32(v)), true
}

type Options struct {
	OnTop       bool
	Socket      string
	Swatch      string // one of SwatchModes; empty = palette
	LayerColors map[int]color.NRGBA
	Overlay     OverlayOptions
	Style       Style
	Font        Font
	KeyIcons    KeyIcons
	HoldSize    float64 // replaces the Style's, also after a theme change; 0 keeps it
	SplitGap    float64 // key units between the halves; keyboard.DefaultSplitGap is the physical layout
	ThemeName   string  // preset name or file the Style came from; "" if inline
	Heatmap     HeatmapOptions
	Tray        bool // show a menu bar icon with the current layer and a control menu
	// Control, if set, receives a handler for UI actions requested over the
	// CLI: show, hide, toggle, quit, mode (arg: see parseMode), theme (arg: preset name or file), font
	// (arg: family name or file), gap (arg: split gap in key units), heatmap
	// (arg: see HeatmapOptions.Update), key-icons (switches them on or off), reset.
	Control func(handler func(action, arg string) error)
	// Save, if set, keeps live changes for the next start. Keys are `run`
	// flag names.
	Save func(changes map[string]any) error
	// Reset, if set, discards the saved changes and returns the options as
	// they are without them.
	Reset func() (Options, error)
}

// ValidateSplitGap checks a split gap given in key units.
func ValidateSplitGap(gap float64) error {
	if !(gap >= 0 && gap <= keyboard.MaxSplitGap) { // also rejects NaN
		return fmt.Errorf("split gap must be within 0..%g", keyboard.MaxSplitGap)
	}
	return nil
}

// appTheme follows the Style's light/dark variant for Fyne widgets. In
// overlay mode the window background is transparent.
type appTheme struct {
	fyne.Theme
	light         bool
	transparentBg bool
	font          Font
}

// Font keeps the built-in monospace (status line) and symbol fonts. Glyphs a
// custom font lacks still fall back to the built-in ones.
func (t appTheme) Font(s fyne.TextStyle) fyne.Resource {
	if !s.Monospace && !s.Symbol {
		if s.Bold && t.font.bold != nil {
			return t.font.bold
		}
		if !s.Bold && t.font.regular != nil {
			return t.font.regular
		}
	}
	return t.Theme.Font(s)
}

func (t appTheme) Color(n fyne.ThemeColorName, _ fyne.ThemeVariant) color.Color {
	if t.transparentBg && n == theme.ColorNameBackground {
		return color.Transparent
	}
	v := theme.VariantDark
	if t.light {
		v = theme.VariantLight
	}
	return t.Theme.Color(n, v)
}

var doMain = fyne.Do

// Run shows the window and blocks until it is closed (or SIGINT/SIGTERM).
func Run(store *state.Store, opts Options) {
	if len(opts.Style.LayerPalette) == 0 {
		opts.Style, _ = Preset("dark")
	}
	a := app.NewWithID("io.zsaview")
	curFont := opts.Font

	// The current mode's view, window and fader (nil in window mode).
	var v *view
	var w fyne.Window
	var fade *fader
	// Each mode has its own window, created on first use and then only hidden,
	// so the normal window keeps its size and position.
	windows := map[bool]fyne.Window{} // by Overlay.Enabled
	var hud *fader
	var lastUnit float32  // key unit and board width of the normal window
	var lastWidth float64 // when it was hidden

	setAppTheme := func(s Style, overlay bool) {
		a.Settings().SetTheme(appTheme{Theme: theme.DefaultTheme(), light: s.isLight(),
			transparentBg: overlay, font: curFont})
	}
	// useMode makes the window of o's mode the current one, without showing it.
	useMode := func(o Options) (created bool) {
		overlay := o.Overlay.Enabled
		setAppTheme(o.Style, overlay)
		v = newView(store, o)
		v.refresh()
		w = windows[overlay]
		if created = w == nil; created {
			w = newWindow(a, o)
			windows[overlay] = w
		}
		w.SetContent(v.root)
		fade = nil
		switch {
		case overlay:
			if created {
				hud = &fader{native: newNativeOverlay(w)}
			}
			fade = hud
			fade.opts, fade.visible = o.Overlay, true
			w.Resize(overlaySize(v.geo, o.Overlay))
		case created:
			w.Resize(fyne.NewSize(960*float32(v.geo.Width/store.Geometry().Width), 420))
		case v.geo.Width != lastWidth: // the gap changed in overlay mode
			size := w.Canvas().Size()
			w.Resize(fyne.NewSize(size.Width+lastUnit*float32(v.geo.Width-lastWidth), size.Height))
		}
		return created
	}
	useMode(opts)
	if fade != nil {
		a.Lifecycle().SetOnStarted(func() { setupOverlay(hud, 20) })
	}

	visible := true
	setVisible := func(on bool) {
		visible = on
		if fade != nil {
			fade.setVisible(on)
		} else if on {
			w.Show()
		} else {
			w.Hide()
		}
	}
	setMode := func(overlay bool) {
		if overlay == v.opts.Overlay.Enabled {
			return
		}
		if fade != nil {
			fade.setVisible(false)
			fade.native.leave()
		} else {
			lastUnit, lastWidth = v.keyUnit(), v.geo.Width
			w.Hide()
		}
		o := v.opts
		o.Style = *v.st
		o.Overlay.Enabled = overlay
		created := useMode(o)
		visible = true
		if !overlay || created {
			w.Show()
		}
		if overlay {
			setupOverlay(fade, 20)
			// Reposition once the new size is applied.
			fyne.Do(func() { _ = hud.setOptions(hud.opts) })
		}
	}
	var tr *tray
	curTheme := opts.ThemeName
	fitOverlay := func(o OverlayOptions) {
		w.Resize(overlaySize(v.geo, o))
		// The resize lands after this call; reposition once the new size is applied.
		fyne.Do(func() { _ = fade.native.setOptions(o) })
	}
	setGap := func(gap float64) {
		unit, width := v.keyUnit(), v.geo.Width
		v.setSplitGap(gap)
		if fade != nil {
			fitOverlay(v.opts.Overlay)
		} else {
			// Keep the key size: the window narrows or widens with the gap.
			size := w.Canvas().Size()
			w.Resize(fyne.NewSize(size.Width+unit*float32(v.geo.Width-width), size.Height))
		}
	}
	setOverlay := func(next OverlayOptions) error {
		if err := fade.setOptions(next); err != nil {
			return err
		}
		v.setOverlay(next)
		w.SetContent(v.root)
		fitOverlay(next)
		return nil
	}
	setLook := func(s Style, name string, f Font) {
		curTheme, curFont = name, f
		setAppTheme(s, v.opts.Overlay.Enabled)
		v.setFont(f)
		v.setStyle(s) // also re-measures the labels
	}
	save := func(changes map[string]any) {
		if opts.Save == nil {
			return
		}
		if err := opts.Save(changes); err != nil {
			log.Printf("saving changes: %v", err)
		}
	}
	applyOverlay := func(update OverlayUpdate) error {
		if fade == nil {
			return errors.New("not in overlay mode (switch with 'zsaview mode overlay')")
		}
		next, err := update.Apply(v.opts.Overlay)
		if err != nil {
			return err
		}
		if err = setOverlay(next); err != nil {
			return err
		}
		save(update.Settings(next))
		return nil
	}
	reset := func() error {
		if opts.Reset == nil {
			return errors.New("reset not supported")
		}
		o, err := opts.Reset()
		if err != nil {
			return err
		}
		o.Overlay.Dock = v.opts.Overlay.Dock // fixed at startup
		setMode(o.Overlay.Enabled)
		if fade == nil {
			v.opts.Overlay = o.Overlay // for the next switch
		} else if err := setOverlay(o.Overlay); err != nil {
			return err
		}
		v.opts.Heatmap, v.opts.KeyIcons, v.opts.HoldSize = o.Heatmap, o.KeyIcons, o.HoldSize
		setLook(o.Style, o.ThemeName, o.Font)
		setGap(o.SplitGap)
		return nil
	}
	handle := func(action, arg string) error {
		var err error
		switch action {
		case "show":
			setVisible(true)
		case "hide":
			setVisible(false)
		case "toggle":
			setVisible(!visible)
		case "mode":
			var overlay bool
			if overlay, err = parseMode(arg, v.opts.Overlay.Enabled); err == nil {
				setMode(overlay)
				save(map[string]any{"overlay": overlay})
			}
		case "theme":
			var s Style
			if s, err = LoadStyle(arg); err == nil {
				setLook(s, arg, curFont)
				save(map[string]any{"theme": arg})
			}
		case "font":
			var f Font
			if f, err = LoadFont(arg); err == nil {
				setLook(*v.st, curTheme, f)
				save(map[string]any{"font": arg})
			}
		case "overlay":
			var update OverlayUpdate
			if err = json.Unmarshal([]byte(arg), &update); err == nil {
				err = applyOverlay(update)
			}
		case "gap":
			var gap float64
			if gap, err = strconv.ParseFloat(arg, 64); err != nil {
				break
			}
			if err = ValidateSplitGap(gap); err == nil {
				setGap(gap)
				save(map[string]any{"split-gap": gap})
			}
		case "heatmap":
			var next HeatmapOptions
			var changes map[string]any
			if next, changes, err = v.opts.Heatmap.Update(arg); err == nil {
				v.opts.Heatmap = next
				v.refresh()
				save(changes)
			}
		case "key-icons":
			on := !v.opts.KeyIcons.Enabled
			v.showKeyIcons(on)
			save(map[string]any{"key-icons": on})
		case "reset":
			err = reset()
		case "quit":
			// Let the CLI reply go out before the app exits.
			time.AfterFunc(100*time.Millisecond, func() { fyne.Do(a.Quit) })
		default:
			err = fmt.Errorf("unknown ui action %q (show, hide, toggle, mode, theme, font, overlay, gap, heatmap, key-icons, reset, quit)", action)
		}
		if tr != nil {
			tr.v = v
			tr.update()
		}
		return err
	}
	if opts.Control != nil {
		opts.Control(func(action, arg string) error {
			var err error
			fyne.DoAndWait(func() { err = handle(action, arg) })
			return err
		})
	}
	// Subscribe before the tray reads the state, so it misses no change.
	events, unsub := store.Subscribe()
	defer unsub()
	if da, ok := a.(desktop.App); ok && opts.Tray {
		tr = &tray{app: da, v: v, handle: handle, applyOverlay: applyOverlay,
			visible: func() bool { return visible }, theme: func() string { return curTheme }}
		// Must precede ShowAndRun: Fyne only starts a tray registered before
		// its run loop, so doing this in OnStarted creates no icon.
		tr.update()
	}

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sig)
	go func() {
		if _, ok := <-sig; ok {
			fyne.Do(a.Quit)
		}
	}()

	go func() {
		for e := range events {
			fyne.Do(func() {
				v.onEvent(e)
				if fade != nil && (e.Type == "keydown" || e.Type == "layer" || e.Type == "private") {
					fade.activity()
				}
				if tr != nil && e.Type != "keydown" && e.Type != "keyup" {
					tr.update()
				}
			})
		}
	}()
	v.refresh()
	w.ShowAndRun()
}

// newWindow creates the window for opts' mode.
func newWindow(a fyne.App, opts Options) fyne.Window {
	var w fyne.Window
	if drv, ok := a.Driver().(desktop.Driver); ok && opts.Overlay.Enabled {
		w = drv.CreateSplashWindow() // borderless from the start
		w.SetTitle("zsaview overlay")
	} else {
		w = a.NewWindow("zsaview")
		w.SetMaster() // closing it quits, even with a hidden overlay window
	}
	if opts.OnTop || opts.Overlay.Enabled {
		if dw, ok := w.(desktop.Window); ok {
			dw.RequestAlwaysOnTop()
		}
	}
	return w
}

// parseMode parses the argument of the mode action: window, overlay or toggle.
func parseMode(arg string, overlay bool) (bool, error) {
	switch arg {
	case "window":
		return false, nil
	case "overlay":
		return true, nil
	case "toggle":
		return !overlay, nil
	}
	return overlay, fmt.Errorf("unknown mode %q (want window, overlay or toggle)", arg)
}

// setupOverlay applies native HUD properties once the native window exists.
func setupOverlay(f *fader, retries int) {
	transparent, err := f.native.setup(f.opts)
	if errors.Is(err, errNotReady) && retries > 0 {
		time.AfterFunc(100*time.Millisecond, func() { doMain(func() { setupOverlay(f, retries-1) }) })
		return
	}
	if err != nil {
		log.Printf("overlay: %v", err)
	} else if !transparent {
		log.Printf("overlay: per-pixel transparency unavailable; using window opacity only")
	}
	f.hidden = true
	f.activity()
}

type view struct {
	store     *state.Store
	opts      Options
	root      fyne.CanvasObject
	caps      []*keyCap
	title     *canvas.Text
	layer     *canvas.Text
	swatch    *canvas.Rectangle
	swatchBox *fyne.Container
	chips     *fyne.Container
	status    *widget.Label
	preview   int               // layer being previewed, -1 = follow keyboard
	layers    []state.LayerInfo // the layers the chips were built for
	st        *Style            // shared with key caps and the board layout
	bg        *canvas.Rectangle
	board     *fyne.Container
	geo       *keyboard.Geometry // the store's geometry with the split gap applied
	icons     iconSet
}

// Smallest key unit a normal window can be shrunk to.
const windowMinUnit = 24

func newView(store *state.Store, opts Options) *view {
	st := opts.Style
	v := &view{store: store, opts: opts, preview: -1, st: &st}
	v.applyHoldSize()
	v.setFont(opts.Font)
	v.geo = store.Geometry().WithSplitGap(opts.SplitGap)
	objs := make([]fyne.CanvasObject, len(v.geo.Keys))
	for i := range v.geo.Keys {
		v.caps = append(v.caps, newKeyCap(v.st))
		objs[i] = v.caps[i]
	}
	board := container.New(&boardLayout{geo: v.geo, minUnit: windowMinUnit, st: v.st}, objs...)
	v.board = board

	v.title = canvas.NewText("zsaview", st.TextDim.NRGBA)
	v.title.TextSize = 13
	v.layer = canvas.NewText("", st.Text.NRGBA)
	v.layer.TextSize = 22
	v.layer.TextStyle.Bold = true
	v.swatch = canvas.NewRectangle(color.Transparent)
	v.swatch.CornerRadius = 4
	v.swatch.SetMinSize(fyne.NewSize(14, 14))
	v.swatchBox = container.NewCenter(v.swatch)
	if v.opts.Swatch == "" {
		v.opts.Swatch = SwatchPalette
	}
	v.chips = container.NewHBox()
	v.status = widget.NewLabel("")
	v.status.TextStyle.Monospace = true
	v.status.Truncation = fyne.TextTruncateEllipsis
	v.bg = canvas.NewRectangle(color.Transparent)

	header := container.NewVBox(
		container.NewHBox(v.swatchBox, container.NewVBox(v.layer, v.title)),
		v.chips)
	if opts.Overlay.Enabled {
		// Compact HUD on a translucent backdrop; the header is optional.
		o := opts.Overlay
		s := float32(o.Scale)
		board.Layout.(*boardLayout).minUnit = 10 // let small scales shrink the window
		v.layer.TextSize = 15 * s
		v.swatch.SetMinSize(fyne.NewSize(10*s, 10*s))
		v.bg.CornerRadius = 14 * s
		v.root = v.overlayRoot()
		v.applyStyle()
		return v
	}
	content := container.NewBorder(
		// Scrolls so that long layer names don't limit how narrow the window gets.
		container.NewPadded(container.NewHScroll(header)),
		v.status, nil, nil,
		container.NewPadded(board))
	v.root = container.NewStack(v.bg, content)
	v.applyStyle()
	return v
}

func (v *view) overlayRoot() fyne.CanvasObject {
	var top fyne.CanvasObject
	switch {
	case v.opts.Overlay.ShowName:
		top = container.NewHBox(v.swatchBox, v.layer)
	case v.opts.Overlay.ShowSwatch:
		top = container.NewHBox(v.swatchBox)
	}
	return container.NewStack(v.bg, container.NewPadded(
		container.NewBorder(top, nil, nil, nil, v.board)))
}

func (v *view) setOverlay(o OverlayOptions) {
	v.opts.Overlay = o
	s := float32(o.Scale)
	v.layer.TextSize = 15 * s
	v.swatch.SetMinSize(fyne.NewSize(10*s, 10*s))
	v.bg.CornerRadius = 14 * s
	v.root = v.overlayRoot()
	v.applyStyle()
	v.board.Refresh()
	v.refresh()
}

func (v *view) setSplitGap(gap float64) {
	v.opts.SplitGap = gap
	v.geo = v.store.Geometry().WithSplitGap(gap)
	v.board.Layout.(*boardLayout).geo = v.geo
	v.board.Refresh()
}

// keyUnit is the current on-screen size of one key unit.
func (v *view) keyUnit() float32 { return fitUnit(v.geo, v.board.Size()) }

// setFont picks the icons to use with f. The app theme sets the font itself.
func (v *view) setFont(f Font) {
	v.opts.Font = f
	v.icons = v.opts.KeyIcons.resolve(f)
}

func (v *view) showKeyIcons(on bool) {
	v.opts.KeyIcons.Enabled = on
	v.setFont(v.opts.Font)
	v.refresh()
}

// setStyle switches the theme of a live view.
func (v *view) setStyle(s Style) {
	*v.st = s
	v.applyHoldSize()
	v.applyStyle()
	v.board.Refresh()
	v.refresh()
}

func (v *view) applyHoldSize() {
	if v.opts.HoldSize > 0 {
		v.st.HoldSize = float32(v.opts.HoldSize)
	}
}

func (v *view) applyStyle() {
	bg := v.st.Background.NRGBA
	if v.opts.Overlay.Enabled {
		bg.A = uint8(float64(bg.A) * v.opts.Overlay.BgAlpha)
	}
	v.bg.FillColor = bg
	v.bg.Refresh()
	v.title.Color = v.st.TextDim.NRGBA
	v.title.Refresh()
	v.layer.Color = v.st.Text.NRGBA
	v.layer.Refresh()
}

func (v *view) onEvent(e state.Event) {
	if e.Type == "layer" {
		v.preview = -1 // a real layer change always wins over a preview
	}
	v.refresh()
}

func (v *view) refresh() {
	snap := v.store.Snapshot()
	shown := snap.Layer
	if v.preview >= 0 {
		i := slices.IndexFunc(snap.Layers, func(l state.LayerInfo) bool { return l.Index == v.preview })
		if i >= 0 {
			shown = snap.Layers[i]
		} else {
			v.preview = -1 // a reload removed the layer
		}
	}
	_, keys := v.store.Keys(shown.Index)
	totals := make([]int, len(keys))
	if v.opts.Heatmap.Visible {
		for i, k := range keys {
			totals[i] = k.Total
		}
	}
	heat := heatLevels(v.opts.Heatmap.Scale, totals)
	for i, k := range keys {
		v.caps[i].set(k, v.icons, heat[i], v.opts.Heatmap.Style)
	}

	name := shown.Title
	if name == "" {
		name = fmt.Sprintf("Layer %d", shown.Index)
	}
	v.layer.Text = fmt.Sprintf("%d · %s", shown.Index, name)
	if v.preview >= 0 && v.preview != snap.Layer.Index {
		v.layer.Text += "  (preview)"
	}
	if snap.Private {
		v.layer.Text += "  (private)"
	}
	v.layer.Refresh()
	swatchMode := v.opts.Swatch
	if v.opts.Overlay.Enabled && !v.opts.Overlay.ShowSwatch {
		swatchMode = SwatchOff
	}
	if c, ok := swatchColor(swatchMode, shown.Index, shown.Color, v.opts.LayerColors, v.st.LayerPalette); ok {
		v.swatch.FillColor = c
		v.swatch.Refresh()
		v.swatchBox.Show()
	} else {
		v.swatchBox.Hide()
	}

	title := snap.Layout.Title
	switch {
	case snap.Layout.Error != "":
		title = "layout error: " + snap.Layout.Error
	case !snap.Layout.Loaded:
		title = "waiting for layout…"
	default:
		title = fmt.Sprintf("%s  (%s/%s)", title, snap.Layout.HashID, snap.Layout.Revision)
	}
	v.title.Text = title
	v.title.Refresh()

	if !slices.Equal(snap.Layers, v.layers) {
		v.layers = snap.Layers
		v.chips.Objects = nil
		for _, l := range snap.Layers {
			idx := l.Index
			b := widget.NewButton(fmt.Sprintf("%d %s", l.Index, l.Title), func() {
				if v.preview == idx || v.store.Layer().Index == idx {
					v.preview = -1
				} else {
					v.preview = idx
				}
				v.refresh()
			})
			v.chips.Add(b)
		}
	}
	for i, o := range v.chips.Objects {
		b := o.(*widget.Button)
		imp := widget.LowImportance
		if i < len(snap.Layers) && snap.Layers[i].Index == snap.Layer.Index {
			imp = widget.HighImportance
		} else if i < len(snap.Layers) && snap.Layers[i].Index == v.preview {
			imp = widget.MediumImportance
		}
		if b.Importance != imp {
			b.Importance = imp
			b.Refresh()
		}
	}

	d := snap.Device
	st := d.Status
	if d.Connected {
		st = fmt.Sprintf("%s · %s · fw %s · proto %d", d.Product, d.Status, d.Firmware, d.Protocol)
	}
	v.status.SetText(fmt.Sprintf("%s  |  presses %d  |  cli socket %s", st, snap.Stats.KeyPresses, v.opts.Socket))
}

// boardLayout places keys by their geometry coordinates, scaled to fit.
type boardLayout struct {
	geo     *keyboard.Geometry
	minUnit float32 // minimum size of one key unit
	st      *Style
}

func (l *boardLayout) MinSize([]fyne.CanvasObject) fyne.Size {
	return fyne.NewSize(float32(l.geo.Width)*l.minUnit, float32(l.geo.Height)*l.minUnit)
}

// overlaySize fits the window to the board (plus the header, if shown) so
// no backdrop is wasted around it. The key size depends only on the scale, so
// a smaller split gap gives a narrower window.
func overlaySize(geo *keyboard.Geometry, o OverlayOptions) fyne.Size {
	s := float32(o.Scale)
	pad := 2 * theme.Padding()
	unit := (700*s - pad) / float32(keyboard.Voyager.Width)
	width := unit*float32(geo.Width) + pad
	height := unit*float32(geo.Height) + pad
	if o.showHeader() {
		height += 15*s*1.4 + theme.Padding() // header text line + border spacing
	}
	return fyne.NewSize(width, height)
}

// fitUnit is the largest key unit at which geo fits in size.
func fitUnit(geo *keyboard.Geometry, size fyne.Size) float32 {
	return min(size.Width/float32(geo.Width), size.Height/float32(geo.Height))
}

func (l *boardLayout) Layout(objs []fyne.CanvasObject, size fyne.Size) {
	unit := fitUnit(l.geo, size)
	offX := (size.Width - unit*float32(l.geo.Width)) / 2
	offY := (size.Height - unit*float32(l.geo.Height)) / 2
	gap := unit * l.st.KeyGap
	for i, o := range objs {
		k := l.geo.Keys[i]
		o.Move(fyne.NewPos(offX+float32(k.X)*unit+gap/2, offY+float32(k.Y)*unit+gap/2))
		o.Resize(fyne.NewSize(unit-gap, unit-gap))
	}
}

// keyCap is a single key: background, tap label and an optional
// hold or double-tap label.
type keyCap struct {
	widget.BaseWidget
	st        *Style
	bg, glow  *canvas.Rectangle
	bar       *canvas.Rectangle // heatmap bar
	barLevel  float64           // its length, 0 to 1
	tap, hold *canvas.Text
	// Untruncated texts.
	tapLabel, holdLabel string
	// Horizontal offsets that center icons, as a fraction of the text size.
	tapShift, holdShift float32
}

func newKeyCap(st *Style) *keyCap {
	k := &keyCap{
		st:   st,
		bg:   canvas.NewRectangle(color.Transparent),
		glow: canvas.NewRectangle(color.Transparent),
		bar:  canvas.NewRectangle(color.Transparent),
		tap:  canvas.NewText("", color.Transparent),
		hold: canvas.NewText("", color.Transparent),
	}
	k.tap.Alignment = fyne.TextAlignCenter
	k.hold.Alignment = fyne.TextAlignCenter
	k.ExtendBaseWidget(k)
	return k
}

// set updates the key. heat, from 0 to 1, is drawn in the given heatmap style.
func (k *keyCap) set(v state.KeyView, icons iconSet, heat float64, heatStyle string) {
	st := k.st
	bg, fg, hold, border := st.Key, st.Text, st.HoldText, st.KeyBorder
	if v.LayerSwitch && (!st.KeyTypes || v.Kind != layout.KindDual) {
		bg = st.KeyLayer
	} else if st.KeyTypes && !v.Transparent {
		switch v.Kind {
		case layout.KindModifier:
			bg = st.KeyModifier
		case layout.KindDual:
			bg = st.KeyDual
		case layout.KindMacro:
			bg = st.KeyMacro
		case layout.KindLighting:
			bg = st.KeyLighting
		case layout.KindCustom:
			bg = st.KeyCustom
		}
	}
	if v.Transparent {
		fg = st.TextDim
	}
	k.barLevel = 0
	if heatStyle == HeatBar {
		k.barLevel = heat
	} else if heat > 0 {
		bg = Color{mix(bg.NRGBA, st.Heat.NRGBA, heat)}
		fg = Color{textOn(bg.NRGBA)}
		hold = fg
	}
	k.bar.FillColor = st.Heat.NRGBA
	if v.Pressed {
		bg, fg, hold, border = st.KeyPressed, st.TextPressed, st.TextPressed, st.KeyPressedBorder
	}
	k.glow.FillColor = color.Transparent
	if glow, ok := parseHex(v.Color); ok && st.KeyGlow {
		k.glow.FillColor = glow
	}
	k.bg.FillColor = bg.NRGBA
	k.bg.StrokeColor = border.NRGBA
	k.bg.StrokeWidth = st.KeyBorderWidth
	tapIcon, holdIcon := icons.labels(v)
	k.tapShift, k.holdShift = tapIcon.shift, holdIcon.shift
	k.tapLabel, k.tap.Color = tapIcon.text, fg.NRGBA
	k.tap.TextStyle.Bold = st.BoldTap
	k.holdLabel, k.hold.Color = holdIcon.text, hold.NRGBA
	k.Refresh()
}

func (k *keyCap) CreateRenderer() fyne.WidgetRenderer { return &keyCapRenderer{k} }

type keyCapRenderer struct{ k *keyCap }

func fitText(t *canvas.Text, size float32, maxW float32) {
	t.TextSize = size
	for t.TextSize > 6 && fyne.MeasureText(t.Text, t.TextSize, t.TextStyle).Width > maxW {
		t.TextSize -= 0.5
	}
}

// truncate shortens t with an ellipsis while it is wider than maxW, so labels
// on small keys don't spill onto their neighbours. It keeps a double-tap mark.
func truncate(t *canvas.Text, maxW float32) {
	text, marked := strings.CutSuffix(t.Text, doubleTapMark)
	end := "…"
	if marked {
		end += doubleTapMark
	}
	runes := []rune(text)
	for len(runes) > 1 && fyne.MeasureText(t.Text, t.TextSize, t.TextStyle).Width > maxW {
		runes = runes[:len(runes)-1]
		t.Text = string(runes) + end
	}
}

func (r *keyCapRenderer) Layout(s fyne.Size) {
	k := r.k
	k.bg.CornerRadius = min(s.Width, s.Height) * k.st.KeyRadius
	k.bg.Resize(s)
	k.glow.Resize(fyne.NewSize(s.Width*0.5, max(2, s.Height*0.05)))
	k.glow.Move(fyne.NewPos(s.Width*0.25, s.Height*0.06))
	k.bar.Hidden = k.barLevel <= 0
	thick := max(2, s.Height*0.06)
	k.bar.CornerRadius = thick / 2
	k.bar.Resize(fyne.NewSize(max(thick, s.Width*0.76*float32(k.barLevel)), thick))
	k.bar.Move(fyne.NewPos(s.Width*0.12, s.Height*0.94-thick))

	maxW := s.Width * 0.88
	overhang := s.Width * 1.05 // slightly into the key gap still reads fine
	k.tap.Text = k.tapLabel
	fitText(k.tap, s.Height*k.st.TapSize, maxW)
	truncate(k.tap, overhang)
	k.hold.Text = k.holdLabel
	fitText(k.hold, s.Height*k.st.HoldSize, maxW)
	truncate(k.hold, overhang)
	tapH := fyne.MeasureText("M", k.tap.TextSize, k.tap.TextStyle).Height
	holdH := fyne.MeasureText("M", k.hold.TextSize, k.hold.TextStyle).Height
	tapY := (s.Height - tapH) / 2
	if k.hold.Text != "" {
		tapY = (s.Height-tapH-holdH)/2 - s.Height*0.02
	}
	k.tap.Move(fyne.NewPos(k.tapShift*k.tap.TextSize, tapY))
	k.tap.Resize(fyne.NewSize(s.Width, tapH))
	k.hold.Move(fyne.NewPos(k.holdShift*k.hold.TextSize, tapY+tapH))
	k.hold.Resize(fyne.NewSize(s.Width, holdH))
}

func (r *keyCapRenderer) MinSize() fyne.Size { return fyne.NewSize(20, 20) }

func (r *keyCapRenderer) Refresh() {
	r.Layout(r.k.Size())
	for _, o := range r.Objects() {
		o.Refresh()
	}
}

func (r *keyCapRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.k.bg, r.k.glow, r.k.bar, r.k.tap, r.k.hold}
}

func (r *keyCapRenderer) Destroy() {}
