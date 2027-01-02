// Command zsaview shows a ZSA Voyager's layout live (current layer and key
// presses over raw HID) and exposes its state to the shell.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"zsaview/internal/app"
	"zsaview/internal/config"
	"zsaview/internal/gui"
	"zsaview/internal/heatmap"
	"zsaview/internal/ipc"
	"zsaview/internal/keyboard"
	"zsaview/internal/oryx"
)

const usage = `zsaview — live keyboard layout viewer for ZSA Voyager (Oryx raw HID)

Run the app:
  zsaview [run] [flags]          open the window (default)
      --config PATH               config file (default ~/.config/zsaview/config.json; keys are
                                  these flag names, command-line flags override it)
      --layout HASH|HASH/REV|URL  Oryx layout (default: detected from keyboard firmware)
      --layout-file PATH          load a layout saved with 'zsaview layout > PATH' instead of Oryx
      --on-top                    keep the window above other windows
      --theme NAME|FILE           theme preset (dark, light, nord, kanagawa, tokyonight, contrast)
                                  or JSON theme file
      --font NAME|FILE            label font: installed family name (e.g. Menlo) or a
                                  .ttf/.otf/.ttc file (default: built-in)
      --key-icons=false           show key names (Space, Shift, ...) instead of icons. The icons need a
                                  Nerd Font; "key-icons" in the config file can set other icons
      --tap-size F                height of the main key labels, 0.1-0.6 of the key size
      --hold-size F               height of the hold and double-tap labels, 0.05-0.4 of the key size
      --tap-weight WEIGHT         bold or normal main labels
      --hold-weight WEIGHT        bold or normal hold and double-tap labels
                                  (default for these four: the theme's)
      --split-gap N               space between the halves in key widths 0-8 (default 4);
                                  smaller values make the window narrower
      --overlay                   HUD mode: borderless, translucent, click-through, above all
                                  apps and Spaces, no Dock icon (macOS); control it via the CLI.
                                  Default: the mode last switched to; --overlay=false for the window
      --overlay-opacity F         window opacity 0.1-1 (default 0.92)
      --overlay-bg F              backdrop opacity behind the keys 0-1 (default 0.6)
      --overlay-scale F           size multiplier 0.3-3 (default 1)
      --overlay-pos POS           top-left, top, top-right, left, center, right, bottom-left,
                                  bottom (default), bottom-right; or X,Y in percent (0,0 = bottom-left)
      --overlay-name=false        hide the layer name
      --overlay-swatch=false      hide the layer color square (both off: no header row at all)
      --overlay-fade DURATION     fade out after inactivity, e.g. 3s (default 0 = never)
      --overlay-follow=false      stay on the main screen instead of following the focused app
      --dock                      overlay keeps a Dock icon but won't show over full-screen apps
                                  (macOS; default on in zsaview.app)
      --layer-swatch MODE         header layer color square: palette (default; Oryx color,
                                  else a fixed per-layer color), oryx (only if set in Oryx), off
      --layer-colors 0=#hex,...   fallback colors per layer for --layer-swatch palette
      --heatmap FILE[:FILE...]    key press totals: new presses are added to the first file, the others
                                  are only read (default: heatmap.json in the user's app data folder)
      --heatmap-enable            record key presses in the first heatmap file
      --heatmap-visible           show how often the keys are pressed
      --heatmap-style STYLE       fill (default; tint the keys) or bar (at the bottom of each key)
      --heatmap-scale SCALE       sqrt (default), linear (true proportions), log (brings out rarely used
                                  keys) or rank (evenly spread, by order of use)
      --tray=false                no menu bar icon (shows the current layer; menu controls theme and overlay)
      --headless                  no window; serve the CLI only
      --sim                       simulate a keyboard (use 'zsaview inject')
      --socket PATH               control socket (default $ZSAVIEW_SOCKET, or zsaview.sock in $TMPDIR,
                                  $XDG_RUNTIME_DIR or the user's cache folder)

Query a running instance (JSON on stdout):
  zsaview status                 full state snapshot (device, layout, layer, pressed keys, stats)
  zsaview device                 connection / firmware info
  zsaview layer                  active layer {index,title,color}
  zsaview layers                 all layers
  zsaview keys [LAYER]           resolved keys of LAYER (default: active layer)
  zsaview pressed                keys currently held down
  zsaview heatmap                key press totals, most used first
  zsaview layout                 raw Oryx layout + source info
  zsaview watch                  stream events as JSON lines (layer, keydown, keyup, device,
                                 layout, private, heatmap)

Control:
  zsaview set-layer N            switch the keyboard to layer N (Oryx SET_LAYER)
  zsaview reload                 re-fetch the layout from Oryx
  zsaview show | hide | toggle   show/hide the window or overlay
  zsaview mode window|overlay|toggle
                                 switch between the normal window and the overlay
  zsaview private on|off|toggle  ignore key presses: not shown, counted or sent to other programs
  zsaview heatmap show|hide|toggle|style=STYLE|scale=SCALE [...]
                                 show how often the keys are pressed
  zsaview set-theme NAME|FILE    switch the running instance's theme (re-run to reload a file)
  zsaview set-font NAME|FILE     switch the running instance's font ("default" resets it)
  zsaview set-gap N              change the space between the halves (0-8)
  zsaview set-overlay NAME=VALUE [, ...]
                                 update a live overlay (pos, scale, fade, opacity, bg, follow, name, swatch)
  zsaview reset                  forget saved changes (set-*, menu bar) and go back to the config file
  zsaview quit                   quit the running instance
  zsaview inject layer N | keydown K | keyup K | tap K   (--sim only; K = key index 0-51)

Themes and config (no running instance needed):
  zsaview themes                 list built-in theme presets
  zsaview theme [NAME]           print a preset as JSON, a starting point for a custom theme
  zsaview config                 show the config file in use and its settings (honours --config PATH)
  zsaview completion zsh         print a zsh completion script: source <(zsaview completion zsh)

Diagnostics:
  zsaview devices                list ZSA HID interfaces (no running instance needed)
`

// appArgs are default `run` arguments, set at link time by the macOS app bundle
// (scripts/bundle-macos.sh). They override the config file, but not saved
// changes, so the app can reopen in the mode it was last used in. A launcher script can't add them: macOS shows no
// menu bar icon when the process isn't the bundle's own executable.
var appArgs string

func main() {
	args := os.Args[1:]
	// Help never depends on the config file or a running instance.
	if wantsHelp(args) {
		fmt.Print(usage)
		return
	}
	cmd, args := command(args)
	var err error
	switch cmd {
	case "run":
		err = run(args)
	case "help":
		fmt.Print(usage)
	case "devices":
		err = printJSON(oryx.Enumerate(oryx.VendorID, 0))
	case "themes":
		err = printJSON(gui.ThemeNames())
	case "theme":
		name := "dark"
		if len(args) > 0 {
			name = args[0]
		}
		st, ok := gui.Preset(name)
		if !ok {
			err = fmt.Errorf("unknown theme %q (have %v)", name, gui.ThemeNames())
			break
		}
		err = printJSON(st)
	case "config":
		err = showConfig(args)
	case "completion":
		if len(args) != 1 || args[0] != "zsh" {
			err = errors.New("usage: zsaview completion zsh")
			break
		}
		writeZshCompletion(os.Stdout)
	default:
		err = client(cmd, args)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "zsaview:", err)
		os.Exit(1)
	}
}

// command splits the subcommand off args.
func command(args []string) (string, []string) {
	if len(args) > 0 && args[0] != "" && args[0][0] != '-' {
		return args[0], args[1:]
	}
	return "run", args
}

// runFlags holds the values of the `run` flags.
type runFlags struct {
	opts                               app.Options
	ov                                 gui.OverlayOptions
	onTop, headless, tray              *bool
	swatch, layerColors, themeArg, pos *string
	font                               *string
	splitGap                           *float64
	keyIcons                           *bool
	labels                             gui.LabelOptions
	heatmap                            *string
	heatView                           gui.HeatmapOptions
}

// newRunFlags defines the `run` flags, which are also the config file keys.
func newRunFlags() (*flag.FlagSet, *runFlags) {
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	fs.Usage = func() { fmt.Fprint(os.Stderr, usage) }
	fs.String("config", "", "")
	r := &runFlags{ov: gui.DefaultOverlay()}
	opts, ov := &r.opts, &r.ov
	fs.StringVar(&opts.Layout, "layout", "", "")
	fs.StringVar(&opts.LayoutFile, "layout-file", "", "")
	fs.StringVar(&opts.Socket, "socket", ipc.DefaultSocket(), "")
	fs.BoolVar(&opts.Sim, "sim", false, "")
	fs.StringVar(&opts.Firmware, "sim-firmware", "", "")
	r.onTop = fs.Bool("on-top", false, "")
	r.headless = fs.Bool("headless", false, "")
	r.tray = fs.Bool("tray", true, "")
	r.swatch = fs.String("layer-swatch", gui.SwatchPalette, "")
	r.layerColors = fs.String("layer-colors", "", "")
	r.themeArg = fs.String("theme", "dark", "")
	r.font = fs.String("font", "", "")
	r.keyIcons = fs.Bool("key-icons", true, "")
	fs.Float64Var(&r.labels.TapSize, "tap-size", 0, "")
	fs.Float64Var(&r.labels.HoldSize, "hold-size", 0, "")
	fs.StringVar(&r.labels.TapWeight, "tap-weight", "", "")
	fs.StringVar(&r.labels.HoldWeight, "hold-weight", "", "")
	r.splitGap = fs.Float64("split-gap", keyboard.DefaultSplitGap, "")
	r.heatmap = fs.String("heatmap", heatmap.DefaultPath(), "")
	fs.BoolVar(&opts.HeatmapRecord, "heatmap-enable", false, "")
	fs.BoolVar(&r.heatView.Visible, "heatmap-visible", false, "")
	fs.StringVar(&r.heatView.Scale, "heatmap-scale", gui.HeatScales[0], "")
	fs.StringVar(&r.heatView.Style, "heatmap-style", gui.HeatStyles[0], "")
	fs.BoolVar(&ov.Enabled, "overlay", false, "")
	fs.Float64Var(&ov.Opacity, "overlay-opacity", ov.Opacity, "")
	fs.Float64Var(&ov.BgAlpha, "overlay-bg", ov.BgAlpha, "")
	fs.Float64Var(&ov.Scale, "overlay-scale", ov.Scale, "")
	fs.DurationVar(&ov.Fade, "overlay-fade", ov.Fade, "")
	fs.BoolVar(&ov.Follow, "overlay-follow", ov.Follow, "")
	fs.BoolVar(&ov.Dock, "dock", appArgs != "", "") // on in the app bundle
	fs.BoolVar(&ov.ShowName, "overlay-name", ov.ShowName, "")
	fs.BoolVar(&ov.ShowSwatch, "overlay-swatch", ov.ShowSwatch, "")
	r.pos = fs.String("overlay-pos", "bottom", "")
	return fs, r
}

// settings are the resolved `run` options.
type settings struct {
	app      app.Options
	gui      gui.Options
	headless bool
}

// loadSettings merges the settings. Precedence: command line > saved changes >
// appArgs > config file > defaults ($ZSAVIEW_SOCKET beats the file).
func loadSettings(args []string, cfg, saved *config.File) (*settings, error) {
	fs, r := newRunFlags()
	inlineTheme, hasInlineTheme := cfg.Object("theme")
	var skip []string
	if hasInlineTheme {
		skip = append(skip, "theme")
	}
	customIcons, hasCustomIcons := cfg.Object("key-icons")
	if hasCustomIcons {
		skip = append(skip, "key-icons") // the flag stays on
	}
	if os.Getenv("ZSAVIEW_SOCKET") != "" {
		skip = append(skip, "socket")
	}
	if _, err := cfg.Apply(fs, skip...); err != nil {
		return nil, err
	}
	_ = fs.Parse(strings.Fields(appArgs))
	if _, err := saved.Apply(fs); err != nil {
		return nil, err
	}
	_ = fs.Parse(args)
	ov := r.ov

	if !slices.Contains(gui.SwatchModes, *r.swatch) {
		return nil, fmt.Errorf("--layer-swatch: want one of %v, got %q", gui.SwatchModes, *r.swatch)
	}
	colors, err := gui.ParseLayerColors(*r.layerColors)
	if err != nil {
		return nil, fmt.Errorf("--layer-colors: %w", err)
	}
	if ov.PosX, ov.PosY, err = gui.ParseOverlayPos(*r.pos); err != nil {
		return nil, fmt.Errorf("--overlay-pos: %w", err)
	}
	if err := ov.Validate(); err != nil {
		return nil, err
	}
	if err := gui.ValidateSplitGap(*r.splitGap); err != nil {
		return nil, fmt.Errorf("--split-gap: %w", err)
	}
	if err := r.labels.Validate(); err != nil {
		return nil, err
	}
	if err := r.heatView.Validate(); err != nil {
		return nil, err
	}
	r.opts.Heatmap = filepath.SplitList(*r.heatmap)
	if r.opts.HeatmapRecord && len(r.opts.Heatmap) == 0 {
		return nil, errors.New("--heatmap-enable: no --heatmap file to record in")
	}
	var style gui.Style
	themeName := ""
	_, savedTheme := saved.Settings["theme"]
	if hasInlineTheme && !savedTheme && !config.FlagGiven(args, "theme") {
		style, err = gui.ParseStyle(cfg.Path+" (theme)", inlineTheme)
	} else {
		style, err = gui.LoadStyle(*r.themeArg)
		themeName = *r.themeArg
	}
	if err != nil {
		return nil, err
	}
	icons := gui.KeyIcons{Enabled: *r.keyIcons}
	if hasCustomIcons {
		if icons.Custom, err = gui.ParseKeyIcons(customIcons); err != nil {
			return nil, fmt.Errorf("config %s: \"key-icons\": %w", cfg.Path, err)
		}
	}
	var labelFont gui.Font
	if !*r.headless {
		if labelFont, err = gui.LoadFont(*r.font); err != nil {
			return nil, err
		}
	}
	return &settings{app: r.opts, headless: *r.headless,
		gui: gui.Options{OnTop: *r.onTop, Socket: r.opts.Socket, Swatch: *r.swatch, LayerColors: colors,
			Overlay: ov, Style: style, ThemeName: themeName, Tray: *r.tray, SplitGap: *r.splitGap,
			Font: labelFont, KeyIcons: icons, Labels: r.labels, Heatmap: r.heatView}}, nil
}

// loadWithSaved is loadSettings with the changes saved at savedPath. If they no
// longer work, e.g. because a theme file is gone, it warns and ignores them.
func loadWithSaved(args []string, cfg *config.File, savedPath string) (*settings, error) {
	none := &config.File{}
	saved, savedErr := config.Load(savedPath, false)
	if savedErr == nil {
		s, err := loadSettings(args, cfg, saved)
		if err == nil || len(saved.Settings) == 0 {
			return s, err
		}
		savedErr = err
	}
	s, err := loadSettings(args, cfg, none)
	if err == nil {
		fmt.Fprintf(os.Stderr, "zsaview: warning: ignoring the saved changes in %s: %v\n", savedPath, savedErr)
	}
	return s, err
}

func run(args []string) error {
	cfgPath, explicit := config.PathFromArgs(args)
	cfg, err := config.Load(cfgPath, explicit)
	if err != nil {
		return err
	}
	fs, _ := newRunFlags()
	for _, w := range cfg.Unknown(fs) {
		fmt.Fprintln(os.Stderr, "zsaview: warning:", w)
	}
	savedPath := config.SavedPath(cfgPath)
	s, err := loadWithSaved(args, cfg, savedPath)
	if err != nil {
		return err
	}

	a, err := app.Start(s.app)
	if err != nil {
		return err
	}
	defer a.Close()
	if s.headless {
		fmt.Fprintf(os.Stderr, "zsaview: serving %s (Ctrl-C to quit)\n", s.app.Socket)
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
		quit := make(chan struct{})
		var once sync.Once
		a.SetUI(func(action, _ string) error {
			if action != "quit" {
				return fmt.Errorf("no window (running --headless); only quit is supported")
			}
			// Let the CLI reply go out before shutting down.
			time.AfterFunc(100*time.Millisecond, func() { once.Do(func() { close(quit) }) })
			return nil
		})
		select {
		case <-sig:
		case <-quit:
		}
		return nil
	}
	s.gui.Control = a.SetUI
	if savedPath != "" {
		s.gui.Save = func(changes map[string]any) error { return config.Save(savedPath, changes) }
	}
	s.gui.Reset = func() (gui.Options, error) { return resetSaved(args, cfgPath, explicit, savedPath) }
	gui.Run(a.Store, s.gui)
	return nil
}

// resetSaved deletes the saved changes and returns the options without them,
// from the config file as it is now.
func resetSaved(args []string, cfgPath string, explicit bool, savedPath string) (gui.Options, error) {
	cfg, err := config.Load(cfgPath, explicit)
	if err != nil {
		return gui.Options{}, err
	}
	s, err := loadSettings(args, cfg, &config.File{})
	if err != nil {
		return gui.Options{}, err
	}
	if err := os.Remove(savedPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return gui.Options{}, err
	}
	return s.gui, nil
}

func client(cmd string, args []string) error {
	cfgPath, explicit := config.PathFromArgs(args)
	cfg, err := config.Load(cfgPath, explicit)
	if err != nil {
		return err
	}
	defSocket := ipc.DefaultSocket()
	if s, ok, err := cfg.String("socket"); err != nil {
		return err
	} else if ok && os.Getenv("ZSAVIEW_SOCKET") == "" {
		defSocket = s
	}
	fs := flag.NewFlagSet(cmd, flag.ExitOnError)
	socket := fs.String("socket", defSocket, "control socket")
	fs.String("config", "", "config file")
	args, err = parseMixed(fs, args)
	if err != nil {
		return err
	}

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
	case "show", "hide", "toggle", "reset", "quit":
		req = ipc.Request{Cmd: "ui", Kind: cmd}
	case "heatmap":
		if len(args) > 0 {
			req = ipc.Request{Cmd: "ui", Kind: "heatmap", Arg: strings.Join(args, " ")}
		}
	case "mode":
		if len(args) < 1 {
			return fmt.Errorf("mode: want window, overlay or toggle")
		}
		req = ipc.Request{Cmd: "ui", Kind: "mode", Arg: args[0]}
	case "private":
		if len(args) < 1 {
			return fmt.Errorf("private: want on, off or toggle")
		}
		req.Kind = args[0]
	case "set-theme":
		if len(args) < 1 {
			return fmt.Errorf("set-theme: missing preset name or theme file")
		}
		arg := args[0]
		if _, err := os.Stat(arg); err == nil {
			arg, _ = filepath.Abs(arg) // the server may run in another directory
		}
		req = ipc.Request{Cmd: "ui", Kind: "theme", Arg: arg}
	case "set-font":
		if len(args) < 1 {
			return fmt.Errorf(`set-font: missing family name, font file or "default"`)
		}
		arg := args[0]
		if gui.IsFontFile(arg) {
			arg, _ = filepath.Abs(arg) // the server may run in another directory
		}
		req = ipc.Request{Cmd: "ui", Kind: "font", Arg: arg}
	case "set-gap":
		if len(args) < 1 {
			return fmt.Errorf("set-gap: missing gap in key widths (0-8)")
		}
		req = ipc.Request{Cmd: "ui", Kind: "gap", Arg: args[0]}
	case "set-overlay":
		update, err := gui.ParseOverlayUpdate(args)
		if err != nil {
			return err
		}
		arg, err := json.Marshal(update)
		if err != nil {
			return err
		}
		req = ipc.Request{Cmd: "ui", Kind: "overlay", Arg: string(arg)}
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

// parseMixed parses flags placed before, between or after the arguments, and
// returns the arguments. The flag package stops at the first argument, and
// takes negative numbers for flags. All flags in fs must take a value.
func parseMixed(fs *flag.FlagSet, args []string) ([]string, error) {
	var rest []string
	for len(args) > 0 {
		a := args[0]
		if a == "--" {
			return append(rest, args[1:]...), nil
		}
		_, err := strconv.ParseFloat(a, 64)
		if err == nil || a == "-" || !strings.HasPrefix(a, "-") {
			rest = append(rest, a)
			args = args[1:]
			continue
		}
		n := 1
		if !strings.Contains(a, "=") {
			n = min(2, len(args)) // the value is the next argument
		}
		if err := fs.Parse(args[:n]); err != nil {
			return nil, err
		}
		args = args[n:]
	}
	return rest, nil
}

// wantsHelp reports whether -h, -help or --help appears before "--".
func wantsHelp(args []string) bool {
	for _, a := range args {
		switch a {
		case "--":
			return false
		case "-h", "-help", "--help":
			return true
		}
	}
	return false
}

// showConfig prints which config file is used, its settings and warnings.
func showConfig(args []string) error {
	path, explicit := config.PathFromArgs(args)
	cfg, err := config.Load(path, explicit)
	if err != nil {
		return err
	}
	fs, _ := newRunFlags()
	warnings := cfg.Unknown(fs)
	if warnings == nil {
		warnings = []string{}
	}
	savedPath := config.SavedPath(path)
	saved, err := config.Load(savedPath, false)
	if err != nil {
		warnings = append(warnings, err.Error())
		saved = &config.File{}
	}
	return printJSON(map[string]any{
		"saved_path":   savedPath,
		"saved":        saved.Settings,
		"path":         path,
		"default_path": config.DefaultPath(),
		"loaded":       cfg.Path != "",
		"settings":     cfg.Settings,
		"warnings":     warnings,
	})
}

func printJSON(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}
