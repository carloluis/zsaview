package gui

import "testing"

func TestParseLayerColors(t *testing.T) {
	got, err := ParseLayerColors("0=#ff8800, 3=00aaff")
	if err != nil {
		t.Fatal(err)
	}
	if got[0] != rgb(0xff8800) || got[3] != rgb(0x00aaff) || len(got) != 2 {
		t.Errorf("got %v", got)
	}
	for _, bad := range []string{"x=#ffffff", "1=#fff", "1", "-1=#ffffff"} {
		if _, err := ParseLayerColors(bad); err == nil {
			t.Errorf("%q: expected error", bad)
		}
	}
}

func TestSwatchColor(t *testing.T) {
	cust, _ := ParseLayerColors("1=#123456")
	cases := []struct {
		mode, oryx string
		layer      int
		want       uint32
		shown      bool
	}{
		{SwatchOff, "#ff0000", 0, 0, false},
		{SwatchOryx, "#ff0000", 0, 0xff0000, true},
		{SwatchOryx, "", 0, 0, false},
		{SwatchPalette, "#ff0000", 1, 0xff0000, true}, // Oryx color wins
		{SwatchPalette, "", 1, 0x123456, true},        // custom fallback
		{SwatchPalette, "", 9, 0xa3be8c, true},        // palette wraps
	}
	dark, _ := Preset("dark")
	for _, c := range cases {
		got, shown := swatchColor(c.mode, c.layer, c.oryx, cust, dark.LayerPalette)
		if shown != c.shown || (shown && got != rgb(c.want)) {
			t.Errorf("%+v: got %v shown=%v", c, got, shown)
		}
	}
}
