// Package vimg is the document model of Vimg, the pixel-art editor of ViDe2D:
// an indexed palette image with layers, frames and animations, selections, a
// command-based undo stack, the ".vimg" file format and PNG export. It has no
// UI dependencies; the studio panel (internal/studio/vimg*.go) drives it.
//
// The data model is that of the earlier VImg editor (palette indices, one
// byte per pixel; editing a palette color recolors every pixel that uses it),
// stored as JSON. Pixels are exact: no blending when drawing, no anti-aliasing,
// no interpolation.
package vimg

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"unicode/utf8"

	"github.com/vide2d/vide-studio/internal/projfs"
)

// Format limits (those of the earlier editor, plus MaxName).
const (
	Version      = 2
	Ext          = ".vimg"
	MaxSide      = 4096
	MaxPixels    = 1 << 20 // width*height
	MaxPalette   = 256
	MaxLayers    = 64 // per frame
	MaxFrames    = 256
	MaxAnims     = 256
	MaxAnimSteps = 4096
	MaxNameLen   = 64 // runes
	MaxDuration  = 60000
	MinDuration  = 1
	// MaxDataBytes limits all pixel indices of all layers of all frames.
	MaxDataBytes = 8 << 20
	MaxFileBytes = projfs.MaxDocBytes
	// MaxHistoryBytes and MaxHistorySteps cap the undo and redo stacks together.
	MaxHistoryBytes = 64 << 20
	MaxHistorySteps = 128
	// Sheet limits match the runtime's image limits (internal/assets).
	MaxSheetSide   = 8192
	MaxSheetPixels = 16 << 20
	DefaultMs      = 100
)

var (
	ErrRange       = errors.New("vimg: index or coordinate out of range")
	ErrTooBig      = errors.New("vimg: the image data would exceed the memory limit")
	ErrLimit       = errors.New("vimg: limit reached")
	ErrName        = errors.New("vimg: bad name")
	ErrSquare      = errors.New("vimg: rotation needs a square canvas")
	ErrInvalid     = errors.New("vimg: invalid document")
	ErrFileTooBig  = errors.New("vimg: the document is too big to save")
	ErrNoClear     = errors.New("vimg: the palette has no fully transparent color")
	ErrPaletteFull = errors.New("vimg: the palette is full (256 colors)")
	ErrLastClear   = errors.New("vimg: cannot remove the only transparent color")
	ErrNotRect     = errors.New("vimg: the selection is not a rectangle without gaps")
)

// Layer is one layer of a frame. Pix holds one palette index per pixel, row by
// row from the top left; it is never nil and has exactly W*H entries.
type Layer struct {
	Name    string
	Visible bool
	Opacity int // 0..255
	Pix     []byte
}

// Frame is one frame with its own, independent set of layers (bottom first).
type Frame struct {
	Name   string
	Layers []*Layer
}

// Anim is a named sequence of frame indices (repeats allowed) played in a
// loop, every step lasting DurationMs.
type Anim struct {
	Name       string
	DurationMs int
	Frames     []int
}

// Doc is a Vimg document. Change it through an Editor so that edits can be
// undone; the fields are exported for reading and for the codec.
type Doc struct {
	W, H    int
	Palette []color.NRGBA // 1..256 colors; index 0 is an ordinary color
	Frames  []*Frame      // 1..256
	Anims   []Anim

	rev uint64
}

// Rev changes whenever the document's content changes (also during a stroke).
func (d *Doc) Rev() uint64 { return d.rev }

func (d *Doc) touch() { d.rev++ }

// DefaultPalette is the 71-color palette of new documents: a transparent
// color, black, white, red, then neutral ramps and light-to-dark ramps around
// the color wheel. The first four entries are stable.
func DefaultPalette() []color.NRGBA {
	hex := []string{
		"#00000000", "#000000", "#FFFFFF", "#FF4040",
		"#202028", "#40404C", "#606070", "#808090", "#A0A0B0", "#C0C0CC", "#E0E0E8",
		"#4C1424", "#8C2034", "#CC3048", "#FF8088", "#FFC0BC",
		"#602814", "#A04418", "#E07020", "#FFA040", "#FFD090",
		"#604C14", "#A08018", "#D8B828", "#FFE050", "#FFF0A0",
		"#382820", "#685040", "#987058", "#C89878", "#E8C0A0",
		"#243C18", "#486828", "#709C38", "#A0CC58", "#D0EC98",
		"#103C28", "#18683C", "#289C58", "#58CC80", "#A0E8B0",
		"#103C3C", "#186868", "#289C98", "#58CCC0", "#A0E8D8",
		"#143448", "#205C80", "#308CB8", "#60C0E0", "#A8E4F0",
		"#182848", "#284880", "#4068B8", "#7098E8", "#B0C8FF",
		"#282048", "#483880", "#7058B8", "#A088E8", "#D0C0FF",
		"#401C48", "#702C80", "#A848B8", "#D880E0", "#F0B8F0",
		"#481C34", "#802850", "#B84078", "#E878A8", "#FFB8D0",
	}
	out := make([]color.NRGBA, len(hex))
	for i, h := range hex {
		out[i], _ = ParseColor(h)
	}
	return out
}

func checkSize(w, h int) error {
	if w < 1 || h < 1 || w > MaxSide || h > MaxSide || w*h > MaxPixels {
		return fmt.Errorf("vimg: size %dx%d out of limits (1..%d per side, at most %d pixels)", w, h, MaxSide, MaxPixels)
	}
	return nil
}

// New creates a document with one frame, one layer filled with index 0
// (transparent in the default palette) and the default 71-color palette.
func New(w, h int) (*Doc, error) {
	if err := checkSize(w, h); err != nil {
		return nil, err
	}
	d := &Doc{W: w, H: h, Palette: DefaultPalette()}
	d.Frames = []*Frame{{Name: "Frame 1", Layers: []*Layer{d.newLayer("Layer 1")}}}
	return d, nil
}

func (d *Doc) newLayer(name string) *Layer {
	l := &Layer{Name: name, Visible: true, Opacity: 255, Pix: make([]byte, d.W*d.H)}
	if b := d.BlankIndex(); b != 0 {
		for i := range l.Pix {
			l.Pix[i] = byte(b)
		}
	}
	return l
}

// BlankIndex is the index new layers and cleared areas are filled with: the
// first fully transparent palette color, or 0 if there is none.
func (d *Doc) BlankIndex() int {
	if i := d.TransparentIndex(); i >= 0 {
		return i
	}
	return 0
}

// TransparentIndex is the first palette entry with alpha 0, or -1.
func (d *Doc) TransparentIndex() int {
	for i, c := range d.Palette {
		if c.A == 0 {
			return i
		}
	}
	return -1
}

// FindColor returns the palette index of c, or -1.
func (d *Doc) FindColor(c color.NRGBA) int {
	for i, p := range d.Palette {
		if p == c {
			return i
		}
	}
	return -1
}

// FromImage creates a one-frame, one-layer document from img (to convert a
// PNG). The palette holds the distinct colors of the image (fully transparent
// pixels are one color, placed first) followed by as many colors of the
// default palette as still fit. It fails if the image has more than 256
// distinct colors.
func FromImage(img image.Image) (*Doc, error) {
	b := img.Bounds()
	if err := checkSize(b.Dx(), b.Dy()); err != nil {
		return nil, err
	}
	d := &Doc{W: b.Dx(), H: b.Dy()}
	idx := map[color.NRGBA]int{}
	pix := make([]byte, d.W*d.H)
	var found []color.NRGBA
	hasClear := false
	for y := 0; y < d.H; y++ {
		for x := 0; x < d.W; x++ {
			c := color.NRGBAModel.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
			if c.A == 0 {
				c = color.NRGBA{}
				hasClear = true
			}
			if _, ok := idx[c]; !ok {
				if len(idx) >= MaxPalette {
					return nil, fmt.Errorf("vimg: the image has more than %d distinct colors and cannot become a palette image", MaxPalette)
				}
				idx[c] = len(idx)
				found = append(found, c)
			}
		}
	}
	// Palette order: transparent first, then the others in order of appearance.
	if hasClear {
		d.Palette = append(d.Palette, color.NRGBA{})
	}
	for _, c := range found {
		if c.A != 0 {
			d.Palette = append(d.Palette, c)
		}
	}
	for _, c := range DefaultPalette() {
		if len(d.Palette) >= MaxPalette {
			break
		}
		if d.FindColor(c) < 0 && (c.A != 0 || !hasClear) {
			d.Palette = append(d.Palette, c)
		}
	}
	for y := 0; y < d.H; y++ {
		for x := 0; x < d.W; x++ {
			c := color.NRGBAModel.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
			if c.A == 0 {
				c = color.NRGBA{}
			}
			pix[y*d.W+x] = byte(d.FindColor(c))
		}
	}
	d.Frames = []*Frame{{Name: "Frame 1", Layers: []*Layer{{Name: "Layer 1", Visible: true, Opacity: 255, Pix: pix}}}}
	return d, nil
}

// PixelCount is W*H.
func (d *Doc) PixelCount() int { return d.W * d.H }

// DataBytes is the number of pixel indices of all layers of all frames.
func (d *Doc) DataBytes() int {
	n := 0
	for _, f := range d.Frames {
		n += len(f.Layers) * d.PixelCount()
	}
	return n
}

// Layer returns a layer or nil when out of range.
func (d *Doc) Layer(frame, layer int) *Layer {
	if frame < 0 || frame >= len(d.Frames) || layer < 0 || layer >= len(d.Frames[frame].Layers) {
		return nil
	}
	return d.Frames[frame].Layers[layer]
}

// At returns the palette index of a pixel (0 outside the canvas or for a bad
// layer).
func (d *Doc) At(frame, layer, x, y int) int {
	l := d.Layer(frame, layer)
	if l == nil || x < 0 || y < 0 || x >= d.W || y >= d.H {
		return 0
	}
	return int(l.Pix[y*d.W+x])
}

// ColorAt is the palette color of a pixel of a layer.
func (d *Doc) ColorAt(frame, layer, x, y int) color.NRGBA {
	i := d.At(frame, layer, x, y)
	if i >= len(d.Palette) {
		return color.NRGBA{}
	}
	return d.Palette[i]
}

// TotalMs is the duration of one loop of the animation, in milliseconds.
func (a Anim) TotalMs() int { return a.DurationMs * len(a.Frames) }

// AnimFrame maps a time (ms from the start) to the frame shown by animation i;
// animations loop. It is the hook a runtime player uses.
func (d *Doc) AnimFrame(i, ms int) int {
	if i < 0 || i >= len(d.Anims) {
		return 0
	}
	a := d.Anims[i]
	if len(a.Frames) == 0 || a.DurationMs <= 0 {
		return 0
	}
	if ms < 0 {
		ms = 0
	}
	return a.Frames[(ms/a.DurationMs)%len(a.Frames)]
}

// ValidName reports whether s is a usable layer, frame or animation name.
func ValidName(s string) bool {
	if s == "" || !utf8.ValidString(s) || utf8.RuneCountInString(s) > MaxNameLen {
		return false
	}
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

// Validate checks every invariant of the document.
func (d *Doc) Validate() error {
	bad := func(f string, a ...any) error { return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(f, a...)) }
	if err := checkSize(d.W, d.H); err != nil {
		return bad("%v", err)
	}
	if len(d.Palette) < 1 || len(d.Palette) > MaxPalette {
		return bad("palette has %d colors (1..%d)", len(d.Palette), MaxPalette)
	}
	if len(d.Frames) < 1 || len(d.Frames) > MaxFrames {
		return bad("%d frames (1..%d)", len(d.Frames), MaxFrames)
	}
	if len(d.Anims) > MaxAnims {
		return bad("%d animations (max %d)", len(d.Anims), MaxAnims)
	}
	n := d.PixelCount()
	total := 0
	for fi, f := range d.Frames {
		if f == nil || !ValidName(f.Name) {
			return bad("frame %d has a bad name", fi)
		}
		if len(f.Layers) < 1 || len(f.Layers) > MaxLayers {
			return bad("frame %d: %d layers (1..%d)", fi, len(f.Layers), MaxLayers)
		}
		for _, l := range f.Layers {
			if l == nil || !ValidName(l.Name) {
				return bad("frame %d: a layer has a bad name", fi)
			}
			if l.Opacity < 0 || l.Opacity > 255 {
				return bad("layer %q: opacity %d out of 0..255", l.Name, l.Opacity)
			}
			if len(l.Pix) != n {
				return bad("frame %d layer %q: %d pixels, want %d", fi, l.Name, len(l.Pix), n)
			}
			for _, p := range l.Pix {
				if int(p) >= len(d.Palette) {
					return bad("frame %d layer %q: palette index %d out of range", fi, l.Name, p)
				}
			}
			total += n
			if total > MaxDataBytes {
				return bad("pixel data exceeds %d MiB", MaxDataBytes>>20)
			}
		}
	}
	seen := map[string]bool{}
	for _, a := range d.Anims {
		if !ValidName(a.Name) {
			return bad("animation with a bad name")
		}
		if seen[a.Name] {
			return bad("duplicate animation %q", a.Name)
		}
		seen[a.Name] = true
		if a.DurationMs < MinDuration || a.DurationMs > MaxDuration {
			return bad("animation %q: frame_duration_ms %d out of %d..%d", a.Name, a.DurationMs, MinDuration, MaxDuration)
		}
		if len(a.Frames) < 1 || len(a.Frames) > MaxAnimSteps {
			return bad("animation %q: %d steps (1..%d)", a.Name, len(a.Frames), MaxAnimSteps)
		}
		for _, fi := range a.Frames {
			if fi < 0 || fi >= len(d.Frames) {
				return bad("animation %q: frame %d does not exist", a.Name, fi)
			}
		}
	}
	return nil
}

// ParseColor parses "#rrggbb" or "#rrggbbaa" (hex digits of either case).
func ParseColor(s string) (color.NRGBA, error) {
	if (len(s) != 7 && len(s) != 9) || s[0] != '#' {
		return color.NRGBA{}, fmt.Errorf("bad color %q (use #rrggbb or #rrggbbaa)", s)
	}
	c := [4]uint8{0, 0, 0, 0xff}
	for i := 0; i < (len(s)-1)/2; i++ {
		var v uint8
		for _, ch := range s[1+2*i : 3+2*i] {
			var d byte
			switch {
			case ch >= '0' && ch <= '9':
				d = byte(ch - '0')
			case ch >= 'a' && ch <= 'f':
				d = byte(ch-'a') + 10
			case ch >= 'A' && ch <= 'F':
				d = byte(ch-'A') + 10
			default:
				return color.NRGBA{}, fmt.Errorf("bad color %q (use #rrggbb or #rrggbbaa)", s)
			}
			v = v<<4 | d
		}
		c[i] = v
	}
	return color.NRGBA{c[0], c[1], c[2], c[3]}, nil
}

// FormatColor is the inverse of ParseColor: "#rrggbbaa" (lower case).
func FormatColor(c color.NRGBA) string {
	return fmt.Sprintf("#%02x%02x%02x%02x", c.R, c.G, c.B, c.A)
}
