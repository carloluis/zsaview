package keyboard

import (
	"math"
	"slices"
	"testing"
)

func TestWithSplitGap(t *testing.T) {
	if !slices.Equal(Voyager.WithSplitGap(DefaultSplitGap).Keys, Voyager.Keys) {
		t.Error("default gap must keep the physical layout")
	}
	for _, gap := range []float64{0, 0.5, 1, 2, 3, MaxSplitGap} {
		g := Voyager.WithSplitGap(gap)
		if g.Width != 12+gap || g.Height != Voyager.Height {
			t.Errorf("gap %v: size %vx%v", gap, g.Width, g.Height)
		}
		for i, a := range g.Keys {
			mirrored := false
			for j, b := range g.Keys {
				if i != j && math.Abs(a.X-b.X) < 0.999 && math.Abs(a.Y-b.Y) < 0.999 {
					t.Errorf("gap %v: keys %d and %d overlap", gap, i, j)
				}
				mirrored = mirrored || (math.Abs(a.X+b.X+1-g.Width) < 1e-9 && a.Y == b.Y)
			}
			if a.X < 0 || !mirrored {
				t.Errorf("gap %v: key %d at x=%v is out of bounds or has no mirror", gap, i, a.X)
			}
		}
	}
}

func TestVoyagerMatrixLookup(t *testing.T) {
	g := Voyager
	if len(g.Keys) != 52 {
		t.Fatalf("want 52 keys, got %d", len(g.Keys))
	}
	// spot checks from keyboard.json: k23=[4,4], k44=[10,2], k51=[11,6]
	for idx, pos := range map[int][2]int{0: {0, 1}, 23: {4, 4}, 25: {5, 1}, 44: {10, 2}, 51: {11, 6}} {
		got, ok := g.Index(pos[0], pos[1])
		if !ok || got != idx {
			t.Errorf("Index(%v) = %d,%v; want %d", pos, got, ok, idx)
		}
	}
	if _, ok := g.Index(0, 0); ok {
		t.Error("matrix [0,0] is not a key")
	}
}
