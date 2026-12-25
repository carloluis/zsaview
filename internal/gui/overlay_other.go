//go:build !darwin

package gui

import (
	"errors"
	"time"

	"fyne.io/fyne/v2"
)

// Click-through HUD windows are only implemented for macOS; elsewhere the
// overlay is a borderless always-on-top window that still receives clicks.
type otherOverlay struct{ w fyne.Window }

func newNativeOverlay(w fyne.Window) nativeOverlay { return &otherOverlay{w: w} }

func (o *otherOverlay) setup(OverlayOptions) (bool, error) {
	return false, errors.New("click-through overlay is only supported on macOS")
}

func (o *otherOverlay) setOptions(OverlayOptions) error { return nil }

func (o *otherOverlay) setAlpha(alpha float64, _ time.Duration) { o.setVisible(alpha > 0) }

func (o *otherOverlay) leave() {}

func (o *otherOverlay) setVisible(v bool) {
	if v {
		o.w.Show()
	} else {
		o.w.Hide()
	}
}
