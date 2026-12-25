package gui

import (
	"fmt"
	"image/color"
	"math"
	"slices"
	"strings"
)

// Heatmap scales: how presses become an intensity from 0 to 1. All but
// HeatRank compare a key with the most used one on the layer.
const (
	HeatSqrt   = "sqrt"   // keeps a few keys such as Space from hiding the rest
	HeatLinear = "linear" // true proportions
	HeatLog    = "log"    // brings out rarely used keys
	HeatRank   = "rank"   // evenly spread, by order of use
)

// Heatmap styles: how the intensity is drawn.
const (
	HeatFill = "fill" // tint the key
	HeatBar  = "bar"  // a bar at the bottom edge; the key keeps its colors
)

var (
	HeatScales = []string{HeatSqrt, HeatLinear, HeatLog, HeatRank}
	HeatStyles = []string{HeatFill, HeatBar}
)

type HeatmapOptions struct {
	Visible      bool
	Scale, Style string // empty = the first of HeatScales, HeatStyles
}

func (o HeatmapOptions) Validate() error {
	if o.Scale != "" && !slices.Contains(HeatScales, o.Scale) {
		return fmt.Errorf("heatmap scale: want one of %v, got %q", HeatScales, o.Scale)
	}
	if o.Style != "" && !slices.Contains(HeatStyles, o.Style) {
		return fmt.Errorf("heatmap style: want one of %v, got %q", HeatStyles, o.Style)
	}
	return nil
}

// Update applies space-separated changes: show, hide, toggle, scale=NAME or
// style=NAME. It also returns the changed settings by `run` flag name.
func (o HeatmapOptions) Update(changes string) (HeatmapOptions, map[string]any, error) {
	set := map[string]any{}
	for _, c := range strings.Fields(changes) {
		name, value, _ := strings.Cut(c, "=")
		switch {
		case c == "show" || c == "hide" || c == "toggle":
			o.Visible = c == "show" || c == "toggle" && !o.Visible
			set["heatmap-visible"] = o.Visible
		case name == "scale" && value != "":
			o.Scale = value
			set["heatmap-scale"] = value
		case name == "style" && value != "":
			o.Style = value
			set["heatmap-style"] = value
		default:
			return o, nil, fmt.Errorf("heatmap: want show, hide, toggle, scale=NAME or style=NAME, got %q", c)
		}
	}
	return o, set, o.Validate()
}

// heatLevels converts the totals of a layer's keys to intensities.
func heatLevels(scale string, totals []int) []float64 {
	used := slices.DeleteFunc(slices.Clone(totals), func(n int) bool { return n <= 0 })
	slices.Sort(used)
	used = slices.Compact(used)
	levels := make([]float64, len(totals))
	for i, n := range totals {
		if n <= 0 {
			continue
		}
		most := used[len(used)-1]
		switch scale {
		case HeatLinear:
			levels[i] = float64(n) / float64(most)
		case HeatLog:
			levels[i] = math.Log1p(float64(n)) / math.Log1p(float64(most))
		case HeatRank:
			rank, _ := slices.BinarySearch(used, n)
			levels[i] = float64(rank+1) / float64(len(used))
		default:
			levels[i] = math.Sqrt(float64(n) / float64(most))
		}
	}
	return levels
}

// mix blends from a (t = 0) to b (t = 1).
func mix(a, b color.NRGBA, t float64) color.NRGBA {
	ch := func(x, y uint8) uint8 { return uint8(math.Round(float64(x) + (float64(y)-float64(x))*t)) }
	return color.NRGBA{R: ch(a.R, b.R), G: ch(a.G, b.G), B: ch(a.B, b.B), A: ch(a.A, b.A)}
}

// textOn is a readable text color for the background bg.
func textOn(bg color.NRGBA) color.NRGBA {
	if 0.299*float64(bg.R)+0.587*float64(bg.G)+0.114*float64(bg.B) > 150 {
		return rgb(0x1b1d22)
	}
	return rgb(0xffffff)
}
