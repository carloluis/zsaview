package gui

import "fmt"

// Label sizes, as a fraction of the key size.
const (
	minTapSize, maxTapSize   = 0.1, 0.6
	minHoldSize, maxHoldSize = 0.05, 0.4
)

// LabelOptions replace the label settings of every theme. Zero values keep the
// theme's. Hold settings also apply to double-tap labels.
type LabelOptions struct {
	TapSize, HoldSize     float64
	TapWeight, HoldWeight string // "bold" or "normal"
}

// Validate names the options after their `run` flags.
func (o LabelOptions) Validate() error {
	for _, s := range []struct {
		flag         string
		size, lo, hi float64
	}{
		{"tap-size", o.TapSize, minTapSize, maxTapSize},
		{"hold-size", o.HoldSize, minHoldSize, maxHoldSize},
	} {
		if s.size != 0 && !(s.size >= s.lo && s.size <= s.hi) { // also rejects NaN
			return fmt.Errorf("--%s: must be within %g..%g, or 0 for the theme's, got %g", s.flag, s.lo, s.hi, s.size)
		}
	}
	for _, w := range []struct{ flag, weight string }{{"tap-weight", o.TapWeight}, {"hold-weight", o.HoldWeight}} {
		switch w.weight {
		case "", "bold", "normal":
		default:
			return fmt.Errorf("--%s: want bold or normal, got %q", w.flag, w.weight)
		}
	}
	return nil
}

func (o LabelOptions) apply(s *Style) {
	if o.TapSize > 0 {
		s.TapSize = float32(o.TapSize)
	}
	if o.HoldSize > 0 {
		s.HoldSize = float32(o.HoldSize)
	}
	if o.TapWeight != "" {
		s.BoldTap = o.TapWeight == "bold"
	}
	if o.HoldWeight != "" {
		s.BoldHold = o.HoldWeight == "bold"
	}
}
