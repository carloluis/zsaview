package state

import (
	"math"
	"testing"
	"time"

	"zsaview/internal/keyboard"
	"zsaview/internal/layout"
)

func act(code string) *layout.Action { return &layout.Action{Code: code} }

func testLayout() *layout.Layout {
	mk := func(title string, pos int, codes map[int]string) layout.Layer {
		keys := make([]layout.Key, 52)
		for i := range keys {
			keys[i] = layout.Key{Tap: act("KC_TRANSPARENT")}
		}
		for i, c := range codes {
			keys[i] = layout.Key{Tap: act(c)}
		}
		return layout.Layer{Title: title, Position: pos, Keys: keys}
	}
	one := 1
	base := mk("Main", 0, map[int]string{0: "KC_A", 1: "KC_B"})
	base.Keys[24] = layout.Key{Tap: act("KC_SPACE"), Hold: &layout.Action{Code: "MO", Layer: &one}}
	return &layout.Layout{Title: "test", Layers: []layout.Layer{base, mk("Sym", 1, map[int]string{1: "KC_EXLM"})}}
}

func TestKeysResolveTransparentAndLayerNames(t *testing.T) {
	s := New(keyboard.Voyager)
	s.SetLayout(testLayout(), "test")
	s.SetLayer(1)

	n, keys := s.Keys(-1)
	if n != 1 {
		t.Fatalf("active layer = %d", n)
	}
	if k := keys[0]; k.Tap != "A" || !k.Transparent || k.FromLayer != 0 {
		t.Errorf("transparent key should fall through to base: %+v", k)
	}
	if k := keys[1]; k.Tap != "!" || k.Transparent || k.FromLayer != 1 {
		t.Errorf("layer key should win: %+v", k)
	}
	if _, base := s.Keys(0); base[24].Hold != "MO Sym" || !base[24].LayerSwitch {
		t.Errorf("hold label should use the layer title: %+v", base[24])
	}
}

func TestKeyEventsTrackPressedAndPublish(t *testing.T) {
	s := New(keyboard.Voyager)
	s.SetLayout(testLayout(), "test")
	ch, cancel := s.Subscribe()
	defer cancel()

	s.Key(0, 1, true) // matrix [0,1] = k00
	e := <-ch
	if e.Type != "keydown" || e.Key == nil || e.Key.Index != 0 || e.Key.Tap != "A" {
		t.Fatalf("unexpected event %+v", e)
	}
	if p := s.Pressed(); len(p) != 1 || p[0].Index != 0 {
		t.Fatalf("pressed = %+v", p)
	}
	s.Key(0, 1, false)
	if p := s.Pressed(); len(p) != 0 {
		t.Fatalf("pressed after keyup = %+v", p)
	}
	if snap := s.Snapshot(); snap.Stats.KeyPresses != 1 {
		t.Errorf("key presses = %d", snap.Stats.KeyPresses)
	}

	s.Key(0, 2, true)
	s.UpdateDevice(func(d *Device) { d.Connected = false; d.Status = "gone" })
	if p := s.Pressed(); len(p) != 0 {
		t.Errorf("disconnect should clear pressed keys, got %+v", p)
	}
}

func TestKeysHugeLayerReturns(t *testing.T) {
	s := New(keyboard.Voyager)
	s.SetLayout(testLayout(), "test")
	done := make(chan []KeyView, 1)
	go func() {
		_, keys := s.Keys(math.MaxInt)
		done <- keys
	}()
	select {
	case keys := <-done:
		if keys[0].Tap != "A" {
			t.Errorf("key should fall through to base: %+v", keys[0])
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Keys is still scanning layers")
	}
}

func TestPrivateModeHidesKeyPresses(t *testing.T) {
	s := New(keyboard.Voyager)
	s.SetLayout(testLayout(), "test")
	s.Key(0, 1, true) // held while private mode starts
	before := s.Snapshot().Stats
	ch, cancel := s.Subscribe()
	defer cancel()

	s.SetPrivate(true)
	s.SetPrivate(true) // no change, no event
	if e := <-ch; e.Type != "private" || e.Info != "on" {
		t.Fatalf("event = %+v, want private on", e)
	}
	s.Key(0, 2, true)
	s.Key(0, 2, false)
	s.Key(0, 3, true)
	if len(ch) != 0 {
		t.Errorf("key event published: %+v", <-ch)
	}
	snap := s.Snapshot()
	if !snap.Private || len(snap.Pressed) != 0 || snap.Stats != before {
		t.Errorf("key presses leak through the status: %+v", snap)
	}
	// Counts per key would reveal what was typed.
	if _, keys := s.Keys(0); keys[1].Pressed || keys[1].Presses != 0 {
		t.Errorf("key press leaks through the key list: %+v", keys[1])
	}
	s.SetLayer(1)
	if e := <-ch; e.Type != "layer" {
		t.Errorf("event = %+v, layers should still be reported", e)
	}

	s.SetPrivate(false)
	<-ch
	if p := s.Pressed(); len(p) != 0 {
		t.Errorf("leaving private mode reveals held keys: %+v", p)
	}
	s.Key(0, 3, false) // pressed in private mode, so its release is private too
	s.Key(0, 2, true)
	if e := <-ch; e.Type != "keydown" {
		t.Errorf("event = %+v, want keydown after private mode", e)
	}
}

func TestTotalsAreKeptPerLayout(t *testing.T) {
	s := New(keyboard.Voyager)
	s.SetLayout(testLayout(), "test")
	s.UpdateDevice(func(d *Device) { d.Connected, d.Firmware = true, "abc/rev1" })
	s.AddTotals(map[HeatKey]int{{"abc", 0, 1}: 2, {"abc", 1, 1}: 6, {"other", 0, 1}: 100, {"abc", 0, 999}: 5})
	s.Key(0, 1, true) // k00
	s.UpdateDevice(func(d *Device) { d.Firmware = "abc/rev2" })
	s.Key(0, 2, true) // k01

	id, all, keys := s.Totals()
	if id != "abc" || all != 10 || len(keys) != 3 {
		t.Fatalf("layout %q, %d presses, keys %+v", id, all, keys)
	}
	if k := keys[0]; k.Layer != 1 || k.Index != 1 || k.Tap != "!" || k.Presses != 6 || k.Percent != 60 {
		t.Errorf("most used key = %+v", k)
	}
	if k := keys[1]; k.Layer != 0 || k.Index != 1 || k.Presses != 3 {
		t.Errorf("a new revision of the layout should keep its totals: %+v", k)
	}
}
