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
