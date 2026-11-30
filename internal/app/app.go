// Package app wires the device, store, layout loader and CLI server together.
package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync"

	"zsaview/internal/device"
	"zsaview/internal/ipc"
	"zsaview/internal/keyboard"
	"zsaview/internal/layout"
	"zsaview/internal/state"
)

type Options struct {
	Sim        bool
	Firmware   string // simulated firmware version (hash/revision)
	Layout     string // Oryx hash, hash/revision or URL; overrides firmware detection
	LayoutFile string
	Socket     string
}

type App struct {
	Store *state.Store
	Ctl   device.Controller

	opts   Options
	srv    *ipc.Server
	cancel context.CancelFunc

	mu  sync.Mutex
	ref *layout.Ref
}

func Start(opts Options) (*App, error) {
	ctx, cancel := context.WithCancel(context.Background())
	a := &App{Store: state.New(keyboard.Voyager), opts: opts, cancel: cancel}

	if opts.Sim {
		a.Ctl = device.NewSim(a.Store, opts.Firmware)
	} else {
		usb := device.NewUSB(a.Store)
		a.Ctl = usb
		go usb.Run(ctx)
	}

	a.srv = &ipc.Server{Store: a.Store, Ctl: a.Ctl, Reload: a.Reload}
	if err := a.srv.Listen(opts.Socket); err != nil {
		cancel()
		return nil, err
	}

	switch {
	case opts.LayoutFile != "":
		l, err := layout.LoadFile(opts.LayoutFile)
		if err != nil {
			a.Close()
			return nil, err
		}
		a.Store.SetLayout(l, opts.LayoutFile)
	case opts.Layout != "":
		ref, err := layout.ParseRef(opts.Layout)
		if err != nil {
			a.Close()
			return nil, err
		}
		a.load(ctx, ref)
	}
	if opts.LayoutFile == "" && opts.Layout == "" {
		go a.followFirmware(ctx)
	}
	return a, nil
}

// followFirmware loads the layout revision the keyboard reports it is running.
func (a *App) followFirmware(ctx context.Context) {
	ch, unsub := a.Store.Subscribe()
	defer unsub()
	last := ""
	check := func() {
		fw := a.Store.Device().Firmware
		if fw == "" || fw == last {
			return
		}
		last = fw
		ref, err := layout.ParseRef(fw)
		if err != nil {
			a.Store.SetLayoutError(fmt.Errorf("firmware %q has no Oryx layout id; use --layout", fw))
			return
		}
		a.load(ctx, ref)
	}
	check()
	for {
		select {
		case <-ctx.Done():
			return
		case e, ok := <-ch:
			if !ok {
				return
			}
			if e.Type == "device" {
				check()
			}
		}
	}
}

func (a *App) load(ctx context.Context, ref layout.Ref) {
	a.mu.Lock()
	a.ref = &ref
	a.mu.Unlock()
	go func() {
		l, src, err := layout.Load(ctx, ref, keyboard.Voyager.Name)
		if err != nil {
			log.Printf("layout %s: %v", ref, err)
			a.Store.SetLayoutError(err)
			return
		}
		a.Store.SetLayout(l, src)
	}()
}

// Reload re-fetches the current layout from Oryx.
func (a *App) Reload() error {
	a.mu.Lock()
	ref := a.ref
	a.mu.Unlock()
	if ref == nil {
		return errors.New("no Oryx layout to reload")
	}
	a.load(context.Background(), *ref)
	return nil
}

// SetUI exposes window actions (show, hide, toggle, theme, quit) to the CLI.
func (a *App) SetUI(fn func(action, arg string) error) { a.srv.SetUI(fn) }

func (a *App) Close() {
	a.cancel()
	a.srv.Close()
}
