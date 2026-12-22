// Package keyboard holds physical geometry for supported ZSA boards.
package keyboard

import (
	"fmt"
	"slices"
)

// Key is one physical key. Index is the Oryx key order (also QMK's kNN label).
type Key struct {
	Index int     `json:"index"`
	Row   int     `json:"row"`
	Col   int     `json:"col"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
}

type Geometry struct {
	Name          string
	Width, Height float64 // in key units
	Keys          []Key
	byPos         map[[2]int]int
}

// Index returns the key index for a matrix position.
func (g *Geometry) Index(row, col int) (int, bool) {
	i, ok := g.byPos[[2]int{row, col}]
	return i, ok
}

func (g *Geometry) Label(i int) string { return fmt.Sprintf("k%02d", i) }

func newGeometry(name string, keys []Key) *Geometry {
	g := &Geometry{Name: name, Keys: keys, byPos: map[[2]int]int{}}
	for i := range g.Keys {
		k := &g.Keys[i]
		k.Index = i
		g.byPos[[2]int{k.Row, k.Col}] = i
		g.Width = max(g.Width, k.X+1)
		g.Height = max(g.Height, k.Y+1)
	}
	return g
}

// The split gap is the space between the two halves' finger columns, in key units.
const (
	DefaultSplitGap = 4.0
	MaxSplitGap     = 8.0
)

// WithSplitGap returns a copy of g, which must have the default gap, with the
// halves moved gap units apart. Thumb keys reach one unit into the gap from
// each side, so below 2 units they move back under their own half.
func (g *Geometry) WithSplitGap(gap float64) *Geometry {
	tuck := max(0, 2-gap) / 2
	keys := slices.Clone(g.Keys)
	for i := range keys {
		k := &keys[i]
		right := k.Row >= 6 // matrix rows 0-5 are the left half
		if right {
			k.X += gap - DefaultSplitGap
		}
		switch k.Row {
		case 5: // left thumbs
			k.X -= tuck
		case 11: // right thumbs
			k.X += tuck
		}
	}
	return newGeometry(g.Name, keys)
}

// Voyager geometry from zsa/qmk_firmware keyboards/zsa/voyager/keyboard.json,
// ordered k00..k51 (left half, then right half), which matches Oryx's order.
var Voyager = newGeometry("voyager", []Key{
	// left: 4 rows x 6 cols
	{Row: 0, Col: 1, X: 0, Y: 0.5}, {Row: 0, Col: 2, X: 1, Y: 0.5}, {Row: 0, Col: 3, X: 2, Y: 0.25},
	{Row: 0, Col: 4, X: 3, Y: 0}, {Row: 0, Col: 5, X: 4, Y: 0.25}, {Row: 0, Col: 6, X: 5, Y: 0.5},
	{Row: 1, Col: 1, X: 0, Y: 1.5}, {Row: 1, Col: 2, X: 1, Y: 1.5}, {Row: 1, Col: 3, X: 2, Y: 1.25},
	{Row: 1, Col: 4, X: 3, Y: 1}, {Row: 1, Col: 5, X: 4, Y: 1.25}, {Row: 1, Col: 6, X: 5, Y: 1.5},
	{Row: 2, Col: 1, X: 0, Y: 2.5}, {Row: 2, Col: 2, X: 1, Y: 2.5}, {Row: 2, Col: 3, X: 2, Y: 2.25},
	{Row: 2, Col: 4, X: 3, Y: 2}, {Row: 2, Col: 5, X: 4, Y: 2.25}, {Row: 2, Col: 6, X: 5, Y: 2.5},
	{Row: 3, Col: 1, X: 0, Y: 3.5}, {Row: 3, Col: 2, X: 1, Y: 3.5}, {Row: 3, Col: 3, X: 2, Y: 3.25},
	{Row: 3, Col: 4, X: 3, Y: 3}, {Row: 3, Col: 5, X: 4, Y: 3.25}, {Row: 4, Col: 4, X: 5, Y: 3.5},
	// left thumbs
	{Row: 5, Col: 0, X: 5, Y: 4.5}, {Row: 5, Col: 1, X: 6, Y: 4.75},
	// right: 4 rows x 6 cols
	{Row: 6, Col: 0, X: 10, Y: 0.5}, {Row: 6, Col: 1, X: 11, Y: 0.25}, {Row: 6, Col: 2, X: 12, Y: 0},
	{Row: 6, Col: 3, X: 13, Y: 0.25}, {Row: 6, Col: 4, X: 14, Y: 0.5}, {Row: 6, Col: 5, X: 15, Y: 0.5},
	{Row: 7, Col: 0, X: 10, Y: 1.5}, {Row: 7, Col: 1, X: 11, Y: 1.25}, {Row: 7, Col: 2, X: 12, Y: 1},
	{Row: 7, Col: 3, X: 13, Y: 1.25}, {Row: 7, Col: 4, X: 14, Y: 1.5}, {Row: 7, Col: 5, X: 15, Y: 1.5},
	{Row: 8, Col: 0, X: 10, Y: 2.5}, {Row: 8, Col: 1, X: 11, Y: 2.25}, {Row: 8, Col: 2, X: 12, Y: 2},
	{Row: 8, Col: 3, X: 13, Y: 2.25}, {Row: 8, Col: 4, X: 14, Y: 2.5}, {Row: 8, Col: 5, X: 15, Y: 2.5},
	{Row: 10, Col: 2, X: 10, Y: 3.5}, {Row: 9, Col: 1, X: 11, Y: 3.25}, {Row: 9, Col: 2, X: 12, Y: 3},
	{Row: 9, Col: 3, X: 13, Y: 3.25}, {Row: 9, Col: 4, X: 14, Y: 3.5}, {Row: 9, Col: 5, X: 15, Y: 3.5},
	// right thumbs
	{Row: 11, Col: 5, X: 9, Y: 4.75}, {Row: 11, Col: 6, X: 10, Y: 4.5},
})

// ForProduct returns the geometry for a USB product ID (Voyager only for now).
func ForProduct(pid uint16) (*Geometry, bool) {
	if pid == 0x1977 {
		return Voyager, true
	}
	return nil, false
}
