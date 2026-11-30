package gui

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

var errNotReady = errors.New("native window not ready")

// OverlayOptions configures --overlay mode: a borderless, click-through,
// always-on-top HUD that shows the live layout above every app.
type OverlayOptions struct {
	Enabled bool
	Opacity float64       // whole-window opacity, 0.1..1
	BgAlpha float64       // backdrop opacity behind the keys, 0..1
	Scale   float64       // size multiplier, 0.3..3
	PosX    float64       // 0 = left edge, 1 = right edge of the visible screen
	PosY    float64       // 0 = bottom edge, 1 = top edge
	Fade    time.Duration // hide after this long without keyboard activity; 0 = never
	Follow  bool          // move to the screen of the focused app
	// Header elements; with both off the header row is dropped entirely.
	ShowName   bool
	ShowSwatch bool
}

func (o OverlayOptions) showHeader() bool { return o.ShowName || o.ShowSwatch }

func DefaultOverlay() OverlayOptions {
	return OverlayOptions{Opacity: 0.92, BgAlpha: 0.6, Scale: 1, PosX: 0.5, PosY: 0.02, Follow: true,
		ShowName: true, ShowSwatch: true}
}

// Named overlay positions, as X,Y fractions of the free screen area
// (0,0 = bottom-left), with a small inset from the edges.
var overlayPositions = map[string][2]float64{
	"top-left": {0.01, 0.98}, "top": {0.5, 0.98}, "top-right": {0.99, 0.98},
	"left": {0.01, 0.5}, "center": {0.5, 0.5}, "right": {0.99, 0.5},
	"bottom-left": {0.01, 0.02}, "bottom": {0.5, 0.02}, "bottom-right": {0.99, 0.02},
}

// OverlayPositionNames lists the named positions in display order.
var OverlayPositionNames = []string{"top-left", "top", "top-right", "left", "center", "right",
	"bottom-left", "bottom", "bottom-right"}

// ParseOverlayPos accepts a named position (top, bottom-right, center, ...)
// or "X,Y" in percent (0-100) where 0,0 is bottom-left.
func ParseOverlayPos(s string) (x, y float64, err error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if p, ok := overlayPositions[s]; ok {
		return p[0], p[1], nil
	}
	xs, ys, ok := strings.Cut(s, ",")
	if ok {
		x, err = strconv.ParseFloat(strings.TrimSpace(xs), 64)
	}
	if ok && err == nil {
		y, err = strconv.ParseFloat(strings.TrimSpace(ys), 64)
	}
	if !ok || err != nil || x < 0 || x > 100 || y < 0 || y > 100 {
		return 0, 0, fmt.Errorf("want one of %s, or X,Y in percent (0-100), got %q",
			strings.Join(OverlayPositionNames, ", "), s)
	}
	return x / 100, y / 100, nil
}

func (o OverlayOptions) Validate() error {
	switch {
	case o.Opacity < 0.1 || o.Opacity > 1:
		return fmt.Errorf("--overlay-opacity must be within 0.1..1")
	case o.BgAlpha < 0 || o.BgAlpha > 1:
		return fmt.Errorf("--overlay-bg must be within 0..1")
	case o.Scale < 0.3 || o.Scale > 3:
		return fmt.Errorf("--overlay-scale must be within 0.3..3")
	case o.Fade < 0:
		return fmt.Errorf("--overlay-fade must not be negative")
	}
	return nil
}

// nativeOverlay is implemented per platform (overlay_darwin.go, overlay_other.go).
type nativeOverlay interface {
	// setup applies HUD window properties; transparent reports whether
	// per-pixel transparency is active (otherwise only window opacity applies).
	setup(o OverlayOptions) (transparent bool, err error)
	setAlpha(alpha float64, duration time.Duration)
	setVisible(visible bool)
}

// fader hides the overlay after inactivity and shows it again on activity.
// All methods must run on the Fyne main goroutine.
type fader struct {
	native  nativeOverlay
	opts    OverlayOptions
	timer   *time.Timer
	hidden  bool // faded out by inactivity
	visible bool // toggled by the user (CLI)
}

func (f *fader) activity() {
	if !f.visible {
		return
	}
	if f.hidden {
		f.hidden = false
		f.native.setAlpha(f.opts.Opacity, 120*time.Millisecond)
	}
	if f.opts.Fade <= 0 {
		return
	}
	if f.timer != nil {
		f.timer.Stop()
	}
	f.timer = time.AfterFunc(f.opts.Fade, func() {
		doMain(func() {
			if f.visible && !f.hidden {
				f.hidden = true
				f.native.setAlpha(0, 600*time.Millisecond)
			}
		})
	})
}

func (f *fader) setVisible(v bool) {
	f.visible = v
	f.native.setVisible(v)
	if v {
		f.hidden = true // force alpha restore + restart the fade timer
		f.activity()
	}
}
