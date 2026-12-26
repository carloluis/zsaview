// Package device connects the Oryx protocol to the state store.
package device

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"zsaview/internal/oryx"
	"zsaview/internal/state"
)

// Controller is what the CLI can ask the device to do.
type Controller interface {
	SetLayer(n int) error
	// Inject feeds a synthetic event (simulator only).
	Inject(kind string, a, b int) error
}

var ErrNotConnected = errors.New("keyboard not connected")

var errOpen = errors.New("cannot open keyboard")

// port is an open raw HID connection.
type port interface {
	Write(report []byte) error
	Read(buf []byte, timeout time.Duration) (int, error)
	Close()
}

// USB talks to a real keyboard over raw HID, reconnecting as needed.
type USB struct {
	store *state.Store
	cmds  chan []byte
	open  func(path string) (port, error) // replaced in tests
}

func NewUSB(store *state.Store) *USB {
	return &USB{store: store, cmds: make(chan []byte, 8),
		open: func(path string) (port, error) { return oryx.Open(path) }}
}

func (u *USB) SetLayer(n int) error {
	if !u.store.Device().Paired {
		return ErrNotConnected
	}
	select {
	case u.cmds <- oryx.SetLayerCommand(n, true):
		return nil
	default:
		return errors.New("command queue full")
	}
}

func (u *USB) Inject(string, int, int) error {
	return errors.New("inject is only available with --sim")
}

func (u *USB) Run(ctx context.Context) {
	u.store.UpdateDevice(func(d *state.Device) { d.Mode = "usb"; d.Status = "searching for keyboard" })
	lastOpenErr := ""
	for ctx.Err() == nil {
		info, ok := oryx.FindRawHID()
		if !ok {
			u.setStatus("no ZSA keyboard found (USB)")
			sleep(ctx, time.Second)
			continue
		}
		err := u.connect(ctx, info)
		openErr := ""
		if errors.Is(err, errOpen) {
			openErr = err.Error()
		}
		// An open error repeats on every retry; log it once.
		if err != nil && (openErr == "" || openErr != lastOpenErr) {
			log.Printf("device: %v", err)
		}
		lastOpenErr = openErr
		sleep(ctx, time.Second)
	}
}

// connect runs one session and leaves its outcome in the device status.
func (u *USB) connect(ctx context.Context, info oryx.DeviceInfo) error {
	err := u.session(ctx, info)
	u.store.UpdateDevice(func(d *state.Device) {
		d.Connected, d.Paired = false, false
		d.Status = "disconnected"
		if err != nil {
			d.Status = "disconnected: " + err.Error()
		}
	})
	return err
}

func (u *USB) setStatus(s string) {
	u.store.UpdateDevice(func(d *state.Device) { d.Status = s })
}

func (u *USB) session(ctx context.Context, info oryx.DeviceInfo) error {
	dev, err := u.open(info.Path)
	if err != nil {
		return fmt.Errorf("%w: %w", errOpen, err)
	}
	defer dev.Close()
	// Drop commands left from before a disconnect. New ones are refused until
	// the keyboard is paired.
	for len(u.cmds) > 0 {
		<-u.cmds
	}
	product := oryx.Products[info.ProductID]
	if product == "" {
		product = info.Product
	}
	u.store.UpdateDevice(func(d *state.Device) {
		d.Connected, d.Paired = true, false
		d.Product, d.ProductID, d.Path = product, info.ProductID, info.Path
		d.Firmware, d.Protocol = "", 0
		d.Status = "pairing"
	})
	for _, c := range [][]byte{
		oryx.Command(oryx.CmdGetFWVersion),
		oryx.Command(oryx.CmdGetProtocolVersion),
		oryx.Command(oryx.CmdPairingInit),
	} {
		if err := dev.Write(c); err != nil {
			return err
		}
	}

	buf := make([]byte, oryx.ReportSize)
	for {
		select {
		case <-ctx.Done():
			return nil
		case c := <-u.cmds:
			if err := dev.Write(c); err != nil {
				return err
			}
		default:
		}
		n, err := dev.Read(buf, 100*time.Millisecond)
		if err != nil {
			return err
		}
		if n > 0 {
			Apply(u.store, oryx.Decode(buf[:n]))
		}
	}
}

// Apply updates the store from a decoded keyboard event.
func Apply(s *state.Store, e oryx.Event) {
	switch e.Kind {
	case oryx.KindFirmware:
		s.UpdateDevice(func(d *state.Device) { d.Firmware = e.Firmware })
	case oryx.KindProtocol:
		s.UpdateDevice(func(d *state.Device) { d.Protocol = e.Protocol })
	case oryx.KindPairingSuccess:
		s.UpdateDevice(func(d *state.Device) { d.Paired = true; d.Status = "connected" })
	case oryx.KindPairingFailed:
		s.UpdateDevice(func(d *state.Device) { d.Paired = false; d.Status = "pairing failed" })
	case oryx.KindPairingInput:
		s.UpdateDevice(func(d *state.Device) {
			d.Status = "firmware too old: requires key-sequence pairing; update your layout in Oryx"
		})
	case oryx.KindLayer:
		s.SetLayer(e.Layer)
	case oryx.KindKeyDown:
		s.Key(e.Row, e.Col, true)
	case oryx.KindKeyUp:
		s.Key(e.Row, e.Col, false)
	case oryx.KindError:
		log.Printf("device: keyboard error 0x%02x", e.Code)
	}
}

// Sim is a fake keyboard driven by Inject, for testing without hardware.
type Sim struct {
	store *state.Store
}

func NewSim(store *state.Store, firmware string) *Sim {
	store.UpdateDevice(func(d *state.Device) {
		*d = state.Device{Connected: true, Paired: true, Mode: "sim", Product: "Voyager (simulated)",
			ProductID: 0x1977, Firmware: firmware, Protocol: 6, Status: "connected (simulated)"}
	})
	return &Sim{store: store}
}

func (s *Sim) SetLayer(n int) error {
	s.store.SetLayer(n)
	return nil
}

func (s *Sim) Inject(kind string, a, b int) error {
	switch kind {
	case "layer":
		s.store.SetLayer(a)
	case "keydown", "keyup", "tap":
		idx := a
		if idx < 0 || idx >= len(s.store.Geometry().Keys) {
			return fmt.Errorf("key index %d out of range", idx)
		}
		k := s.store.Geometry().Keys[idx]
		if kind != "keyup" {
			Apply(s.store, oryx.Event{Kind: oryx.KindKeyDown, Row: k.Row, Col: k.Col})
		}
		if kind == "tap" {
			time.AfterFunc(150*time.Millisecond, func() {
				Apply(s.store, oryx.Event{Kind: oryx.KindKeyUp, Row: k.Row, Col: k.Col})
			})
		} else if kind == "keyup" {
			Apply(s.store, oryx.Event{Kind: oryx.KindKeyUp, Row: k.Row, Col: k.Col})
		}
	default:
		return fmt.Errorf("unknown inject kind %q (layer, keydown, keyup, tap)", kind)
	}
	return nil
}

func sleep(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}
