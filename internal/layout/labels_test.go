package layout

import (
	"encoding/json"
	"runtime"
	"testing"
)

func TestParseRef(t *testing.T) {
	cases := map[string]Ref{
		"Q5rEz":       {"Q5rEz", "latest"},
		"Q5rEz/KE6Vl": {"Q5rEz", "KE6Vl"},
		"https://configure.zsa.io/voyager/layouts/Q5rEz/KE6Vl/0": {"Q5rEz", "KE6Vl"},
		"https://configure.zsa.io/voyager/layouts/Q5rEz/latest":  {"Q5rEz", "latest"},
	}
	for in, want := range cases {
		got, err := ParseRef(in)
		if err != nil || got != want {
			t.Errorf("ParseRef(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	if _, err := ParseRef(""); err == nil {
		t.Error("expected error for empty ref")
	}
}

func TestActionLabel(t *testing.T) {
	gui := "Win"
	if runtime.GOOS == "darwin" {
		gui = "Cmd"
	}
	layer := 3
	titles := func(i int) string { return map[int]string{3: "Nav"}[i] }
	cases := []struct {
		json string
		want string
	}{
		{`{"code":"KC_A"}`, "A"},
		{`{"code":"KC_F12"}`, "F12"},
		{`{"code":"KC_BSPC"}`, "Bksp"},
		{`{"code":"KC_C","modifiers":{"leftGui":true}}`, gui + "+C"},
		{`{"code":"KC_MEDIA_PLAY_PAUSE"}`, "Play"},
		{`{"code":"KC_SOME_NEW_THING"}`, "Some new thing"},
		{`{"code":"OSM","modifier":"KC_LEFT_SHIFT"}`, "OSM Shift"},
		{`{"code":"ST_MACRO_0","macro":{"actions":[]}}`, "Macro"},
		{`{"code":"KC_X","macro":null}`, "X"},
		{`{"code":""}`, ""},
		{`{"code":"KC_"}`, ""},
		{`{"code":"OSM"}`, "OSM"},
		{`{"code":"MAC_MISSION_CONTROL"}`, "Mission control"},
		{`{"code":"MEH_T"}`, "Meh"},
		{`{"code":"KC_HYPR"}`, "Hyper"},
		{`{"code":"KC_LEFT_SHIFT","modifiers":{"leftCtrl":true,"rightAlt":true}}`, "Meh"},
		{`{"code":"KC_LEFT_GUI","modifiers":{"leftCtrl":true,"leftAlt":true,"leftShift":true}}`, "Hyper"},
		{`{"code":"KC_LEFT_SHIFT","modifiers":{"leftCtrl":true}}`, "Ctrl+Shift"},
	}
	for _, c := range cases {
		var a Action
		if err := json.Unmarshal([]byte(c.json), &a); err != nil {
			t.Fatal(err)
		}
		if got := a.Label(titles); got != c.want {
			t.Errorf("%s: got %q want %q", c.json, got, c.want)
		}
	}
	mo := Action{Code: "MO", Layer: &layer}
	if got := mo.Label(titles); got != "MO Nav" {
		t.Errorf("MO label = %q", got)
	}
}

func TestKeyKind(t *testing.T) {
	for in, want := range map[string]Kind{
		`{"tap":{"code":"KC_A"}}`:           KindPlain,
		`{}`:                                KindPlain,
		`{"tap":{"code":"KC_RIGHT_SHIFT"}}`: KindModifier,
		`{"tap":{"code":"MEH_T"}}`:          KindModifier,
		`{"tap":{"code":"OSM","modifier":"KC_LEFT_SHIFT"}}`:                       KindModifier,
		`{"tap":{"code":"KC_LEFT_SHIFT","modifiers":{"leftCtrl":true}}}`:          KindModifier,
		`{"tap":{"code":"KC_TAB","modifiers":{"leftCtrl":true}}}`:                 KindPlain,
		`{"tap":{"code":"KC_A"},"hold":{"code":"KC_LEFT_GUI"}}`:                   KindDual,
		`{"tap":{"code":"KC_LPRN"},"doubleTap":{"code":"KC_RPRN","macro":null}}`:  KindDual,
		`{"tap":{"code":"KC_A"},"hold":{"code":"KC_NO"}}`:                         KindPlain,
		`{"tap":{"code":"KC_NO"},"hold":{"code":"KC_LEFT_GUI"}}`:                  KindModifier,
		`{"tap":{"code":"ST_MACRO_0","macro":{"actions":[]}}}`:                    KindMacro,
		`{"tap":{"code":"RGB_VAI"}}`:                                              KindLighting,
		`{"tap":{"code":"TOGGLE_LAYER_COLOR"}}`:                                   KindLighting,
		`{"tap":{"code":"KC_BRIGHTNESS_UP"}}`:                                     KindPlain,
		`{"tap":{"code":"KC_COMMA"},"customLabel":", <"}`:                         KindCustom,
		`{"tap":{"code":"KC_LEFT_SHIFT"},"customLabel":"Caps"}`:                   KindModifier,
		`{"tap":{"code":"KC_A"},"hold":{"code":"KC_LEFT_GUI"},"customLabel":"a"}`: KindDual,
	} {
		var k Key
		if err := json.Unmarshal([]byte(in), &k); err != nil {
			t.Fatal(err)
		}
		if got := k.Kind(); got != want {
			t.Errorf("%s: got %q, want %q", in, got, want)
		}
	}
}
