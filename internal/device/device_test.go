package device

import (
	"bytes"
	"context"
	"errors"
	"log"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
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

// fakeVoyager is a keyboard that can be plugged in, unplugged and made to fail
// while Run is using it.
type fakeVoyager struct {
	mu       sync.Mutex
	plugged  bool
	openErr  error
	failOn   int    // command whose write fails, or -1
	layers   []byte // requested with set-layer
	opened   int
	closed   int
	response []byte
}

// change updates the keyboard and gives Run time to notice.
func (k *fakeVoyager) change(f func()) {
	k.mu.Lock()
	f()
	k.mu.Unlock()
	time.Sleep(5 * time.Second)
	synctest.Wait()
}

func (k *fakeVoyager) find() (oryx.DeviceInfo, bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	return oryx.DeviceInfo{ProductID: voyagerID}, k.plugged
}

func (k *fakeVoyager) open(string) (port, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.openErr != nil {
		return nil, k.openErr
	}
	k.opened++
	return k, nil
}

func (k *fakeVoyager) Write(b []byte) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if int(b[0]) == k.failOn {
		return errors.New("write failed")
	}
	switch b[0] {
	case oryx.CmdPairingInit:
		k.response = []byte{oryx.EvtPairingSuccess}
	case oryx.CmdSetLayer:
		k.layers = append(k.layers, b[2])
	}
	return nil
}

func (k *fakeVoyager) Read(buf []byte, timeout time.Duration) (int, error) {
	k.mu.Lock()
	n := copy(buf, k.response)
	k.response = nil
	plugged := k.plugged
	k.mu.Unlock()
	if !plugged {
		return 0, errors.New("unplugged")
	}
	if n == 0 {
		time.Sleep(timeout)
	}
	return n, nil
}

func (k *fakeVoyager) Close() {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.closed++
}

// startRun runs the reconnect loop on k. It must be called in a synctest
// bubble, where waiting takes no real time. stop returns how long Run took to
// return.
func startRun(t *testing.T, k *fakeVoyager) (u *USB, stop func() time.Duration) {
	u = NewUSB(state.New(keyboard.Voyager))
	u.find, u.open = k.find, k.open
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		u.Run(ctx)
	}()
	return u, func() time.Duration {
		start := time.Now()
		cancel()
		<-done
		return time.Since(start)
	}
}

func captureLog(t *testing.T) *bytes.Buffer {
	var out bytes.Buffer
	log.SetOutput(&out)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	return &out
}

func TestRunReconnects(t *testing.T) {
	captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		k := &fakeVoyager{failOn: -1}
		u, stop := startRun(t, k)
		for n := 1; n <= 2; n++ {
			k.change(func() { k.plugged = false })
			if d := u.store.Device(); d.Connected || d.Paired || d.Status != "no ZSA keyboard found (USB)" {
				t.Errorf("round %d, unplugged: %+v", n, d)
			}
			k.change(func() { k.plugged = true })
			if d := u.store.Device(); !d.Connected || !d.Paired || d.Status != "connected" {
				t.Errorf("round %d, plugged in: %+v", n, d)
			}
			if k.opened != n || k.closed != n-1 {
				t.Errorf("round %d: opened %d times, closed %d times", n, k.opened, k.closed)
			}
		}
		stop()
	})
}

func TestRunReconnectsAfterFailedWrite(t *testing.T) {
	captureLog(t)
	for name, cmd := range map[string]byte{"pairing": oryx.CmdPairingInit, "set-layer": oryx.CmdSetLayer} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				k := &fakeVoyager{failOn: int(cmd)}
				u, stop := startRun(t, k)
				k.change(func() { k.plugged = true })
				if cmd == oryx.CmdSetLayer {
					if err := u.SetLayer(1); err != nil {
						t.Fatal(err)
					}
				}
				k.change(func() {}) // the write fails
				k.change(func() { k.failOn = -1 })
				if k.opened < 2 || k.closed != k.opened-1 {
					t.Errorf("opened %d times, closed %d times; want a new connection", k.opened, k.closed)
				}
				if err := u.SetLayer(2); err != nil {
					t.Errorf("after reconnecting: %v", err)
				}
				k.change(func() {})
				if !slices.Equal(k.layers, []byte{2}) {
					t.Errorf("layers set = %v, want only 2", k.layers)
				}
				stop()
			})
		})
	}
}

func TestRunLogsRepeatedErrorsOnce(t *testing.T) {
	out := captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		k := &fakeVoyager{failOn: -1, plugged: true, openErr: errors.New("busy")}
		_, stop := startRun(t, k)
		k.change(func() {})
		k.change(func() { k.openErr = errors.New("not permitted") })
		stop()
	})
	if n := strings.Count(out.String(), "\n"); n != 2 ||
		strings.Count(out.String(), "busy") != 1 || strings.Count(out.String(), "not permitted") != 1 {
		t.Errorf("want each error logged once, got:\n%s", out)
	}
}

func TestRunStopsPromptly(t *testing.T) {
	captureLog(t)
	for name, plugged := range map[string]bool{"searching": false, "connected": true} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				k := &fakeVoyager{failOn: -1}
				_, stop := startRun(t, k)
				k.change(func() { k.plugged = plugged })
				if took := stop(); took > 200*time.Millisecond {
					t.Errorf("took %v", took)
				}
				if k.closed != k.opened {
					t.Errorf("opened %d times, closed %d times", k.opened, k.closed)
				}
			})
		})
	}
}
