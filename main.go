// Command zsaview shows a ZSA Voyager's layout live (current layer and key
// presses over raw HID) and exposes its state to the shell.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"slices"
	"strconv"
	"syscall"

	"zsaview/internal/app"
	"zsaview/internal/gui"
	"zsaview/internal/ipc"
	"zsaview/internal/oryx"
)

const usage = `zsaview — live keyboard layout viewer for ZSA Voyager (Oryx raw HID)

Run the app:
  zsaview [run] [flags]          open the window (default)
      --layout HASH|HASH/REV|URL  Oryx layout (default: detected from keyboard firmware)
      --layout-file PATH          load a saved layout JSON instead of Oryx
      --on-top                    keep the window above other windows
      --layer-swatch MODE         header layer color square: palette (default; Oryx color,
                                  else a fixed per-layer color), oryx (only if set in Oryx), off
      --layer-colors 0=#hex,...   fallback colors per layer for --layer-swatch palette
      --headless                  no window; serve the CLI only
      --sim                       simulate a keyboard (use 'zsaview inject')
      --socket PATH               control socket (default $ZSAVIEW_SOCKET or $TMPDIR/zsaview.sock)

Query a running instance (JSON on stdout):
  zsaview status                 full state snapshot (device, layout, layer, pressed keys, stats)
  zsaview device                 connection / firmware info
  zsaview layer                  active layer {index,title,color}
  zsaview layers                 all layers
  zsaview keys [LAYER]           resolved keys of LAYER (default: active layer)
  zsaview pressed                keys currently held down
  zsaview layout                 raw Oryx layout + source info
  zsaview watch                  stream events as JSON lines (layer, keydown, keyup, device, layout)

Control:
  zsaview set-layer N            switch the keyboard to layer N (Oryx SET_LAYER)
  zsaview reload                 re-fetch the layout from Oryx
  zsaview inject layer N | keydown K | keyup K | tap K   (--sim only; K = key index 0-51)

Diagnostics:
  zsaview devices                list ZSA HID interfaces (no running instance needed)
`

func main() {
	args := os.Args[1:]
	cmd := "run"
	if len(args) > 0 && args[0] != "" && args[0][0] != '-' {
		cmd, args = args[0], args[1:]
	}
	var err error
	switch cmd {
	case "run":
		err = run(args)
	case "help", "-h", "--help":
		fmt.Print(usage)
	case "devices":
		err = printJSON(oryx.Enumerate(oryx.VendorID, 0))
	default:
		err = client(cmd, args)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "zsaview:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	fs.Usage = func() { fmt.Fprint(os.Stderr, usage) }
	var opts app.Options
	fs.StringVar(&opts.Layout, "layout", "", "")
	fs.StringVar(&opts.LayoutFile, "layout-file", "", "")
	fs.StringVar(&opts.Socket, "socket", ipc.DefaultSocket(), "")
	fs.BoolVar(&opts.Sim, "sim", false, "")
	fs.StringVar(&opts.Firmware, "sim-firmware", "", "")
	onTop := fs.Bool("on-top", false, "")
	headless := fs.Bool("headless", false, "")
	swatch := fs.String("layer-swatch", gui.SwatchPalette, "")
	layerColors := fs.String("layer-colors", "", "")
	_ = fs.Parse(args)

	if !slices.Contains(gui.SwatchModes, *swatch) {
		return fmt.Errorf("--layer-swatch: want one of %v, got %q", gui.SwatchModes, *swatch)
	}
	colors, err := gui.ParseLayerColors(*layerColors)
	if err != nil {
		return fmt.Errorf("--layer-colors: %w", err)
	}

	a, err := app.Start(opts)
	if err != nil {
		return err
	}
	defer a.Close()
	if *headless {
		fmt.Fprintf(os.Stderr, "zsaview: serving %s (Ctrl-C to quit)\n", opts.Socket)
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
		<-sig
		return nil
	}
	gui.Run(a.Store, gui.Options{OnTop: *onTop, Socket: opts.Socket, Swatch: *swatch, LayerColors: colors})
	return nil
}

func client(cmd string, args []string) error {
	fs := flag.NewFlagSet(cmd, flag.ExitOnError)
	socket := fs.String("socket", ipc.DefaultSocket(), "control socket")
	_ = fs.Parse(args)
	args = fs.Args()

	intArg := func(i int, what string) (*int, error) {
		if len(args) <= i {
			return nil, fmt.Errorf("%s: missing %s", cmd, what)
		}
		n, err := strconv.Atoi(args[i])
		if err != nil {
			return nil, fmt.Errorf("%s: bad %s %q", cmd, what, args[i])
		}
		return &n, nil
	}

	req := ipc.Request{Cmd: cmd}
	switch cmd {
	case "watch":
		return ipc.Watch(*socket, func(line []byte) bool {
			fmt.Println(string(line))
			return true
		})
	case "status", "device", "layer", "layers", "pressed", "layout", "reload":
	case "keys":
		if len(args) > 0 {
			n, err := intArg(0, "layer")
			if err != nil {
				return err
			}
			req.Layer = n
		}
	case "set-layer":
		n, err := intArg(0, "layer")
		if err != nil {
			return err
		}
		req.Layer = n
	case "inject":
		if len(args) < 1 {
			return fmt.Errorf("inject: usage: inject layer N | keydown K | keyup K | tap K")
		}
		req.Kind = args[0]
		n, err := intArg(1, "number")
		if err != nil {
			return err
		}
		if req.Kind == "layer" {
			req.Layer = n
		} else {
			req.Key = *n
		}
	default:
		return fmt.Errorf("unknown command %q (see 'zsaview help')", cmd)
	}
	data, err := ipc.Call(*socket, req)
	if err != nil {
		return err
	}
	if len(data) == 0 {
		return printJSON(map[string]bool{"ok": true})
	}
	return printJSON(data)
}

func printJSON(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}
