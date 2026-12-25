// Package app wires the device, store, layout loader and CLI server together.
package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	"zsaview/internal/device"
	"zsaview/internal/heatmap"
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

	Heatmap       []string // files with key press totals; new presses go to the first
	HeatmapRecord bool
}

type App struct {
	Store *state.Store
	Ctl   device.Controller

	opts   Options
	srv    *ipc.Server
	ctx    context.Context
	cancel context.CancelFunc
	saved  <-chan struct{} // closed when the heatmap is saved after cancel

	fetch, download fetchFunc // layout.Load and layout.Download, except in tests
	retryMin        time.Duration

	mu       sync.Mutex
	ref      *layout.Ref // the wanted layout
	shown    layout.Ref  // the layout in the store
	stopLoad context.CancelFunc
}

type fetchFunc func(ctx context.Context, ref layout.Ref, geometry string) (*layout.Layout, string, error)

// Failed layout loads are retried after retryMin, doubling up to retryMax.
const (
	retryMin = 5 * time.Second
	retryMax = 5 * time.Minute
)

var errSuperseded = errors.New("interrupted by another layout load")

func Start(opts Options) (*App, error) {
	ctx, cancel := context.WithCancel(context.Background())
	a := &App{Store: state.New(keyboard.Voyager), opts: opts, ctx: ctx, cancel: cancel,
		fetch: layout.Load, download: layout.Download, retryMin: retryMin}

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
		a.load(ref, false)
	}
	if opts.LayoutFile == "" && opts.Layout == "" {
		go a.followFirmware(ctx)
	}
	// Simulated presses would spoil the totals.
	a.saved = heatmap.Start(ctx, a.Store, opts.Heatmap, opts.HeatmapRecord && !opts.Sim)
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
		a.load(ref, false)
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

// load gets ref in the background, replacing any load still in progress, and
// retries until a layout for ref is shown. The first attempt's result is sent
// on the returned channel. A reload must reach Oryx: its first attempt doesn't
// fall back to the cache.
func (a *App) load(ref layout.Ref, reload bool) <-chan error {
	a.mu.Lock()
	if a.stopLoad != nil {
		a.stopLoad()
	}
	ctx, cancel := context.WithCancel(a.ctx)
	a.ref, a.stopLoad = &ref, cancel
	a.mu.Unlock()

	first := make(chan error, 1)
	go func() {
		defer cancel()
		fetch := a.fetch
		if reload {
			fetch = a.download
		}
		logged := ""
		for delay := a.retryMin; ; delay = min(2*delay, retryMax) {
			l, src, err := fetch(ctx, ref, keyboard.Voyager.Name)
			done, err := a.finishLoad(ctx, ref, l, src, err)
			if err != nil && err != errSuperseded && err.Error() != logged {
				logged = err.Error()
				log.Printf("layout %s: %v", ref, err)
			}
			select {
			case first <- err:
			default:
			}
			if done {
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(delay):
			}
			fetch = a.fetch
		}
	}()
	return first
}

// finishLoad stores the outcome of one attempt; done means no retry is needed.
func (a *App) finishLoad(ctx context.Context, ref layout.Ref, l *layout.Layout, src string, err error) (done bool, _ error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if ctx.Err() != nil { // a newer load owns the state now
		return true, errSuperseded
	}
	if err == nil {
		a.shown = ref
		a.Store.SetLayout(l, src)
		return true, nil
	}
	if a.shown == ref { // failed reload: the layout on screen is still right
		return true, err
	}
	a.Store.SetLayoutError(err)
	return false, err
}

// Reload re-fetches the current layout from Oryx and waits for the result.
func (a *App) Reload() error {
	a.mu.Lock()
	ref := a.ref
	a.mu.Unlock()
	if ref == nil {
		return errors.New("no Oryx layout to reload")
	}
	return <-a.load(*ref, true)
}

// SetUI exposes window actions (show, hide, toggle, theme, quit) to the CLI.
func (a *App) SetUI(fn func(action, arg string) error) { a.srv.SetUI(fn) }

func (a *App) Close() {
	a.cancel()
	a.srv.Close()
	if a.saved != nil {
		select {
		case <-a.saved:
		case <-time.After(5 * time.Second): // e.g. an unreachable network folder
			log.Print("heatmap: gave up saving")
		}
	}
}
