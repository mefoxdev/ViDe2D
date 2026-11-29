package vimg

import (
	"image/color"
	"math"
)

// ColorCandidate is the state of the color picker: HSV plus alpha. The hue is
// kept while the color passes through gray or black (where it is undefined),
// and alpha is independent of HSV.
type ColorCandidate struct {
	H, S, V float64 // 0..1
	Alpha   uint8
}

// NewCandidate makes the picker state for c.
func NewCandidate(c color.NRGBA) ColorCandidate {
	r, g, b := float64(c.R)/255, float64(c.G)/255, float64(c.B)/255
	mx, mn := math.Max(r, math.Max(g, b)), math.Min(r, math.Min(g, b))
	delta := mx - mn
	var h float64
	switch {
	case delta == 0:
		h = 0
	case mx == r:
		h = math.Mod(math.Mod((g-b)/delta, 6)+6, 6) / 6
	case mx == g:
		h = ((b-r)/delta + 2) / 6
	default:
		h = ((r-g)/delta + 4) / 6
	}
	s := 0.0
	if mx != 0 {
		s = delta / mx
	}
	return ColorCandidate{H: h, S: s, V: mx, Alpha: c.A}
}

// RGBA converts back to a color.
func (c ColorCandidate) RGBA() color.NRGBA {
	h := math.Mod(math.Mod(c.H, 1)+1, 1) * 6
	ch := c.V * c.S
	x := ch * (1 - math.Abs(math.Mod(h, 2)-1))
	var rgb [3]float64
	switch int(h) {
	case 0:
		rgb = [3]float64{ch, x, 0}
	case 1:
		rgb = [3]float64{x, ch, 0}
	case 2:
		rgb = [3]float64{0, ch, x}
	case 3:
		rgb = [3]float64{0, x, ch}
	case 4:
		rgb = [3]float64{x, 0, ch}
	default:
		rgb = [3]float64{ch, 0, x}
	}
	f := func(n float64) uint8 { return uint8(math.Round((n + c.V - ch) * 255)) }
	return color.NRGBA{f(rgb[0]), f(rgb[1]), f(rgb[2]), c.Alpha}
}

// SetSV sets saturation (x) and value (1-y) from a point of the square, both
// 0..1 (clamped).
func (c *ColorCandidate) SetSV(x, y float64) {
	c.S = math.Min(math.Max(x, 0), 1)
	c.V = 1 - math.Min(math.Max(y, 0), 1)
}

// SetHue sets the hue from a position 0..1 (clamped) of the hue bar.
func (c *ColorCandidate) SetHue(t float64) { c.H = math.Min(math.Max(t, 0), 1) }
