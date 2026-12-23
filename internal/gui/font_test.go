package gui

import (
	"bytes"
	"encoding/binary"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
	"github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/fontscan"
)

// collection packs standalone TrueType fonts into a .ttc.
func collection(fonts ...[]byte) []byte {
	be := binary.BigEndian
	out := be.AppendUint32([]byte("ttcf\x00\x01\x00\x00"), uint32(len(fonts)))
	start := len(out) + 4*len(fonts)
	var body []byte
	for _, f := range fonts {
		base := uint32(start + len(body))
		out = be.AppendUint32(out, base)
		f = bytes.Clone(f)
		for t := range int(be.Uint16(f[4:])) {
			off := f[12+16*t+8:]
			be.PutUint32(off, be.Uint32(off)+base) // offsets are relative to the file
		}
		body = append(body, f...)
		for len(body)%4 != 0 {
			body = append(body, 0)
		}
	}
	return append(out, body...)
}

func TestExtractFaceFromCollection(t *testing.T) {
	regular, bold := theme.DefaultTextFont().Content(), theme.DefaultTextBoldFont().Content()
	ttc := collection(regular, bold)
	for i, want := range []font.Weight{font.WeightNormal, font.WeightBold} {
		b, err := extractFace(ttc, i)
		if err != nil {
			t.Fatal(err)
		}
		face, err := font.ParseTTF(bytes.NewReader(b))
		if err != nil {
			t.Fatalf("face %d: %v", i, err)
		}
		if got := face.Describe().Aspect.Weight; got != want {
			t.Errorf("face %d: weight %v, want %v", i, got, want)
		}
	}
	for name, bad := range map[string][]byte{"truncated": ttc[:len(ttc)/2], "header only": ttc[:8]} {
		if _, err := extractFace(bad, 1); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
	if _, err := extractFace(ttc, 2); err == nil {
		t.Error("index out of range: expected error")
	}
	if b, err := extractFace(regular, 0); err != nil || !bytes.Equal(b, regular) {
		t.Errorf("single fonts must pass through: %v", err)
	}
}

func TestPickFaces(t *testing.T) {
	face := func(family, file string, style font.Style, weight font.Weight, stretch font.Stretch) fontscan.Footprint {
		return fontscan.Footprint{Family: family, Location: fontscan.Location{File: file},
			Aspect: font.Aspect{Style: style, Weight: weight, Stretch: stretch}}
	}
	const up, it = font.StyleNormal, font.StyleItalic
	all := []fontscan.Footprint{
		face("myfont", "light", up, font.WeightLight, 1),
		face("myfont", "italic", it, font.WeightNormal, 1),
		face("myfont", "condensed", up, font.WeightNormal, font.StretchCondensed),
		face("myfont", "regular", up, font.WeightNormal, 1),
		face("myfont", "bold", up, font.WeightBold, 1),
		face("myfontmono", "other", up, font.WeightNormal, 1),
		face("thinonly", "thin", up, font.WeightThin, 1),
		face("odd", "Odd-Regular.otf", up, 325, 1),
		face("odd", "Odd-Medium.otf", up, 350, 1),
		face("odd", "Odd-Bold.otf", up, font.WeightNormal, 1),
		face("odd", "Odd-SemiBold.otf", up, font.WeightBold, 1),
	}
	r, b, ok := pickFaces(all, "My Font")
	if !ok || r.File != "regular" || b.File != "bold" {
		t.Errorf("got %q %q %v", r.File, b.File, ok)
	}
	r, b, ok = pickFaces(all, "Odd")
	if !ok || r.File != "Odd-Regular.otf" || b.File != "Odd-Bold.otf" {
		t.Errorf("file names should beat declared weights: got %q %q %v", r.File, b.File, ok)
	}
	r, b, ok = pickFaces(all, "Thin Only")
	if !ok || r.File != "thin" || b.File != "thin" {
		t.Errorf("single-face family: got %q %q %v", r.File, b.File, ok)
	}
	if _, _, ok := pickFaces(all, "missing"); ok {
		t.Error("unknown family must not match")
	}
}

func TestThemeUsesCustomFontForLabels(t *testing.T) {
	custom := fyne.NewStaticResource("custom.ttf", nil)
	th := appTheme{Theme: theme.DefaultTheme(), font: Font{regular: custom, bold: custom}}
	for _, s := range []fyne.TextStyle{{}, {Bold: true}} {
		if th.Font(s) != fyne.Resource(custom) {
			t.Errorf("%+v: want the custom font", s)
		}
	}
	if th.Font(fyne.TextStyle{Monospace: true}) == fyne.Resource(custom) {
		t.Error("status line must stay monospace")
	}
}
