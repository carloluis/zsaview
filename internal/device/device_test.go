package device

import (
	"context"
	"strings"
	"testing"

	"zsaview/internal/keyboard"
	"zsaview/internal/oryx"
	"zsaview/internal/state"
)

func TestOpenErrorStaysInStatus(t *testing.T) {
	store := state.New(keyboard.Voyager)
	u := NewUSB(store)
	err := u.connect(context.Background(), oryx.DeviceInfo{Path: "no-such-device"})
	if err == nil {
		t.Fatal("expected an open error")
	}
	if d := store.Device(); d.Connected || !strings.Contains(d.Status, "cannot open keyboard") {
		t.Errorf("device = %+v, want the open error in the status", d)
	}
}
