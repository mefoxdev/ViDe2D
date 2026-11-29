package vimg

// Selection is a temporary pixel mask on one layer of one frame. It is view
// state: it is not part of the document or the history, and the UI drops it on
// undo, redo and when the frame or layer changes. While a selection exists,
// strokes only change selected pixels.
type Selection struct {
	Frame, Layer int
	W, H         int
	Mask         []bool
}

// Contains reports whether pixel index i (y*W+x) is selected.
func (s *Selection) Contains(i int) bool {
	return s == nil || (i >= 0 && i < len(s.Mask) && s.Mask[i])
}

// Count is the number of selected pixels.
func (s *Selection) Count() int {
	n := 0
	for _, m := range s.Mask {
		if m {
			n++
		}
	}
	return n
}

// Matches reports whether the selection belongs to this frame, layer and size.
func (s *Selection) Matches(d *Doc, frame, layer int) bool {
	return s != nil && s.Frame == frame && s.Layer == layer && s.W == d.W && s.H == d.H
}

// Bounds returns the bounding box (inclusive) of the selection; ok is false
// when nothing is selected.
func (s *Selection) Bounds() (x0, y0, x1, y1 int, ok bool) {
	x0, y0, x1, y1 = s.W, s.H, -1, -1
	for i, m := range s.Mask {
		if m {
			x, y := i%s.W, i/s.W
			x0, y0, x1, y1 = min(x0, x), min(y0, y), max(x1, x), max(y1, y)
		}
	}
	return x0, y0, x1, y1, x1 >= 0
}

// Rect returns the selection's rectangle if it is a solid rectangle without
// gaps.
func (s *Selection) Rect() (x0, y0, x1, y1 int, ok bool) {
	x0, y0, x1, y1, ok = s.Bounds()
	if !ok || s.Count() != (x1-x0+1)*(y1-y0+1) {
		return 0, 0, 0, 0, false
	}
	return x0, y0, x1, y1, true
}

// SelectKind is the shape of a region selection.
type SelectKind int

const (
	SelectRect SelectKind = iota
	SelectEllipse
)

func inCanvas(d *Doc, pts ...int) bool {
	for i := 0; i+1 < len(pts); i += 2 {
		if pts[i] < 0 || pts[i+1] < 0 || pts[i] >= d.W || pts[i+1] >= d.H {
			return false
		}
	}
	return true
}

// SelectRegion selects the rectangle or ellipse between two corners (inclusive,
// in any order). It returns nil if a corner lies outside the canvas.
func (d *Doc) SelectRegion(kind SelectKind, frame, layer, x0, y0, x1, y1 int) *Selection {
	if d.Layer(frame, layer) == nil || !inCanvas(d, x0, y0, x1, y1) {
		return nil
	}
	s := &Selection{Frame: frame, Layer: layer, W: d.W, H: d.H, Mask: make([]bool, d.PixelCount())}
	mark := func(x, y int) { s.Mask[y*d.W+x] = true }
	if kind == SelectEllipse {
		FillEllipse(x0, y0, x1, y1, mark)
	} else {
		FillRect(x0, y0, x1, y1, mark)
	}
	return s
}

// SelectWand selects the 4-connected area around (x,y) that has the same
// palette index on the layer (magic wand).
func (d *Doc) SelectWand(frame, layer, x, y int) *Selection {
	l := d.Layer(frame, layer)
	if l == nil || !inCanvas(d, x, y) {
		return nil
	}
	s := &Selection{Frame: frame, Layer: layer, W: d.W, H: d.H, Mask: make([]bool, d.PixelCount())}
	start := y*d.W + x
	queue := []int{start}
	s.Mask[start] = true
	for len(queue) > 0 {
		i := queue[0]
		queue = queue[1:]
		for _, nb := range neighbors(i, d.W, len(l.Pix)) {
			if nb >= 0 && !s.Mask[nb] && l.Pix[nb] == l.Pix[start] {
				s.Mask[nb] = true
				queue = append(queue, nb)
			}
		}
	}
	return s
}

// SelectColor selects every pixel of the layer with the same palette index as
// (x,y), connected or not.
func (d *Doc) SelectColor(frame, layer, x, y int) *Selection {
	l := d.Layer(frame, layer)
	if l == nil || !inCanvas(d, x, y) {
		return nil
	}
	s := &Selection{Frame: frame, Layer: layer, W: d.W, H: d.H, Mask: make([]bool, d.PixelCount())}
	want := l.Pix[y*d.W+x]
	for i, p := range l.Pix {
		s.Mask[i] = p == want
	}
	return s
}

// neighbors returns the 4 neighbors of pixel i (left, right, up, down), -1 for
// those outside the canvas.
func neighbors(i, w, count int) [4]int {
	n := [4]int{-1, -1, -1, -1}
	if i%w != 0 {
		n[0] = i - 1
	}
	if i%w+1 < w {
		n[1] = i + 1
	}
	if i >= w {
		n[2] = i - w
	}
	if i+w < count {
		n[3] = i + w
	}
	return n
}
