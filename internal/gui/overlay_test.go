package gui

import (
	"testing"
	"time"

	"zsaview/internal/keyboard"
)

func TestParseOverlayPos(t *testing.T) {
	x, y, err := ParseOverlayPos("50, 2")
	if err != nil || x != 0.5 || y != 0.02 {
		t.Fatalf("got %v,%v,%v", x, y, err)
	}
	for name, want := range map[string][2]float64{
		"Top-Left": {0.01, 0.98}, "center": {0.5, 0.5}, " bottom-right ": {0.99, 0.02},
	} {
		x, y, err := ParseOverlayPos(name)
		if err != nil || x != want[0] || y != want[1] {
			t.Errorf("%q: got %v,%v,%v", name, x, y, err)
		}
	}
	for _, bad := range []string{"50", "a,1", "101,0", "0,-1", "", "middle"} {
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
func (f *fakeNative) setOptions(OverlayOptions) error     { return nil }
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

func TestOverlaySizeDropsHeader(t *testing.T) {
	o := DefaultOverlay()
	full := overlaySize(keyboard.Voyager, o)
	o.ShowName, o.ShowSwatch = false, false
	bare := overlaySize(keyboard.Voyager, o)
	if bare.Width != full.Width || bare.Height >= full.Height {
		t.Fatalf("header-less overlay should be shorter: full=%v bare=%v", full, bare)
	}
}

func TestParseOverlayUpdate(t *testing.T) {
	u, err := ParseOverlayUpdate([]string{
		"pos=top-right", "scale=0.6", "fade=3s", "opacity=0.8", "follow=false",
	})
	if err != nil {
		t.Fatal(err)
	}
	o, err := u.Apply(DefaultOverlay())
	if err != nil {
		t.Fatal(err)
	}
	if o.PosX != 0.99 || o.PosY != 0.98 || o.Scale != 0.6 || o.Fade != 3*time.Second ||
		o.Opacity != 0.8 || o.Follow {
		t.Fatalf("unexpected overlay options: %+v", o)
	}
}

func TestParseOverlayUpdateValidatesMergedOptions(t *testing.T) {
	u, err := ParseOverlayUpdate([]string{"scale=0"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := u.Apply(DefaultOverlay()); err == nil {
		t.Fatal("invalid scale should fail")
	}
}

func TestFaderSetOptionsAppliesOpacityAndKeepsOptsOnError(t *testing.T) {
	n := &fakeNative{}
	f := &fader{native: n, opts: OverlayOptions{Opacity: 0.9}, visible: true}
	if err := f.setOptions(OverlayOptions{Opacity: 0.5}); err != nil {
		t.Fatal(err)
	}
	if f.opts.Opacity != 0.5 || n.alphas[len(n.alphas)-1] != 0.5 {
		t.Fatalf("opts=%+v alphas=%v", f.opts, n.alphas)
	}
	failing := &failingNative{fakeNative: n}
	f.native = failing
	if err := f.setOptions(OverlayOptions{Opacity: 0.2}); err == nil || f.opts.Opacity != 0.5 {
		t.Fatalf("failed update must not change opts: err=%v opts=%+v", err, f.opts)
	}
}

type failingNative struct{ *fakeNative }

func (failingNative) setOptions(OverlayOptions) error { return errNotReady }
