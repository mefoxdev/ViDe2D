package vimg

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"math"
)

// Flatten composites the visible layers of a frame, bottom to top, in sRGB
// channels with source-over (effective alpha = color alpha * opacity / 255),
// into straight (non-premultiplied) RGBA. A fully transparent result is
// [0,0,0,0]. Out-of-range frames give a transparent image.
func (d *Doc) Flatten(frame int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, d.W, d.H))
	if frame >= 0 && frame < len(d.Frames) {
		d.flattenInto(img, frame)
	}
	return img
}

// FlattenInto is Flatten into an existing image of the document's size, so a
// caller that renders often can reuse one buffer. It reports false if img has
// the wrong size.
func (d *Doc) FlattenInto(img *image.NRGBA, frame int) bool {
	if img == nil || img.Bounds() != image.Rect(0, 0, d.W, d.H) {
		return false
	}
	clear(img.Pix)
	if frame >= 0 && frame < len(d.Frames) {
		d.flattenInto(img, frame)
	}
	return true
}

const flattenTile = 1024

func (d *Doc) flattenInto(img *image.NRGBA, frame int) {
	layers := d.Frames[frame].Layers
	var acc [flattenTile][4]float64 // premultiplied, kept at full precision until the end
	n := d.PixelCount()
	for start := 0; start < n; start += flattenTile {
		cnt := min(flattenTile, n-start)
		a := acc[:cnt]
		for i := range a {
			a[i] = [4]float64{}
		}
		for _, l := range layers {
			if !l.Visible || l.Opacity == 0 {
				continue
			}
			op := float64(l.Opacity) / 255
			for i, idx := range l.Pix[start : start+cnt] {
				src := d.Palette[idx]
				sa := float64(src.A) / 255 * op
				if sa == 0 {
					continue
				}
				dst := &a[i]
				dst[0] = float64(src.R)*sa + dst[0]*(1-sa)
				dst[1] = float64(src.G)*sa + dst[1]*(1-sa)
				dst[2] = float64(src.B)*sa + dst[2]*(1-sa)
				dst[3] = sa + dst[3]*(1-sa)
			}
		}
		for i := range a {
			o := (start + i) * 4
			alpha := uint8(math.Min(math.Round(a[i][3]*255), 255))
			if alpha == 0 {
				continue // canonical transparent output (the image starts zeroed)
			}
			for c := 0; c < 3; c++ {
				img.Pix[o+c] = uint8(math.Min(math.Round(a[i][c]/a[i][3]), 255))
			}
			img.Pix[o+3] = alpha
		}
	}
}

// ExportPNG encodes one flattened frame as PNG.
func (d *Doc) ExportPNG(frame int) ([]byte, error) {
	if frame < 0 || frame >= len(d.Frames) {
		return nil, ErrRange
	}
	return encodePNG(d.Flatten(frame))
}

// Sheet returns all frames side by side in one row (frame i occupies
// x = i*W .. (i+1)*W). It fails if the sheet would exceed the runtime's image
// limits (MaxSheetSide, MaxSheetPixels).
func (d *Doc) Sheet() (*image.NRGBA, error) {
	n := len(d.Frames)
	w := d.W * n
	if w > MaxSheetSide || w*d.H > MaxSheetPixels {
		return nil, fmt.Errorf("vimg: the sheet of %d frames would be %dx%d, over the image limits (%d side, %d pixels)", n, w, d.H, MaxSheetSide, MaxSheetPixels)
	}
	sheet := image.NewNRGBA(image.Rect(0, 0, w, d.H))
	tmp := image.NewNRGBA(image.Rect(0, 0, d.W, d.H))
	for f := 0; f < n; f++ {
		clear(tmp.Pix)
		d.flattenInto(tmp, f)
		for y := 0; y < d.H; y++ {
			copy(sheet.Pix[y*sheet.Stride+f*d.W*4:], tmp.Pix[y*tmp.Stride:y*tmp.Stride+d.W*4])
		}
	}
	return sheet, nil
}

// ExportSheet encodes Sheet as PNG.
func (d *Doc) ExportSheet() ([]byte, error) {
	s, err := d.Sheet()
	if err != nil {
		return nil, err
	}
	return encodePNG(s)
}

func encodePNG(img *image.NRGBA) ([]byte, error) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
