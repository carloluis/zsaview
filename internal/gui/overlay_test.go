package gui

import (
	"testing"
	"time"
)

func TestParseOverlayPos(t *testing.T) {
	x, y, err := ParseOverlayPos("50, 2")
	if err != nil || x != 0.5 || y != 0.02 {
		t.Fatalf("got %v,%v,%v", x, y, err)
	}
	for _, bad := range []string{"50", "a,1", "101,0", "0,-1", ""} {
		if _, _, err := ParseOverlayPos(bad); err == nil {
			t.Errorf("%q: expected error", bad)
		}
	}
}

type fakeNative struct {
	alphas  []float64
	visible bool
}

func (f *fakeNative) setup(OverlayOptions) (bool, error)  { return true, nil }
func (f *fakeNative) setAlpha(a float64, _ time.Duration) { f.alphas = append(f.alphas, a) }
func (f *fakeNative) setVisible(v bool)                   { f.visible = v }

func TestFaderHidesAfterInactivityAndRestores(t *testing.T) {
	ran := make(chan struct{}, 4)
	orig := doMain
	doMain = func(fn func()) { fn(); ran <- struct{}{} }
	defer func() { doMain = orig }()

	n := &fakeNative{}
	f := &fader{native: n, opts: OverlayOptions{Opacity: 0.9, Fade: 20 * time.Millisecond}, visible: true}
	f.activity()
	select {
	case <-ran:
	case <-time.After(time.Second):
		t.Fatal("fade timer never fired")
	}
	if !f.hidden || n.alphas[len(n.alphas)-1] != 0 {
		t.Fatalf("expected faded out, alphas=%v", n.alphas)
	}
	f.activity()
	if f.hidden || n.alphas[len(n.alphas)-1] != 0.9 {
		t.Fatalf("activity should restore opacity, alphas=%v", n.alphas)
	}

	f.setVisible(false)
	f.activity()
	f.timer.Stop()
	if n.visible || n.alphas[len(n.alphas)-1] != 0.9 {
		t.Fatalf("hidden overlay must stay hidden on activity: %+v", n)
	}
}
