package main

import (
	"flag"
	"fmt"
	"io"
	"sort"
	"strings"

	"zsaview/internal/gui"
)

var subcommands = [][2]string{
	{"run", "open the window (default)"},
	{"status", "full state snapshot"},
	{"device", "connection and firmware info"},
	{"layer", "active layer"},
	{"layers", "all layers"},
	{"keys", "resolved keys of a layer"},
	{"pressed", "keys currently held down"},
	{"heatmap", "key press totals, or show/hide the heatmap"},
	{"layout", "raw Oryx layout and source info"},
	{"watch", "stream events as JSON lines"},
	{"set-layer", "switch the keyboard to a layer"},
	{"reload", "re-fetch the layout from Oryx"},
	{"show", "show the window or overlay"},
	{"hide", "hide the window or overlay"},
	{"toggle", "show or hide the window or overlay"},
	{"mode", "switch between window and overlay"},
	{"private", "ignore key presses"},
	{"set-theme", "switch the running theme"},
	{"set-font", "switch the running font"},
	{"set-gap", "change the space between the halves"},
	{"set-overlay", "update a live overlay"},
	{"reset", "forget saved changes"},
	{"quit", "quit the running instance"},
	{"inject", "simulate input (--sim only)"},
	{"themes", "list built-in theme presets"},
	{"theme", "print a preset as JSON"},
	{"config", "show the config file and its settings"},
	{"devices", "list ZSA HID interfaces"},
	{"completion", "print a shell completion script"},
	{"help", "show usage"},
}

var overlayPositions = []string{"top-left", "top", "top-right", "left", "center", "right", "bottom-left", "bottom", "bottom-right"}

func flagAction(name string) string {
	list := func(v []string) string { return "(" + strings.Join(v, " ") + ")" }
	switch name {
	case "config", "layout-file", "heatmap", "socket", "font":
		return "_files"
	case "theme":
		return "_zsaview_theme"
	case "heatmap-style":
		return list(gui.HeatStyles)
	case "heatmap-scale":
		return list(gui.HeatScales)
	case "tap-weight", "hold-weight":
		return "(bold normal)"
	case "layer-swatch":
		return list(gui.SwatchModes)
	case "overlay-pos":
		return list(overlayPositions)
	}
	return " "
}

func writeZshCompletion(w io.Writer) {
	themes := gui.ThemeNames()
	fs, _ := newRunFlags()

	var specs []string
	fs.VisitAll(func(f *flag.Flag) {
		if b, ok := f.Value.(interface{ IsBoolFlag() bool }); ok && b.IsBoolFlag() {
			specs = append(specs, fmt.Sprintf("'--%s'", f.Name))
			return
		}
		specs = append(specs, fmt.Sprintf("'--%s=:%s:%s'", f.Name, f.Name, flagAction(f.Name)))
	})

	var cmds []string
	for _, c := range subcommands {
		cmds = append(cmds, fmt.Sprintf("'%s:%s'", c[0], c[1]))
	}
	sort.Strings(cmds)

	fmt.Fprintf(w, `#compdef zsaview

_zsaview_theme() {
  _alternative 'themes:theme:(%[1]s)' 'files:file:_files'
}

_zsaview() {
  local curcontext="$curcontext" state line
  typeset -A opt_args
  local -a cmds=(%[2]s)

  _arguments -C \
    %[3]s \
    '1: :->cmd' \
    '*:: :->args'

  case $state in
    cmd)
      _describe -t commands command cmds
      ;;
    args)
      case $line[1] in
        theme) compadd %[1]s ;;
        set-theme) _zsaview_theme ;;
        set-font) _files ;;
        mode) compadd window overlay toggle ;;
        private) compadd on off toggle ;;
        completion) compadd zsh ;;
        heatmap) compadd show hide toggle style= scale= ;;
        set-overlay) compadd pos= scale= fade= opacity= bg= follow= name= swatch= ;;
        inject) compadd layer keydown keyup tap ;;
        layout-file) _files ;;
      esac
      ;;
  esac
}

if [ "$funcstack[1]" = "_zsaview" ]; then
  _zsaview "$@"
else
  compdef _zsaview zsaview
fi
`, strings.Join(themes, " "), strings.Join(cmds, " "), strings.Join(specs, " \\\n    "))
}
