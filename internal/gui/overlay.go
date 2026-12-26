package gui

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

var errNotReady = errors.New("native window not ready")

// OverlayOptions configures overlay mode: a borderless, click-through,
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
	// Dock keeps the Dock icon and Cmd-Tab entry. macOS then doesn't draw the
	// overlay over other apps' full-screen spaces. Fixed at startup.
	Dock bool
	// Header elements; with both off the header row is dropped entirely.
	ShowName   bool
	ShowSwatch bool
}

func (o OverlayOptions) showHeader() bool { return o.ShowName || o.ShowSwatch }

func DefaultOverlay() OverlayOptions {
	return OverlayOptions{Opacity: 0.92, BgAlpha: 0.6, Scale: 1, PosX: 0.5, PosY: 0.02, Follow: true,
		ShowName: true, ShowSwatch: true}
}

// OverlayUpdate is a partial runtime update. Pointer fields distinguish an
// omitted setting from values such as false and zero.
type OverlayUpdate struct {
	Opacity    *float64       `json:"opacity,omitempty"`
	BgAlpha    *float64       `json:"bg,omitempty"`
	Scale      *float64       `json:"scale,omitempty"`
	PosX       *float64       `json:"pos_x,omitempty"`
	PosY       *float64       `json:"pos_y,omitempty"`
	Fade       *time.Duration `json:"fade,omitempty"`
	Follow     *bool          `json:"follow,omitempty"`
	ShowName   *bool          `json:"name,omitempty"`
	ShowSwatch *bool          `json:"swatch,omitempty"`
}

// ParseOverlayUpdate parses NAME=VALUE arguments accepted by set-overlay.
func ParseOverlayUpdate(args []string) (OverlayUpdate, error) {
	var u OverlayUpdate
	if len(args) == 0 {
		return u, errors.New("missing update (for example: pos=top-right scale=0.6)")
	}
	for _, arg := range args {
		name, value, ok := strings.Cut(arg, "=")
		if !ok || name == "" || value == "" {
			return u, fmt.Errorf("invalid update %q (want NAME=VALUE)", arg)
		}
		name = strings.TrimPrefix(strings.ToLower(name), "overlay-")
		parseBool := func() (*bool, error) {
			v, err := strconv.ParseBool(value)
			if err != nil {
				return nil, err
			}
			return &v, nil
		}
		switch name {
		case "opacity":
			v, err := strconv.ParseFloat(value, 64)
			if err != nil {
				return u, fmt.Errorf("%s: %w", name, err)
			}
			u.Opacity = &v
		case "bg", "background":
			v, err := strconv.ParseFloat(value, 64)
			if err != nil {
				return u, fmt.Errorf("%s: %w", name, err)
			}
			u.BgAlpha = &v
		case "scale":
			v, err := strconv.ParseFloat(value, 64)
			if err != nil {
				return u, fmt.Errorf("%s: %w", name, err)
			}
			u.Scale = &v
		case "pos", "position":
			x, y, err := ParseOverlayPos(value)
			if err != nil {
				return u, err
			}
			u.PosX, u.PosY = &x, &y
		case "fade":
			v, err := time.ParseDuration(value)
			if err != nil {
				return u, fmt.Errorf("fade: %w", err)
			}
			u.Fade = &v
		case "follow":
			v, err := parseBool()
			if err != nil {
				return u, fmt.Errorf("follow: %w", err)
			}
			u.Follow = v
		case "name":
			v, err := parseBool()
			if err != nil {
				return u, fmt.Errorf("name: %w", err)
			}
			u.ShowName = v
		case "swatch":
			v, err := parseBool()
			if err != nil {
				return u, fmt.Errorf("swatch: %w", err)
			}
			u.ShowSwatch = v
		default:
			return u, fmt.Errorf("unknown overlay property %q", name)
		}
	}
	return u, nil
}

// Apply merges an update into o and validates the resulting configuration.
func (u OverlayUpdate) Apply(o OverlayOptions) (OverlayOptions, error) {
	if u.Opacity != nil {
		o.Opacity = *u.Opacity
	}
	if u.BgAlpha != nil {
		o.BgAlpha = *u.BgAlpha
	}
	if u.Scale != nil {
		o.Scale = *u.Scale
	}
	if u.PosX != nil {
		o.PosX = *u.PosX
	}
	if u.PosY != nil {
		o.PosY = *u.PosY
	}
	if u.Fade != nil {
		o.Fade = *u.Fade
	}
	if u.Follow != nil {
		o.Follow = *u.Follow
	}
	if u.ShowName != nil {
		o.ShowName = *u.ShowName
	}
	if u.ShowSwatch != nil {
		o.ShowSwatch = *u.ShowSwatch
	}
	return o, o.Validate()
}

// Settings returns the settings u changes, with their values in o, keyed by
// `run` flag name.
func (u OverlayUpdate) Settings(o OverlayOptions) map[string]any {
	m := map[string]any{}
	if u.Opacity != nil {
		m["overlay-opacity"] = o.Opacity
	}
	if u.BgAlpha != nil {
		m["overlay-bg"] = o.BgAlpha
	}
	if u.Scale != nil {
		m["overlay-scale"] = o.Scale
	}
	if u.PosX != nil || u.PosY != nil {
		m["overlay-pos"] = formatOverlayPos(o.PosX, o.PosY)
	}
	if u.Fade != nil {
		m["overlay-fade"] = o.Fade.String()
	}
	if u.Follow != nil {
		m["overlay-follow"] = o.Follow
	}
	if u.ShowName != nil {
		m["overlay-name"] = o.ShowName
	}
	if u.ShowSwatch != nil {
		m["overlay-swatch"] = o.ShowSwatch
	}
	return m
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
	if !ok || err != nil || !within(x, 0, 100) || !within(y, 0, 100) {
		return 0, 0, fmt.Errorf("want one of %s, or X,Y in percent (0-100), got %q",
			strings.Join(OverlayPositionNames, ", "), s)
	}
	return x / 100, y / 100, nil
}

// formatOverlayPos is the inverse of ParseOverlayPos.
func formatOverlayPos(x, y float64) string {
	for name, p := range overlayPositions {
		if p[0] == x && p[1] == y {
			return name
		}
	}
	return fmt.Sprintf("%g,%g", x*100, y*100)
}

// within reports whether v is in lo..hi. It is false for NaN.
func within(v, lo, hi float64) bool { return v >= lo && v <= hi }

func (o OverlayOptions) Validate() error {
	switch {
	case !within(o.Opacity, 0.1, 1):
		return fmt.Errorf("overlay opacity must be within 0.1..1")
	case !within(o.BgAlpha, 0, 1):
		return fmt.Errorf("overlay bg must be within 0..1")
	case !within(o.Scale, 0.3, 3):
		return fmt.Errorf("overlay scale must be within 0.3..3")
	case o.Fade < 0:
		return fmt.Errorf("overlay fade must not be negative")
	}
	return nil
}

// nativeOverlay is implemented per platform (overlay_darwin.go, overlay_other.go).
type nativeOverlay interface {
	// setup applies HUD window properties; transparent reports whether
	// per-pixel transparency is active (otherwise only window opacity applies).
	setup(o OverlayOptions) (transparent bool, err error)
	setOptions(o OverlayOptions) error
	setAlpha(alpha float64, duration time.Duration)
	setVisible(visible bool)
	// leave undoes what setup changed for the whole app, for window mode.
	leave()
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

func (f *fader) setOptions(o OverlayOptions) error {
	if err := f.native.setOptions(o); err != nil {
		return err
	}
	if f.timer != nil {
		f.timer.Stop()
		f.timer = nil
	}
	f.opts = o
	if f.visible {
		f.hidden = false
		f.native.setAlpha(o.Opacity, 120*time.Millisecond)
		f.activity()
	}
	return nil
}
