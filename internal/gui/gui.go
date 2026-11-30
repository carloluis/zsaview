// Package gui renders the live keyboard with Fyne.
package gui

import (
	"errors"
	"fmt"
	"image/color"
	"log"
	"os"
	"os/signal"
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
	"zsaview/internal/state"
)

var (
	colBackground = rgb(0x1b1d22)
	colKey        = rgb(0x2c3038)
	colKeyLayer   = rgb(0x2f4058)
	colPressed    = rgb(0xf5a623)
	colText       = rgb(0xeceff4)
	colTextDim    = rgb(0x6c727d)
	colHold       = rgb(0x9aa5b1)
	colTextOnHot  = rgb(0x1b1d22)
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
	// Control, if set, receives a handler for UI actions requested over the
	// CLI: show, hide, toggle, quit.
	Control func(handler func(action string) error)
}

// darkTheme pins the dark variant: the window paints its own dark background.
// In overlay mode the window background is transparent.
type darkTheme struct {
	fyne.Theme
	transparentBg bool
}

func (t darkTheme) Color(n fyne.ThemeColorName, _ fyne.ThemeVariant) color.Color {
	if t.transparentBg && n == theme.ColorNameBackground {
		return color.Transparent
	}
	return t.Theme.Color(n, theme.VariantDark)
}

var doMain = fyne.Do

// Run shows the window and blocks until it is closed (or SIGINT/SIGTERM).
func Run(store *state.Store, opts Options) {
	a := app.NewWithID("io.zsaview")
	a.Settings().SetTheme(darkTheme{Theme: theme.DefaultTheme(), transparentBg: opts.Overlay.Enabled})
	v := newView(store, opts)

	var w fyne.Window
	if drv, ok := a.Driver().(desktop.Driver); ok && opts.Overlay.Enabled {
		w = drv.CreateSplashWindow() // borderless from the start
		w.SetTitle("zsaview overlay")
	} else {
		w = a.NewWindow("zsaview")
	}
	w.SetContent(v.root)
	if opts.Overlay.Enabled {
		w.Resize(overlaySize(store.Geometry(), opts.Overlay))
	} else {
		w.Resize(fyne.NewSize(960, 420))
	}
	if opts.OnTop || opts.Overlay.Enabled {
		if dw, ok := w.(desktop.Window); ok {
			dw.RequestAlwaysOnTop()
		}
	}

	visible := true
	var fade *fader
	if opts.Overlay.Enabled {
		fade = &fader{native: newNativeOverlay(w), opts: opts.Overlay, visible: true}
		a.Lifecycle().SetOnStarted(func() { setupOverlay(fade, 20) })
	}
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
	if opts.Control != nil {
		opts.Control(func(action string) error {
			var err error
			fyne.DoAndWait(func() {
				switch action {
				case "show":
					setVisible(true)
				case "hide":
					setVisible(false)
				case "toggle":
					setVisible(!visible)
				case "quit":
					// Let the CLI reply go out before the app exits.
					time.AfterFunc(100*time.Millisecond, func() { fyne.Do(a.Quit) })
				default:
					err = fmt.Errorf("unknown ui action %q (show, hide, toggle, quit)", action)
				}
			})
			return err
		})
	}

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sig)
	go func() {
		if _, ok := <-sig; ok {
			fyne.Do(a.Quit)
		}
	}()

	events, unsub := store.Subscribe()
	defer unsub()
	go func() {
		for e := range events {
			fyne.Do(func() {
				v.onEvent(e)
				if fade != nil && (e.Type == "keydown" || e.Type == "layer") {
					fade.activity()
				}
			})
		}
	}()
	v.refresh()
	w.ShowAndRun()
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
	preview   int // layer being previewed, -1 = follow keyboard
	nLayers   int
}

func newView(store *state.Store, opts Options) *view {
	v := &view{store: store, opts: opts, preview: -1}
	geo := store.Geometry()
	objs := make([]fyne.CanvasObject, len(geo.Keys))
	for i := range geo.Keys {
		v.caps = append(v.caps, newKeyCap())
		objs[i] = v.caps[i]
	}
	board := container.New(&boardLayout{geo: geo, minUnit: 34}, objs...)

	v.title = canvas.NewText("zsaview", colTextDim)
	v.title.TextSize = 13
	v.layer = canvas.NewText("", colText)
	v.layer.TextSize = 22
	v.layer.TextStyle.Bold = true
	v.swatch = canvas.NewRectangle(colPressed)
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
		if !o.ShowSwatch {
			v.opts.Swatch = SwatchOff
		}
		bg := colBackground
		bg.A = uint8(o.BgAlpha * 255)
		backdrop := canvas.NewRectangle(bg)
		backdrop.CornerRadius = 14 * s
		var top fyne.CanvasObject
		switch {
		case o.ShowName:
			top = container.NewHBox(v.swatchBox, v.layer)
		case o.ShowSwatch:
			top = container.NewHBox(v.swatchBox)
		}
		v.root = container.NewStack(backdrop, container.NewPadded(container.NewBorder(top, nil, nil, nil, board)))
		return v
	}
	content := container.NewBorder(
		container.NewPadded(header),
		v.status, nil, nil,
		container.NewPadded(board))
	v.root = container.NewStack(canvas.NewRectangle(colBackground), content)
	return v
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
		for _, l := range snap.Layers {
			if l.Index == v.preview {
				shown = l
			}
		}
	}
	_, keys := v.store.Keys(shown.Index)
	for i, k := range keys {
		v.caps[i].set(k)
	}

	name := shown.Title
	if name == "" {
		name = fmt.Sprintf("Layer %d", shown.Index)
	}
	v.layer.Text = fmt.Sprintf("%d · %s", shown.Index, name)
	if v.preview >= 0 && v.preview != snap.Layer.Index {
		v.layer.Text += "  (preview)"
	}
	v.layer.Refresh()
	if c, ok := swatchColor(v.opts.Swatch, shown.Index, shown.Color, v.opts.LayerColors); ok {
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

	if len(snap.Layers) != v.nLayers {
		v.nLayers = len(snap.Layers)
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
}

func (l *boardLayout) MinSize([]fyne.CanvasObject) fyne.Size {
	return fyne.NewSize(float32(l.geo.Width)*l.minUnit, float32(l.geo.Height)*l.minUnit)
}

// overlaySize fits the window to the board (plus the header, if shown) so
// no backdrop is wasted around it.
func overlaySize(geo *keyboard.Geometry, o OverlayOptions) fyne.Size {
	s := float32(o.Scale)
	pad := 2 * theme.Padding()
	width := 700 * s
	height := (width-pad)*float32(geo.Height/geo.Width) + pad
	if o.showHeader() {
		height += 15*s*1.4 + theme.Padding() // header text line + border spacing
	}
	return fyne.NewSize(width, height)
}

func (l *boardLayout) Layout(objs []fyne.CanvasObject, size fyne.Size) {
	unit := min(size.Width/float32(l.geo.Width), size.Height/float32(l.geo.Height))
	offX := (size.Width - unit*float32(l.geo.Width)) / 2
	offY := (size.Height - unit*float32(l.geo.Height)) / 2
	gap := unit * 0.06
	for i, o := range objs {
		k := l.geo.Keys[i]
		o.Move(fyne.NewPos(offX+float32(k.X)*unit+gap/2, offY+float32(k.Y)*unit+gap/2))
		o.Resize(fyne.NewSize(unit-gap, unit-gap))
	}
}

// keyCap is a single key: background, tap label and optional hold label.
type keyCap struct {
	widget.BaseWidget
	bg, glow  *canvas.Rectangle
	tap, hold *canvas.Text
}

func newKeyCap() *keyCap {
	k := &keyCap{
		bg:   canvas.NewRectangle(colKey),
		glow: canvas.NewRectangle(color.Transparent),
		tap:  canvas.NewText("", colText),
		hold: canvas.NewText("", colHold),
	}
	k.tap.Alignment = fyne.TextAlignCenter
	k.hold.Alignment = fyne.TextAlignCenter
	k.ExtendBaseWidget(k)
	return k
}

func (k *keyCap) set(v state.KeyView) {
	bg, fg, hold := colKey, colText, colHold
	if v.LayerSwitch {
		bg = colKeyLayer
	}
	if v.Transparent {
		fg = colTextDim
	}
	if v.Pressed {
		bg, fg, hold = colPressed, colTextOnHot, colTextOnHot
	}
	glow, ok := parseHex(v.Color)
	if ok {
		k.glow.FillColor = glow
	} else {
		k.glow.FillColor = color.Transparent
	}
	k.bg.FillColor = bg
	k.tap.Text, k.tap.Color = v.Tap, fg
	k.hold.Text, k.hold.Color = v.Hold, hold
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

func (r *keyCapRenderer) Layout(s fyne.Size) {
	k := r.k
	k.bg.CornerRadius = s.Height * 0.14
	k.bg.Resize(s)
	k.glow.Resize(fyne.NewSize(s.Width*0.5, max(2, s.Height*0.05)))
	k.glow.Move(fyne.NewPos(s.Width*0.25, s.Height*0.06))

	maxW := s.Width * 0.88
	fitText(k.tap, s.Height*0.30, maxW)
	fitText(k.hold, s.Height*0.17, maxW)
	tapH := fyne.MeasureText("M", k.tap.TextSize, k.tap.TextStyle).Height
	holdH := fyne.MeasureText("M", k.hold.TextSize, k.hold.TextStyle).Height
	tapY := (s.Height - tapH) / 2
	if k.hold.Text != "" {
		tapY = (s.Height-tapH-holdH)/2 - s.Height*0.02
	}
	k.tap.Move(fyne.NewPos(0, tapY))
	k.tap.Resize(fyne.NewSize(s.Width, tapH))
	k.hold.Move(fyne.NewPos(0, tapY+tapH))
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
	return []fyne.CanvasObject{r.k.bg, r.k.glow, r.k.tap, r.k.hold}
}

func (r *keyCapRenderer) Destroy() {}
