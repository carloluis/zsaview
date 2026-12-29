package layout

import (
	"fmt"
	"runtime"
	"strings"
)

var names = map[string]string{
	"ENTER": "Enter", "ENT": "Enter", "ESCAPE": "Esc", "ESC": "Esc",
	"BSPC": "Bksp", "BACKSPACE": "Bksp", "TAB": "Tab", "SPACE": "Space", "SPC": "Space",
	"MINUS": "-", "MINS": "-", "EQUAL": "=", "EQL": "=", "LBRC": "[", "RBRC": "]",
	"BSLS": "\\", "SCLN": ";", "QUOTE": "'", "QUOT": "'", "GRAVE": "`", "GRV": "`",
	"COMMA": ",", "COMM": ",", "DOT": ".", "SLASH": "/", "SLSH": "/",
	"CAPS": "Caps", "CAPS_LOCK": "Caps", "DELETE": "Del", "DEL": "Del", "INSERT": "Ins", "INS": "Ins",
	"HOME": "Home", "END": "End", "PAGE_UP": "PgUp", "PGUP": "PgUp", "PAGE_DOWN": "PgDn", "PGDN": "PgDn",
	"LEFT": "←", "RIGHT": "→", "UP": "↑", "DOWN": "↓", "PSCR": "PrtSc", "PRINT_SCREEN": "PrtSc",
	"EXLM": "!", "AT": "@", "HASH": "#", "DLR": "$", "PERC": "%", "CIRC": "^", "AMPR": "&",
	"ASTR": "*", "LPRN": "(", "RPRN": ")", "UNDS": "_", "PLUS": "+", "LCBR": "{", "RCBR": "}",
	"PIPE": "|", "COLN": ":", "DQUO": "\"", "DQT": "\"", "TILD": "~", "LABK": "<", "RABK": ">", "QUES": "?",
	"LEFT_SHIFT": "Shift", "LSFT": "Shift", "RIGHT_SHIFT": "Shift", "RSFT": "Shift",
	"LEFT_CTRL": "Ctrl", "LCTL": "Ctrl", "RIGHT_CTRL": "Ctrl", "RCTL": "Ctrl",
	"AUDIO_VOL_UP": "Vol+", "AUDIO_VOL_DOWN": "Vol-", "AUDIO_MUTE": "Mute",
	"MEDIA_PLAY_PAUSE": "Play", "MEDIA_NEXT_TRACK": "Next", "MEDIA_PREV_TRACK": "Prev", "MEDIA_STOP": "Stop",
	"BRIGHTNESS_UP": "Bri+", "BRIGHTNESS_DOWN": "Bri-",
	"NO": "", "TRANSPARENT": "▽", "TRNS": "▽",
	"QK_BOOT": "Boot", "RESET": "Boot", "CW_TOGG": "CapsWd", "RGB_TOG": "RGB",
	"RGB_MODE_FORWARD": "RGB Mode", "RGB_VAI": "Bright+", "RGB_VAD": "Bright-",
	"RGB_HUI": "Hue+", "RGB_HUD": "Hue-", "RGB_SAI": "Sat+", "RGB_SAD": "Sat-",
	"RGB_SPI": "Speed+", "RGB_SPD": "Speed-", "RGB_SLD": "RGB Static",
	"TOGGLE_LAYER_COLOR": "LayerClr",
	"MEH":                "Meh", "MEH_T": "Meh", "HYPR": "Hyper", "HYPR_T": "Hyper", "ALL_T": "Hyper",
}

func modNames() (alt, gui string) {
	if runtime.GOOS == "darwin" {
		return "Opt", "Cmd"
	}
	return "Alt", "Win"
}

// CodeLabel renders a raw QMK/Oryx keycode, e.g. KC_ENTER → "Enter".
func CodeLabel(code string) string {
	alt, gui := modNames()
	switch code {
	case "KC_LEFT_ALT", "KC_LALT":
		return alt
	case "KC_RIGHT_ALT", "KC_RALT":
		return "R" + alt
	case "KC_LEFT_GUI", "KC_LGUI", "KC_RIGHT_GUI", "KC_RGUI":
		return gui
	}
	if l, ok := names[code]; ok {
		return l
	}
	c := strings.TrimPrefix(code, "KC_")
	if l, ok := names[c]; ok {
		return l
	}
	if c == "" {
		return ""
	}
	if len(c) == 1 || (len(c) <= 3 && c[0] == 'F' && c != "F") {
		return c // letters, digits, F-keys
	}
	c = strings.TrimPrefix(strings.TrimPrefix(c, "MS_"), "MAC_")
	c = strings.ToLower(strings.ReplaceAll(c, "_", " "))
	if c == "" {
		return ""
	}
	return strings.ToUpper(c[:1]) + c[1:]
}

func (m *Modifiers) prefix() string {
	if m == nil {
		return ""
	}
	alt, gui := modNames()
	var p []string
	if m.LeftCtrl || m.RightCtrl {
		p = append(p, "Ctrl")
	}
	if m.LeftShift || m.RightShift {
		p = append(p, "Shift")
	}
	if m.LeftAlt || m.RightAlt {
		p = append(p, alt)
	}
	if m.LeftGui || m.RightGui {
		p = append(p, gui)
	}
	if len(p) == 0 {
		return ""
	}
	return strings.Join(p, "+") + "+"
}

// modCodes maps the plain modifier keys, without KC_, to the modifier they hold.
var modCodes = map[string]rune{
	"LEFT_CTRL": 'c', "LCTL": 'c', "RIGHT_CTRL": 'c', "RCTL": 'c',
	"LEFT_SHIFT": 's', "LSFT": 's', "RIGHT_SHIFT": 's', "RSFT": 's',
	"LEFT_ALT": 'a', "LALT": 'a', "RIGHT_ALT": 'a', "RALT": 'a',
	"LEFT_GUI": 'g', "LGUI": 'g', "RIGHT_GUI": 'g', "RGUI": 'g',
}

// combo names an action that only holds modifiers: Meh is Ctrl+Shift+Alt, and
// Hyper adds GUI. It returns "" for anything else.
func (a *Action) combo() string {
	if a.Modifiers == nil {
		return ""
	}
	m := *a.Modifiers
	switch modCodes[strings.TrimPrefix(a.Code, "KC_")] {
	case 'c':
		m.LeftCtrl = true
	case 's':
		m.LeftShift = true
	case 'a':
		m.LeftAlt = true
	case 'g':
		m.LeftGui = true
	default:
		return ""
	}
	meh := (m.LeftCtrl || m.RightCtrl) && (m.LeftShift || m.RightShift) && (m.LeftAlt || m.RightAlt)
	switch {
	case meh && (m.LeftGui || m.RightGui):
		return "Hyper"
	case meh:
		return "Meh"
	}
	return ""
}

var layerCodes = map[string]bool{"MO": true, "TO": true, "TG": true, "TT": true, "OSL": true, "DF": true, "LT": true, "LM": true}

// IsLayerSwitch reports whether the action changes layers.
func (a *Action) IsLayerSwitch() bool { return a != nil && layerCodes[a.Code] }

func (a *Action) isMacro() bool { return len(a.Macro) > 0 && string(a.Macro) != "null" }

// isModifier reports whether the action only holds modifiers.
func (a *Action) isModifier() bool {
	switch c := strings.TrimPrefix(a.Code, "KC_"); c {
	case "MEH", "MEH_T", "HYPR", "HYPR_T", "ALL_T", "OSM":
		return true
	default:
		return modCodes[c] != 0
	}
}

func (a *Action) isLighting() bool {
	return strings.HasPrefix(a.Code, "RGB") || a.Code == "TOGGLE_LAYER_COLOR"
}

// Label renders an action; layerTitle resolves layer numbers to names.
func (a *Action) Label(layerTitle func(int) string) string {
	if a == nil {
		return ""
	}
	if a.isMacro() {
		return "Macro"
	}
	if layerCodes[a.Code] && a.Layer != nil {
		name := fmt.Sprint(*a.Layer)
		if layerTitle != nil {
			if t := layerTitle(*a.Layer); t != "" {
				name = t
			}
		}
		return a.Code + " " + name
	}
	if a.Code == "OSM" {
		return strings.TrimSpace("OSM " + CodeLabel(a.Modifier))
	}
	if c := a.combo(); c != "" {
		return c
	}
	return a.Modifiers.prefix() + CodeLabel(a.Code)
}

// IsTransparent reports whether the key falls through to lower layers.
func (k *Key) IsTransparent() bool {
	return k.Tap != nil && (k.Tap.Code == "KC_TRANSPARENT" || k.Tap.Code == "KC_TRNS") &&
		k.Hold == nil && k.CustomLabel == ""
}

// Kind is what sort of key a key is, for coloring.
type Kind string

const (
	KindPlain    Kind = ""
	KindModifier Kind = "modifier"
	KindDual     Kind = "dual" // does more than one thing, e.g. when held or tapped twice
	KindMacro    Kind = "macro"
	KindLighting Kind = "lighting" // the keyboard's own RGB lights
	KindCustom   Kind = "custom"   // none of the above, with a label written in Oryx
)

func (k *Key) Kind() Kind {
	var only *Action
	for _, a := range []*Action{k.Tap, k.Hold, k.DoubleTap, k.TapHold} {
		if a == nil || !a.isMacro() && (a.Code == "" || a.Code == "KC_NO") {
			continue
		}
		if only != nil {
			return KindDual
		}
		only = a
	}
	switch {
	case only != nil && only.isMacro():
		return KindMacro
	case only != nil && only.isModifier():
		return KindModifier
	case only != nil && only.isLighting():
		return KindLighting
	case k.CustomLabel != "":
		return KindCustom
	}
	return KindPlain
}
