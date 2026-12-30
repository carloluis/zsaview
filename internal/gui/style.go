package gui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image/color"
	"os"
	"slices"
	"strconv"
	"strings"

	"zsaview/internal/jsonc"
)

// Color is a JSON hex color: "#rrggbb", "#rrggbbaa", "#rgb" or "transparent".
type Color struct{ color.NRGBA }

func hex(v uint32) Color { return Color{rgb(v)} }

func ParseColor(s string) (Color, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "transparent" || s == "none" {
		return Color{}, nil
	}
	h := strings.TrimPrefix(s, "#")
	if len(h) == 3 {
		h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
	}
	if len(h) == 6 {
		h += "ff"
	}
	v, err := strconv.ParseUint(h, 16, 32)
	if len(h) != 8 || err != nil {
		return Color{}, fmt.Errorf("bad color %q (want #rrggbb, #rrggbbaa, #rgb or transparent)", s)
	}
	return Color{color.NRGBA{R: uint8(v >> 24), G: uint8(v >> 16), B: uint8(v >> 8), A: uint8(v)}}, nil
}

func (c Color) String() string {
	if c.A == 0xff {
		return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
	}
	return fmt.Sprintf("#%02x%02x%02x%02x", c.R, c.G, c.B, c.A)
}

func (c Color) MarshalJSON() ([]byte, error) { return json.Marshal(c.String()) }

func (c *Color) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	p, err := ParseColor(s)
	*c = p
	return err
}

// Style is the visual theme. Sizes are fractions of a key's size, so they
// scale with the window.
type Style struct {
	Extends string `json:"extends,omitempty"` // preset to start from (theme files only)

	Background Color `json:"background"` // window / overlay backdrop
	Text       Color `json:"text"`       // tap labels and layer name
	TextDim    Color `json:"text_dim"`   // transparent keys, subtitles
	HoldText   Color `json:"hold_text"`  // hold and double-tap labels

	Key         Color `json:"key"`          // key fill
	KeyLayer    Color `json:"key_layer"`    // fill of layer-switch keys; with key_types, only those that do nothing else
	KeyPressed  Color `json:"key_pressed"`  // fill of held keys
	TextPressed Color `json:"text_pressed"` // labels on held keys

	KeyTypes    bool  `json:"key_types"`    // use the next five
	KeyModifier Color `json:"key_modifier"` // fill of modifiers
	KeyDual     Color `json:"key_dual"`     // fill of keys that do more than one thing
	KeyMacro    Color `json:"key_macro"`    // fill of macros
	KeyLighting Color `json:"key_lighting"` // fill of keys that control the RGB lights
	KeyCustom   Color `json:"key_custom"`   // fill of other keys with a label written in Oryx

	Heat Color `json:"heat"` // heatmap color of the most used key

	KeyBorder        Color   `json:"key_border"`
	KeyPressedBorder Color   `json:"key_pressed_border"`
	KeyBorderWidth   float32 `json:"key_border_width"` // in pixels; 0 = none

	KeyRadius float32 `json:"key_radius"` // corner radius, 0-0.5 of key size
	KeyGap    float32 `json:"key_gap"`    // space between keys, 0-0.4 of a key unit
	TapSize   float32 `json:"tap_size"`   // tap label height, 0.1-0.6 of key size
	HoldSize  float32 `json:"hold_size"`  // hold and double-tap label height, 0.05-0.4 of key size
	BoldTap   bool    `json:"bold_tap"`   // bold tap labels
	KeyGlow   bool    `json:"key_glow"`   // show Oryx per-key glow colors as a strip

	LayerPalette []Color `json:"layer_palette"` // swatch fallback colors per layer (palette mode)
}

const minHoldSize, maxHoldSize = 0.05, 0.4

var presets = map[string]Style{
	"dark": {
		Background: hex(0x1b1d22), Text: hex(0xeceff4), TextDim: hex(0x6c727d), HoldText: hex(0x9aa5b1),
		KeyTypes: true, KeyModifier: hex(0x2f5a22), KeyDual: hex(0x1e3a78), KeyMacro: hex(0x5c4490),
		KeyLighting: hex(0x6b5c1e), KeyCustom: hex(0x6b3d18),
		Key: hex(0x2c3038), KeyLayer: hex(0x2f4058), KeyPressed: hex(0xf5a623), TextPressed: hex(0x1b1d22), Heat: hex(0xd6453d),
		KeyRadius: 0.14, KeyGap: 0.06, TapSize: 0.30, HoldSize: 0.17, KeyGlow: true,
		LayerPalette: []Color{hex(0x5e81ac), hex(0xa3be8c), hex(0xebcb8b), hex(0xd08770),
			hex(0xb48ead), hex(0x88c0d0), hex(0xbf616a), hex(0x8fbcbb)},
	},
	"light": {
		Background: hex(0xf4f5f7), Text: hex(0x1f2328), TextDim: hex(0xa0a6ad), HoldText: hex(0x5b636b),
		KeyTypes: true, KeyModifier: hex(0xd2edc9), KeyDual: hex(0xc6d5fb), KeyMacro: hex(0xe4d6fa),
		KeyLighting: hex(0xf6ecb4), KeyCustom: hex(0xfbdcc0),
		Key: hex(0xffffff), KeyLayer: hex(0xdbe7f7), KeyPressed: hex(0x2f81f7), TextPressed: hex(0xffffff), Heat: hex(0xd6453d),
		KeyBorder: hex(0xd0d4d9), KeyPressedBorder: hex(0x1f6feb), KeyBorderWidth: 1,
		KeyRadius: 0.14, KeyGap: 0.07, TapSize: 0.30, HoldSize: 0.17, KeyGlow: true,
		LayerPalette: []Color{hex(0x2f81f7), hex(0x2da44e), hex(0xbf8700), hex(0xcf222e),
			hex(0x8250df), hex(0x1b7c83), hex(0xbc4c00), hex(0x57606a)},
	},
	"nord": {
		Background: hex(0x2e3440), Text: hex(0xeceff4), TextDim: hex(0x616e88), HoldText: hex(0x81a1c1),
		KeyTypes: true, KeyModifier: hex(0x465c40), KeyDual: hex(0x35496f), KeyMacro: hex(0x5b4766),
		KeyLighting: hex(0x655a34), KeyCustom: hex(0x6e4b3d),
		Key: hex(0x3b4252), KeyLayer: hex(0x434c5e), KeyPressed: hex(0x88c0d0), TextPressed: hex(0x2e3440), Heat: hex(0xbf616a),
		KeyBorder: hex(0x4c566a), KeyPressedBorder: hex(0x8fbcbb), KeyBorderWidth: 1,
		KeyRadius: 0.2, KeyGap: 0.08, TapSize: 0.30, HoldSize: 0.17, KeyGlow: true,
		LayerPalette: []Color{hex(0x5e81ac), hex(0xa3be8c), hex(0xebcb8b), hex(0xd08770),
			hex(0xb48ead), hex(0x88c0d0), hex(0xbf616a), hex(0x8fbcbb)},
	},
	// The "wave" colors of https://github.com/rebelot/kanagawa.nvim. The key
	// type fills are darkened accents, here and in tokyonight.
	"kanagawa": {
		Background: hex(0x1f1f28), Text: hex(0xdcd7ba), TextDim: hex(0x727169), HoldText: hex(0xc8c093),
		KeyTypes: true, KeyModifier: hex(0x40502d), KeyDual: hex(0x2d4f67), KeyMacro: hex(0x524468),
		KeyLighting: hex(0x5f5230), KeyCustom: hex(0x6f4329),
		Key: hex(0x2a2a37), KeyLayer: hex(0x223249), KeyPressed: hex(0xff9e3b), TextPressed: hex(0x1f1f28), Heat: hex(0xe46876),
		KeyBorder: hex(0x54546d), KeyPressedBorder: hex(0xe6c384), KeyBorderWidth: 1,
		KeyRadius: 0.14, KeyGap: 0.07, TapSize: 0.30, HoldSize: 0.17, KeyGlow: true,
		LayerPalette: []Color{hex(0x7e9cd8), hex(0x98bb6c), hex(0xe6c384), hex(0xffa066),
			hex(0x957fb8), hex(0x7fb4ca), hex(0xe46876), hex(0x7aa89f)},
	},
	// The "night" colors of https://github.com/folke/tokyonight.nvim.
	"tokyonight": {
		Background: hex(0x1a1b26), Text: hex(0xc0caf5), TextDim: hex(0x565f89), HoldText: hex(0xa9b1d6),
		KeyTypes: true, KeyModifier: hex(0x3a5030), KeyDual: hex(0x324a8a), KeyMacro: hex(0x513f78),
		KeyLighting: hex(0x5c4d2a), KeyCustom: hex(0x70402f),
		Key: hex(0x292e42), KeyLayer: hex(0x394b70), KeyPressed: hex(0x7dcfff), TextPressed: hex(0x1a1b26), Heat: hex(0xf7768e),
		KeyBorder: hex(0x3b4261), KeyPressedBorder: hex(0xb4f9f8), KeyBorderWidth: 1,
		KeyRadius: 0.16, KeyGap: 0.07, TapSize: 0.30, HoldSize: 0.17, KeyGlow: true,
		LayerPalette: []Color{hex(0x7aa2f7), hex(0x9ece6a), hex(0xe0af68), hex(0xff9e64),
			hex(0xbb9af7), hex(0x7dcfff), hex(0xf7768e), hex(0x73daca)},
	},
	"contrast": {
		Background: hex(0x000000), Text: hex(0xffffff), TextDim: hex(0x8a8a8a), HoldText: hex(0xffd60a),
		KeyTypes: true, KeyModifier: hex(0x0c4a12), KeyDual: hex(0x0036a0), KeyMacro: hex(0x4b1378),
		KeyLighting: hex(0x5c4d00), KeyCustom: hex(0x7a3500),
		Key: hex(0x000000), KeyLayer: hex(0x001d4a), KeyPressed: hex(0xffd60a), TextPressed: hex(0x000000), Heat: hex(0xff3b30),
		KeyBorder: hex(0xffffff), KeyPressedBorder: hex(0xffd60a), KeyBorderWidth: 2,
		KeyRadius: 0.06, KeyGap: 0.08, TapSize: 0.34, HoldSize: 0.19, BoldTap: true,
		LayerPalette: []Color{hex(0xffffff), hex(0x00e5ff), hex(0xffd60a), hex(0xff4d6d),
			hex(0x7cff6b), hex(0xc77dff), hex(0xff9e00), hex(0x4dabf7)},
	},
}

// ThemeNames lists the built-in presets.
func ThemeNames() []string {
	names := make([]string, 0, len(presets))
	for n := range presets {
		names = append(names, n)
	}
	slices.Sort(names)
	return names
}

// Preset returns a copy of a built-in theme.
func Preset(name string) (Style, bool) {
	s, ok := presets[name]
	s.LayerPalette = slices.Clone(s.LayerPalette)
	return s, ok
}

// LoadStyle resolves a preset name or a JSON theme file. Fields missing from
// a file are inherited from its "extends" preset (default: dark).
func LoadStyle(nameOrPath string) (Style, error) {
	if nameOrPath == "" {
		nameOrPath = "dark"
	}
	if s, ok := Preset(nameOrPath); ok {
		return s, nil
	}
	b, err := os.ReadFile(nameOrPath)
	if err != nil {
		return Style{}, fmt.Errorf("theme %q is neither a preset (%s) nor a readable file: %w",
			nameOrPath, strings.Join(ThemeNames(), ", "), err)
	}
	return ParseStyle(nameOrPath, b)
}

// ParseStyle decodes a theme document (JSON with comments and trailing
// commas, from a file or inlined in the config); source is only used in
// error messages. Unknown fields are errors: a theme is small, and a typo
// would otherwise silently fall back to the preset's value.
func ParseStyle(source string, b []byte) (Style, error) {
	std, err := jsonc.Standardize(b)
	if err != nil {
		return Style{}, fmt.Errorf("%s:%w", source, err)
	}
	var head struct {
		Extends string `json:"extends"`
	}
	if err := json.Unmarshal(std, &head); err != nil {
		return Style{}, fmt.Errorf("%s:%w", source, jsonc.Locate(b, err))
	}
	if head.Extends == "" {
		head.Extends = "dark"
	}
	s, ok := Preset(head.Extends)
	if !ok {
		return Style{}, fmt.Errorf("%s: unknown preset %q in \"extends\"", source, head.Extends)
	}
	dec := json.NewDecoder(bytes.NewReader(std))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s); err != nil {
		return Style{}, fmt.Errorf("%s: %w", source, jsonc.Locate(b, err))
	}
	return s, s.Validate()
}

// ValidateHoldSize checks a hold label size that replaces the theme's; 0 keeps
// the theme's.
func ValidateHoldSize(size float64) error {
	if size != 0 && !(size >= minHoldSize && size <= maxHoldSize) { // also rejects NaN
		return fmt.Errorf("hold label size must be within %g..%g, or 0 for the theme's", minHoldSize, maxHoldSize)
	}
	return nil
}

func (s Style) Validate() error {
	check := func(name string, v, lo, hi float32) error {
		if v < lo || v > hi {
			return fmt.Errorf("theme: %s must be within %g..%g, got %g", name, lo, hi, v)
		}
		return nil
	}
	for _, err := range []error{
		check("key_radius", s.KeyRadius, 0, 0.5),
		check("key_gap", s.KeyGap, 0, 0.4),
		check("tap_size", s.TapSize, 0.1, 0.6),
		check("hold_size", s.HoldSize, minHoldSize, maxHoldSize),
		check("key_border_width", s.KeyBorderWidth, 0, 10),
	} {
		if err != nil {
			return err
		}
	}
	if len(s.LayerPalette) == 0 {
		return fmt.Errorf("theme: layer_palette must not be empty")
	}
	return nil
}

// isLight reports whether the background is light, so Fyne widgets
// (buttons, labels) use the matching variant.
func (s Style) isLight() bool {
	c := s.Background
	return 0.299*float64(c.R)+0.587*float64(c.G)+0.114*float64(c.B) > 140
}
