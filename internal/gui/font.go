package gui

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"fyne.io/fyne/v2"
	"github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/fontscan"
)

// Font is the typeface of the key labels and headers; the zero value keeps
// Fyne's built-in one.
type Font struct {
	regular, bold fyne.Resource
	faces         []*font.Face // the parsed regular and bold
}

// IsFontFile reports whether a font setting names a file rather than a family.
func IsFontFile(s string) bool {
	switch strings.ToLower(filepath.Ext(s)) {
	case ".ttf", ".otf", ".ttc":
		return true
	}
	return strings.ContainsRune(s, filepath.Separator)
}

// LoadFont resolves "" or "default", a .ttf/.otf/.ttc file, or the family name
// of an installed font. A family provides its own bold face; a file is used
// for bold text too.
func LoadFont(nameOrPath string) (Font, error) {
	switch {
	case nameOrPath == "" || nameOrPath == "default":
		return Font{}, nil
	case IsFontFile(nameOrPath):
		r, face, err := loadFace(nameOrPath, 0)
		if err != nil {
			return Font{}, fmt.Errorf("font: %w", err)
		}
		return Font{regular: r, bold: r, faces: []*font.Face{face}}, nil
	}

	all, err := fontscan.SystemFonts(log.New(io.Discard, "", 0), "")
	if err != nil {
		return Font{}, fmt.Errorf("font: scanning installed fonts: %w", err)
	}
	regular, bold, ok := pickFaces(all, nameOrPath)
	if !ok {
		return Font{}, fmt.Errorf("font %q is neither an installed font family nor a .ttf/.otf/.ttc file", nameOrPath)
	}
	var f Font
	var face *font.Face
	if f.regular, face, err = loadFace(regular.File, int(regular.Index)); err != nil {
		return Font{}, fmt.Errorf("font %q: %w", nameOrPath, err)
	}
	f.bold, f.faces = f.regular, []*font.Face{face}
	if bold != regular {
		if f.bold, face, err = loadFace(bold.File, int(bold.Index)); err != nil {
			return Font{}, fmt.Errorf("font %q: %w", nameOrPath, err)
		}
		f.faces = append(f.faces, face)
	}
	return f, nil
}

// pickFaces returns the upright, normal-width faces to use as the regular and
// bold of a family: files named so, else those with the closest weight. Names
// come first because some fonts declare odd weights (Operator Mono's Bold is 400).
func pickFaces(all []fontscan.Footprint, family string) (regular, bold fontscan.Location, ok bool) {
	family = font.NormalizeFamily(family)
	wanted := [2]struct {
		suffix string
		weight font.Weight
	}{{"-regular", font.WeightNormal}, {"-bold", font.WeightBold}}
	best := [2]float64{math.Inf(1), math.Inf(1)}
	for _, fp := range all {
		// Named instances of a variable font can't be selected in Fyne.
		if fp.Family != family || fp.Location.Instance != 0 {
			continue
		}
		var penalty float64
		if fp.Aspect.Style != font.StyleNormal {
			penalty += 1e5
		}
		penalty += 1e4 * math.Abs(float64(fp.Aspect.Stretch-font.StretchNormal))
		file := strings.ToLower(filepath.Base(fp.Location.File))
		file = strings.TrimSuffix(file, filepath.Ext(file))
		for i, want := range wanted {
			score := penalty + math.Abs(float64(fp.Aspect.Weight-want.weight))
			if strings.HasSuffix(file, want.suffix) {
				score = penalty - 1
			}
			if score < best[i] {
				best[i] = score
				if i == 0 {
					regular = fp.Location
				} else {
					bold = fp.Location
				}
				ok = true
			}
		}
	}
	return regular, bold, ok
}

func loadFace(path string, index int) (fyne.Resource, *font.Face, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	if b, err = extractFace(b, index); err != nil {
		return nil, nil, fmt.Errorf("%s: %w", path, err)
	}
	face, err := font.ParseTTF(bytes.NewReader(b))
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", path, err)
	}
	return fyne.NewStaticResource(filepath.Base(path), b), face, nil
}

// extractFace returns face i of a font collection as a standalone font, since
// Fyne only reads single fonts. Other data is returned unchanged.
func extractFace(b []byte, i int) ([]byte, error) {
	if !bytes.HasPrefix(b, []byte("ttcf")) {
		return b, nil
	}
	bad := errors.New("malformed font collection")
	be := binary.BigEndian
	// at returns b[off:off+n], or nil if that is out of range.
	at := func(off, n uint64) []byte {
		if off+n > uint64(len(b)) {
			return nil
		}
		return b[off : off+n]
	}
	head := at(0, 12)
	if head == nil || uint64(i) >= uint64(be.Uint32(head[8:])) {
		return nil, bad
	}
	entry := at(12+4*uint64(i), 4)
	if entry == nil {
		return nil, bad
	}
	start := uint64(be.Uint32(entry))
	sfnt := at(start, 12)
	if sfnt == nil {
		return nil, bad
	}
	tables := int(be.Uint16(sfnt[4:]))
	dir := at(start, 12+16*uint64(tables))
	if dir == nil {
		return nil, bad
	}
	out := slices.Clone(dir)
	for t := range tables {
		rec := 12 + 16*t
		data := at(uint64(be.Uint32(out[rec+8:])), uint64(be.Uint32(out[rec+12:])))
		if data == nil {
			return nil, bad
		}
		for len(out)%4 != 0 {
			out = append(out, 0)
		}
		be.PutUint32(out[rec+8:], uint32(len(out)))
		out = append(out, data...)
	}
	return out, nil
}
