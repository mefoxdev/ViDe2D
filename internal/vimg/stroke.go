package vimg

import (
	"image/color"
	"slices"
)

// pixelCmd is a pixel diff of one layer (only the changed pixels are stored),
// optionally with a transparent color appended to the palette by the eraser.
type pixelCmd struct {
	frame, layer int
	idx          []int32
	old, new     []byte
	addedColor   bool // the step appended a transparent color to the palette
}

func (c *pixelCmd) apply(d *Doc, vals []byte) {
	pix := d.Frames[c.frame].Layers[c.layer].Pix
	for k, i := range c.idx {
		pix[i] = vals[k]
	}
}

func (c *pixelCmd) Do(d *Doc) {
	if c.addedColor {
		d.Palette = append(d.Palette, color.NRGBA{})
	}
	c.apply(d, c.new)
}

func (c *pixelCmd) Undo(d *Doc) {
	c.apply(d, c.old)
	if c.addedColor {
		d.Palette = d.Palette[:len(d.Palette)-1]
	}
}

func (c *pixelCmd) Cost() int { return len(c.idx) * 6 }

// Stroke is an open edit of one layer: pixels change in the document at once
// (so the canvas shows them) and are recorded; Commit turns them into one
// undo step, Cancel puts everything back. Tools use a stroke per mouse drag.
// If a selection was given, only selected pixels change.
type Stroke struct {
	e            *Editor
	frame, layer int
	pix          []byte
	w, h         int
	sel          *Selection
	pos          map[int32]int // pixel index -> position in idx/old
	idx          []int32
	old          []byte
	closed       bool
	paletteAdded bool // the eraser appended a transparent color
}

// BeginStroke opens a stroke on a layer. sel (may be nil) limits the pixels
// the stroke may change.
func (e *Editor) BeginStroke(frame, layer int, sel *Selection) (*Stroke, error) {
	d := e.Doc
	l := d.Layer(frame, layer)
	if l == nil {
		return nil, ErrRange
	}
	if sel != nil && !sel.Matches(d, frame, layer) {
		sel = nil
	}
	return &Stroke{e: e, frame: frame, layer: layer, pix: l.Pix, w: d.W, h: d.H, sel: sel, pos: map[int32]int{}}, nil
}

// EraseIndex returns the palette index the eraser writes: the first fully
// transparent color. If the palette has none, one is appended (undone together
// with the stroke); a full palette gives ErrPaletteFull.
func (s *Stroke) EraseIndex() (int, error) {
	d := s.e.Doc
	if i := d.TransparentIndex(); i >= 0 {
		return i, nil
	}
	if len(d.Palette) >= MaxPalette {
		return 0, ErrPaletteFull
	}
	d.Palette = append(d.Palette, color.NRGBA{})
	s.paletteAdded = true
	d.touch()
	return len(d.Palette) - 1, nil
}

// Set writes palette index c to one pixel (no blending). Pixels outside the
// canvas or outside the selection are ignored, as is an index outside the
// palette.
func (s *Stroke) Set(x, y int, c int) {
	if s.closed || x < 0 || y < 0 || x >= s.w || y >= s.h || c < 0 || c >= len(s.e.Doc.Palette) {
		return
	}
	i := y*s.w + x
	if s.sel != nil && !s.sel.Contains(i) {
		return
	}
	if int(s.pix[i]) == c {
		return
	}
	if _, ok := s.pos[int32(i)]; !ok {
		s.pos[int32(i)] = len(s.idx)
		s.idx = append(s.idx, int32(i))
		s.old = append(s.old, s.pix[i])
	}
	s.pix[i] = byte(c)
	s.e.Doc.touch()
}

// Get reads the palette index of a pixel (0 outside the canvas).
func (s *Stroke) Get(x, y int) int {
	if x < 0 || y < 0 || x >= s.w || y >= s.h {
		return 0
	}
	return int(s.pix[y*s.w+x])
}

func inRange(vs ...int) bool {
	for _, v := range vs {
		if v < -MaxCoord || v > MaxCoord {
			return false
		}
	}
	return true
}

// Shape is a drawable shape for Stroke.Shape.
type Shape int

const (
	ShapeLine Shape = iota
	ShapeRect
	ShapeEllipse
)

// Shape draws a line, rectangle or ellipse between two corners, outline or
// (rectangle, ellipse) filled, with palette index c.
func (s *Stroke) Shape(shape Shape, filled bool, x0, y0, x1, y1, c int) error {
	if !inRange(x0, y0, x1, y1) {
		return ErrRange
	}
	set := func(x, y int) { s.Set(x, y, c) }
	switch {
	case shape == ShapeLine:
		Line(x0, y0, x1, y1, set)
	case shape == ShapeRect && !filled:
		Rect(x0, y0, x1, y1, set)
	case shape == ShapeRect:
		// clip first so a huge rectangle costs only its visible part
		ax, ay, bx, by := order(x0, y0, x1, y1)
		FillRect(max(ax, 0), max(ay, 0), min(bx, s.w-1), min(by, s.h-1), set)
	case !filled:
		Ellipse(x0, y0, x1, y1, set)
	default:
		FillEllipseClip(x0, y0, x1, y1, 0, 0, s.w-1, s.h-1, set)
	}
	return nil
}

// Line draws a 1-pixel Bresenham line.
func (s *Stroke) Line(x0, y0, x1, y1, c int) error {
	return s.Shape(ShapeLine, false, x0, y0, x1, y1, c)
}

// Fill is the flood fill (bucket): it recolors the 4-connected area of equal
// palette index around (x,y) with c, inside the selection if there is one. It
// reports the number of changed pixels.
func (s *Stroke) Fill(x, y int, c int) int {
	if s.closed || x < 0 || y < 0 || x >= s.w || y >= s.h || c < 0 || c >= len(s.e.Doc.Palette) {
		return 0
	}
	start := y*s.w + x
	if !s.sel.Contains(start) {
		return 0
	}
	old := s.pix[start]
	if int(old) == c {
		return 0
	}
	n := 0
	s.Set(x, y, c)
	n++
	queue := []int{start}
	for head := 0; head < len(queue); head++ {
		for _, nb := range neighbors(queue[head], s.w, len(s.pix)) {
			if nb >= 0 && s.pix[nb] == old && s.sel.Contains(nb) {
				s.Set(nb%s.w, nb/s.w, c)
				n++
				queue = append(queue, nb)
			}
		}
	}
	return n
}

// Changed is the number of pixels changed so far.
func (s *Stroke) Changed() int { return len(s.idx) }

func (s *Stroke) undoPalette() {
	if s.paletteAdded {
		d := s.e.Doc
		d.Palette = d.Palette[:len(d.Palette)-1]
		s.paletteAdded = false
	}
}

// Reset reverts the changes made so far but keeps the stroke open (used while
// dragging a shape: draw, reset, draw again).
func (s *Stroke) Reset() {
	if s.closed {
		return
	}
	for k, i := range s.idx {
		s.pix[i] = s.old[k]
	}
	clear(s.pos)
	s.idx, s.old = s.idx[:0], s.old[:0]
	s.undoPalette()
	s.e.Doc.touch()
}

// Cancel reverts the changes and closes the stroke.
func (s *Stroke) Cancel() {
	s.Reset()
	s.closed = true
}

// Commit closes the stroke and records its changes as one undo step. It
// reports whether anything changed. Pixels that ended up equal to their
// original value are not recorded.
func (s *Stroke) Commit() bool {
	if s.closed {
		return false
	}
	s.closed = true
	d := s.e.Doc
	cmd := &pixelCmd{frame: s.frame, layer: s.layer}
	order := make([]int, len(s.idx))
	for k := range order {
		order[k] = k
	}
	slices.SortFunc(order, func(a, b int) int { return int(s.idx[a]) - int(s.idx[b]) })
	for _, k := range order {
		i := int(s.idx[k])
		if nv := s.pix[i]; nv != s.old[k] {
			cmd.idx = append(cmd.idx, int32(i))
			cmd.old = append(cmd.old, s.old[k])
			cmd.new = append(cmd.new, nv)
		}
	}
	// The layer must still be the one the stroke edited.
	l := d.Layer(s.frame, s.layer)
	if l == nil || len(l.Pix) != len(s.pix) || &l.Pix[0] != &s.pix[0] || len(cmd.idx) == 0 {
		for k, i := range s.idx {
			s.pix[i] = s.old[k]
		}
		s.undoPalette()
		return false
	}
	cmd.addedColor = s.paletteAdded
	s.e.Hist.Push(cmd)
	return true
}
