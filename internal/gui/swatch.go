package gui

import (
	"fmt"
	"image/color"
	"strconv"
	"strings"
)

// Swatch modes for the active-layer color square in the header.
const (
	SwatchOryx    = "oryx"    // only when the layer has a color in Oryx
	SwatchPalette = "palette" // Oryx color, else a fixed per-layer color
	SwatchOff     = "off"
)

var SwatchModes = []string{SwatchOryx, SwatchPalette, SwatchOff}

// defaultPalette provides distinct fallback colors, indexed by layer number.
var defaultPalette = []color.NRGBA{
	rgb(0x5e81ac), rgb(0xa3be8c), rgb(0xebcb8b), rgb(0xd08770),
	rgb(0xb48ead), rgb(0x88c0d0), rgb(0xbf616a), rgb(0x8fbcbb),
}

// ParseLayerColors parses "0=#ff8800,2=#00aaff" into per-layer colors.
func ParseLayerColors(s string) (map[int]color.NRGBA, error) {
	out := map[int]color.NRGBA{}
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		idx, hex, ok := strings.Cut(part, "=")
		n, err := strconv.Atoi(strings.TrimSpace(idx))
		if !ok || err != nil || n < 0 {
			return nil, fmt.Errorf("layer color %q: want LAYER=#RRGGBB", part)
		}
		c, ok := parseHex(strings.TrimSpace(hex))
		if !ok {
			return nil, fmt.Errorf("layer color %q: bad hex color", part)
		}
		out[n] = c
	}
	return out, nil
}

// swatchColor picks the header color for a layer; ok is false when hidden.
func swatchColor(mode string, layer int, oryxColor string, custom map[int]color.NRGBA) (color.NRGBA, bool) {
	if mode == SwatchOff {
		return color.NRGBA{}, false
	}
	if c, ok := parseHex(oryxColor); ok {
		return c, true
	}
	if mode != SwatchPalette {
		return color.NRGBA{}, false
	}
	if c, ok := custom[layer]; ok {
		return c, true
	}
	return defaultPalette[layer%len(defaultPalette)], true
}
