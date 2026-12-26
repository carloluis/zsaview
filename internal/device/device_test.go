package device

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"zsaview/internal/keyboard"
	"zsaview/internal/oryx"
	"zsaview/internal/state"
)

const voyagerID = 0x1977

func TestOpenErrorStaysInStatus(t *testing.T) {
	store := state.New(keyboard.Voyager)
	u := NewUSB(store)
	err := u.connect(context.Background(), oryx.DeviceInfo{Path: "no-such-device", ProductID: voyagerID})
	if err == nil {
		t.Fatal("expected an open error")
	}
	if d := store.Device(); d.Connected || !strings.Contains(d.Status, "cannot open keyboard") {
		t.Errorf("device = %+v, want the open error in the status", d)
	}
}

// fakePort records what is written to it. Each read runs the next step, and
// the keyboard is unplugged after the last one.
type fakePort struct {
	steps   []func() []byte
	written [][]byte
}

func (p *fakePort) Write(b []byte) error {
	p.written = append(p.written, bytes.Clone(b))
	return nil
}

func (p *fakePort) Read(buf []byte, _ time.Duration) (int, error) {
	if len(p.steps) == 0 {
		return 0, errors.New("unplugged")
	}
	step := p.steps[0]
	p.steps = p.steps[1:]
	return copy(buf, step()), nil
}

func (p *fakePort) Close() {}

func TestQueuedCommandsAreDroppedOnReconnect(t *testing.T) {
	u := NewUSB(state.New(keyboard.Voyager))
	paired := func() []byte { return []byte{oryx.EvtPairingSuccess} }
	setLayer := func(n int) func() []byte {
		return func() []byte {
			if err := u.SetLayer(n); err != nil {
				t.Errorf("layer %d: %v", n, err)
			}
			return nil
		}
	}
	idle := func() []byte { return nil }
	session := func(steps ...func() []byte) *fakePort {
		p := &fakePort{steps: steps}
		u.open = func(string) (port, error) { return p, nil }
		if err := u.connect(context.Background(), oryx.DeviceInfo{ProductID: voyagerID}); err == nil {
			t.Fatal("expected the session to end with an error")
		}
		return p
	}

	session(paired, func() []byte {
		// One is sent before each read, so 1 and 2 are left when it is unplugged.
		setLayer(0)()
		setLayer(1)()
		return setLayer(2)()
	})
	p := session(paired, setLayer(3), idle)

	var got [][]byte
	for _, b := range p.written {
		if b[0] == oryx.CmdSetLayer {
			got = append(got, b)
		}
	}
	want := [][]byte{oryx.SetLayerCommand(3, true)}
	if !slices.EqualFunc(got, want, bytes.Equal) {
		t.Errorf("layer commands after reconnecting = %v, want only %v", got, want)
	}
}

func TestOtherKeyboardsAreNotSupported(t *testing.T) {
	for _, tc := range []struct {
		info oryx.DeviceInfo
		want string
	}{
		{oryx.DeviceInfo{ProductID: 0x1969}, "Moonlander is not supported"},
		{oryx.DeviceInfo{ProductID: 0x9999, Product: "New Board"}, "New Board is not supported"},
		{oryx.DeviceInfo{ProductID: 0x9999}, "ZSA keyboard 0x9999 is not supported"},
	} {
		store := state.New(keyboard.Voyager)
		store.UpdateDevice(func(d *state.Device) { // left from a Voyager
			d.Mode, d.Product, d.Firmware = "usb", "Voyager", "abc/def"
		})
		u := NewUSB(store)
		u.open = func(string) (port, error) {
			t.Error("the keyboard was opened")
			return nil, errors.New("opened")
		}
		if err := u.connect(context.Background(), tc.info); !errors.Is(err, errUnsupported) {
			t.Errorf("%+v: error %v", tc.info, err)
		}
		d := store.Device()
		if d.Connected || d.Paired || d.Mode != "usb" || d.Firmware != "" || d.ProductID != tc.info.ProductID ||
			!strings.HasPrefix(d.Status, tc.want) {
			t.Errorf("device = %+v, want status %q", d, tc.want)
		}
	}
}
