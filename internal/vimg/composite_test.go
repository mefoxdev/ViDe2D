package vimg

import (
	"bytes"
	"image/color"
	"image/png"
	"testing"
)

// docWith builds a 1x1 document with the given palette and layers (index, opacity).
func docWith(t *testing.T, pal []color.NRGBA, layers ...[2]int) *Doc {
	t.Helper()
	d, _ := New(1, 1)
	d.Palette = pal
	d.Frames[0].Layers = nil
	for _, l := range layers {
		d.Frames[0].Layers = append(d.Frames[0].Layers, &Layer{Name: "L", Visible: true, Opacity: l[1], Pix: []byte{byte(l[0])}})
	}
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
	return d
}

func TestCompositeAlphaSourceOver(t *testing.T) {
	d := docWith(t, []color.NRGBA{{0, 0, 255, 255}, {255, 0, 0, 128}}, [2]int{0, 255}, [2]int{1, 255})
	if got := d.Flatten(0).NRGBAAt(0, 0); got != (color.NRGBA{128, 0, 127, 255}) {
		t.Fatalf("%v", got)
	}
	d.Frames[0].Layers[1].Opacity = 128
	if got := d.Flatten(0).NRGBAAt(0, 0); got != (color.NRGBA{64, 0, 191, 255}) {
		t.Fatalf("%v", got)
	}
	d.Frames[0].Layers[1].Opacity = 0
	if got := d.Flatten(0).NRGBAAt(0, 0); got != (color.NRGBA{0, 0, 255, 255}) {
		t.Fatalf("%v", got)
	}
	d.Frames[0].Layers[1].Opacity = 255
	d.Frames[0].Layers[0].Visible = false
	if got := d.Flatten(0).NRGBAAt(0, 0); got != (color.NRGBA{255, 0, 0, 128}) {
		t.Fatalf("hidden bottom layer: %v", got)
	}
}

func TestFaintLayersAccumulateBeforeQuantization(t *testing.T) {
	layers := make([][2]int, 64)
	for i := range layers {
		layers[i] = [2]int{0, 128}
	}
	d := docWith(t, []color.NRGBA{{255, 255, 255, 1}}, layers...)
	if got := d.Flatten(0).NRGBAAt(0, 0); got != (color.NRGBA{255, 255, 255, 30}) {
		t.Fatalf("%v", got)
	}
	// a full tile and the partial tile that follows it
	d.W = 1025
	for _, l := range d.Frames[0].Layers {
		l.Pix = make([]byte, 1025)
	}
	img := d.Flatten(0)
	for i := 0; i < len(img.Pix); i += 4 {
		if (color.NRGBA{img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]}) != (color.NRGBA{255, 255, 255, 30}) {
			t.Fatalf("pixel %d: %v", i/4, img.Pix[i:i+4])
		}
	}
}

func TestTransparentOutputHasZeroRGB(t *testing.T) {
	for _, c := range []struct {
		col color.NRGBA
		op  int
	}{{color.NRGBA{255, 128, 64, 1}, 127}, {color.NRGBA{255, 128, 64, 0}, 255}, {color.NRGBA{255, 128, 64, 255}, 0}} {
		d := docWith(t, []color.NRGBA{c.col}, [2]int{0, c.op})
		if got := d.Flatten(0).NRGBAAt(0, 0); got != (color.NRGBA{}) {
			t.Errorf("%v: %v", c, got)
		}
	}
	d := docWith(t, []color.NRGBA{{1, 2, 3, 255}}, [2]int{0, 255})
	d.Frames[0].Layers[0].Visible = false
	if got := d.Flatten(0).NRGBAAt(0, 0); got != (color.NRGBA{}) {
		t.Fatal(got)
	}
}

func TestCompositeBottomToTop(t *testing.T) {
	d := docWith(t, []color.NRGBA{{255, 0, 0, 255}, {0, 255, 0, 255}}, [2]int{0, 255}, [2]int{1, 255})
	if got := d.Flatten(0).NRGBAAt(0, 0); got != (color.NRGBA{0, 255, 0, 255}) {
		t.Fatalf("the top layer must win: %v", got)
	}
	// every frame composites its own layer set
	e := NewEditor(d)
	e.AddFrame(1)
	e.Doc.Frames[1].Layers[0].Pix[0] = 0
	e.Doc.Frames[1].Layers[1].Visible = false
	if got := d.Flatten(1).NRGBAAt(0, 0); got != (color.NRGBA{255, 0, 0, 255}) {
		t.Fatalf("frame 1: %v", got)
	}
	if d.Flatten(7).Bounds().Dx() != 1 || d.Flatten(-1).NRGBAAt(0, 0) != (color.NRGBA{}) {
		t.Fatal("out of range frame")
	}
}

func TestExport(t *testing.T) {
	e := newEd(t, 3, 2)
	e.AddFrame(1)
	drawOn(t, e, 0, 0, nil, func(s *Stroke) { s.Set(0, 0, cRed) })
	drawOn(t, e, 1, 0, nil, func(s *Stroke) { s.Set(2, 1, cWhite) })
	data, err := e.Doc.ExportPNG(0)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil || img.Bounds().Dx() != 3 || img.Bounds().Dy() != 2 {
		t.Fatal("png", err)
	}
	if r, g, b, a := img.At(0, 0).RGBA(); r != 0xffff || g>>8 != 0x40 || b>>8 != 0x40 || a != 0xffff {
		t.Fatal("pixel")
	}
	if _, _, _, a := img.At(1, 0).RGBA(); a != 0 {
		t.Fatal("transparent pixel")
	}
	if _, err := e.Doc.ExportPNG(2); err == nil {
		t.Fatal("bad frame")
	}
	sd, err := e.Doc.ExportSheet()
	if err != nil {
		t.Fatal(err)
	}
	sheet, _ := png.Decode(bytes.NewReader(sd))
	if sheet.Bounds().Dx() != 6 || sheet.Bounds().Dy() != 2 {
		t.Fatalf("sheet %v", sheet.Bounds())
	}
	if r, g, b, _ := sheet.At(5, 1).RGBA(); r != 0xffff || g != 0xffff || b != 0xffff {
		t.Fatal("frame 1 not at x=3..5")
	}
	if _, _, _, a := sheet.At(2, 1).RGBA(); a != 0 {
		t.Fatal("frame 0 polluted")
	}
	big := newEd(t, 1024, 1)
	for i := 0; i < 8; i++ {
		big.AddFrame(1)
	}
	if _, err := big.Doc.Sheet(); err == nil {
		t.Fatal("sheet over limits accepted")
	}
}
