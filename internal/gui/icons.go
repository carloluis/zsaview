package gui

import (
	"cmp"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"unicode"

	"zsaview/internal/state"
)

// defaultIcons maps key labels to what is drawn instead. They are Nerd
// Font icons (Material Design set), which few other fonts have.
var defaultIcons = map[string]string{
	"Space": "\U000F1050",  // md-keyboard_space
	"Tab":   "\U000F0312",  // md-keyboard_tab
	"Enter": "\U000F0311",  // md-keyboard_return
	"Bksp":  "\U000F006E",  // md-backspace
	"Esc":   "\U000F12B7",  // md-keyboard_esc
	"Shift": "\U000F0636",  // md-apple_keyboard_shift
	"Ctrl":  "\U000F0634",  // md-apple_keyboard_control
	"Opt":   "\U000F0635",  // md-apple_keyboard_option
	"ROpt":  "R\U000F0635", // right Option
	"Cmd":   "\U000F0633",  // md-apple_keyboard_command
	"Meh":   "\U000F0AE3",  // md-star_four_points_outline
	"Hyper": "\U000F0AE2",  // md-star_four_points
}

// KeyIcons configures the icons drawn instead of key labels.
type KeyIcons struct {
	Enabled bool
	// Custom adds to or replaces the default icons, by key label. An empty
	// icon keeps the label.
	Custom map[string]string
}

// ParseKeyIcons reads a JSON object of key labels and their icons.
func ParseKeyIcons(b []byte) (map[string]string, error) {
	var icons map[string]string
	if err := json.Unmarshal(b, &icons); err != nil {
		return nil, fmt.Errorf("want key labels and icons as strings: %w", err)
	}
	return icons, nil
}

// icon is text to draw in place of a label.
type icon struct {
	text  string
	shift float32 // moves it right by this fraction of its text size
}

// iconSet holds the icons in use by lower-case key label.
type iconSet map[string]icon

// resolve returns the icons to use with f. Keys whose Nerd Font icon f lacks
// keep their label.
func (o KeyIcons) resolve(f Font) iconSet {
	if !o.Enabled {
		return nil
	}
	set := iconSet{}
	for label, text := range defaultIcons {
		if f.hasIcons(text) {
			set[strings.ToLower(label)] = f.fitIcon(text)
		}
	}
	for label, text := range o.Custom {
		if text == "" || !f.hasIcons(text) {
			delete(set, strings.ToLower(label))
		} else {
			set[strings.ToLower(label)] = f.fitIcon(text)
		}
	}
	return set
}

// doubleTapMark ends double-tap labels, to tell them from hold labels.
const doubleTapMark = "²"

// labels returns what to draw for k: icons where there are any, else its
// labels. Labels written by the user in Oryx are kept. second is the hold
// label, or the double-tap label of keys without one.
func (s iconSet) labels(k state.KeyView) (tap, second icon) {
	label := cmp.Or(k.Hold, k.DoubleTap)
	tap, second = icon{text: k.Tap}, icon{text: label}
	if i, ok := s[strings.ToLower(k.Tap)]; ok && !k.CustomLabel {
		tap = i
	}
	if i, ok := s[strings.ToLower(label)]; ok {
		second = i
	}
	if k.Hold == "" && second.text != "" {
		second.text += doubleTapMark
		second.shift = 0 // the mark fills the room added for a wide icon
	}
	return tap, second
}

// fitIcon makes room for icons drawn wider than the space they take, as in
// most Nerd Fonts: Fyne would cut off the excess. It adds spaces, and a shift
// that centers the visible part.
func (f Font) fitIcon(s string) icon {
	if len(f.faces) == 0 {
		return icon{text: s}
	}
	face := f.faces[0]
	left, right, width := float32(math.Inf(1)), float32(math.Inf(-1)), float32(0)
	for _, r := range s {
		g, ok := face.NominalGlyph(r)
		if !ok {
			return icon{text: s} // drawn with another font
		}
		if e, ok := face.GlyphExtents(g); ok {
			left = min(left, width+e.XBearing)
			right = max(right, width+e.XBearing+e.Width)
		}
		width += face.HorizontalAdvance(g)
	}
	blank, ok := face.NominalGlyph(' ')
	space := face.HorizontalAdvance(blank)
	if right <= width || !ok || space <= 0 {
		return icon{text: s}
	}
	n := math.Ceil(float64((right - width) / space))
	width += float32(n) * space
	return icon{s + strings.Repeat(" ", int(n)), (width - left - right) / 2 / float32(face.Upem())}
}

// hasIcons reports whether every face of f has the private-use characters of
// s, where icon fonts keep their icons. Fyne's built-in fonts have none.
func (f Font) hasIcons(s string) bool {
	for _, r := range s {
		if !unicode.Is(unicode.Co, r) {
			continue
		}
		if len(f.faces) == 0 {
			return false
		}
		for _, face := range f.faces {
			if _, ok := face.NominalGlyph(r); !ok {
				return false
			}
		}
	}
	return true
}
