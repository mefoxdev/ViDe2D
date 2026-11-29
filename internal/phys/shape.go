package phys

import (
	"errors"
	"fmt"
)

// ShapeKind is the type of a collider shape.
type ShapeKind string

// Shape kinds.
const (
	ShapeRect   ShapeKind = "rect"
	ShapeCircle ShapeKind = "circle"
	ShapeMask   ShapeKind = "mask"
)

// Shape is the geometry of a Collider node (Node.Shape). The offset is the X, Y
// of the Collider node, relative to its Body: the top-left corner of a rect or a
// mask, the center of a circle.
type Shape struct {
	Kind ShapeKind
	// W and H: the size of a rect, or the size in pixels of a mask.
	W, H int
	// R is the radius of a circle.
	R int
	// Mask is the encoded mask (see EncodeMask), mask shapes only.
	Mask string
	// Source is reserved for later stages: where the shape comes from instead of
	// being stored here (the "collision" layer of a .vimg, an autocollider).
	// Only "" is accepted now.
	Source string
}

// NewRect returns a rect shape.
func NewRect(w, h int) *Shape { return &Shape{Kind: ShapeRect, W: w, H: h} }

// NewCircle returns a circle shape.
func NewCircle(r int) *Shape { return &Shape{Kind: ShapeCircle, R: r} }

// NewMask returns a mask shape from pixels (see EncodeMask).
func NewMask(pix []byte, w, h int) (*Shape, error) {
	s, err := EncodeMask(pix, w, h)
	if err != nil {
		return nil, err
	}
	return &Shape{Kind: ShapeMask, W: w, H: h, Mask: s}, nil
}

// Clone returns a copy.
func (s *Shape) Clone() *Shape {
	if s == nil {
		return nil
	}
	c := *s
	return &c
}

// Validate checks the shape completely, a mask included (it is decoded and
// baked, so a mask that needs more than MaxRects rectangles is rejected).
func (s *Shape) Validate() error {
	_, err := s.Prims()
	return err
}

// Prims returns the primitives of the shape relative to its offset (the offset
// is added by the caller): one rect, one circle, or the baked rectangles of a
// mask. A returned slice must not be modified (it may be shared).
func (s *Shape) Prims() ([]Prim, error) {
	if s.Source != "" {
		return nil, fmt.Errorf("shape source %q is not supported yet", s.Source)
	}
	switch s.Kind {
	case ShapeRect:
		if s.R != 0 || s.Mask != "" {
			return nil, errors.New("a rect shape has only w and h")
		}
		if s.W < 1 || s.H < 1 || s.W > MaxRectSide || s.H > MaxRectSide {
			return nil, fmt.Errorf("rect size %dx%d is out of range (1..%d)", s.W, s.H, MaxRectSide)
		}
		return []Prim{Rect2(0, 0, float64(s.W), float64(s.H))}, nil
	case ShapeCircle:
		if s.W != 0 || s.H != 0 || s.Mask != "" {
			return nil, errors.New("a circle shape has only r")
		}
		if s.R < 1 || s.R > MaxRadius {
			return nil, fmt.Errorf("circle radius %d is out of range (1..%d)", s.R, MaxRadius)
		}
		return []Prim{Circ(0, 0, float64(s.R))}, nil
	case ShapeMask:
		if s.R != 0 {
			return nil, errors.New("a mask shape has only w, h and the mask data")
		}
		rects, err := BakeMask(s.Mask, s.W, s.H)
		if err != nil {
			return nil, err
		}
		if len(rects) == 0 {
			return nil, errors.New("the mask has no solid pixel: a collider with nothing in it is not allowed")
		}
		out := make([]Prim, len(rects))
		for i, r := range rects {
			out[i] = Rect2(float64(r.X), float64(r.Y), float64(r.X+r.W), float64(r.Y+r.H))
		}
		return out, nil
	}
	return nil, fmt.Errorf("unknown shape type %q (rect, circle or mask)", s.Kind)
}
