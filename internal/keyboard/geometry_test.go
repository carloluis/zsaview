package keyboard

import "testing"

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
