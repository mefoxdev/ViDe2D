package phys

import "math"

// Eps is the overlap needed to count as overlapping, and the gap below which a
// move still counts as touching: shapes that merely lie against each other do
// not overlap.
const Eps = 1e-6

// PrimKind is the type of a primitive.
type PrimKind uint8

// Primitive kinds.
const (
	PrimRect PrimKind = iota
	PrimCircle
)

// Prim is a rectangle (X0,Y0)-(X1,Y1) or a circle with center (CX, CY) and
// radius R, in world coordinates.
type Prim struct {
	Kind           PrimKind
	X0, Y0, X1, Y1 float64
	CX, CY, R      float64
}

// Rect2 returns a rectangle primitive.
func Rect2(x0, y0, x1, y1 float64) Prim { return Prim{Kind: PrimRect, X0: x0, Y0: y0, X1: x1, Y1: y1} }

// Circ returns a circle primitive.
func Circ(cx, cy, r float64) Prim { return Prim{Kind: PrimCircle, CX: cx, CY: cy, R: r} }

// Bounds is the bounding box of the primitive.
func (p Prim) Bounds() (x0, y0, x1, y1 float64) {
	if p.Kind == PrimCircle {
		return float64(p.CX - p.R), float64(p.CY - p.R), float64(p.CX + p.R), float64(p.CY + p.R)
	}
	return p.X0, p.Y0, p.X1, p.Y1
}

// Shift returns the primitive moved by (dx, dy).
func (p Prim) Shift(dx, dy float64) Prim {
	if p.Kind == PrimCircle {
		p.CX, p.CY = float64(p.CX+dx), float64(p.CY+dy)
		return p
	}
	p.X0, p.Y0, p.X1, p.Y1 = float64(p.X0+dx), float64(p.Y0+dy), float64(p.X1+dx), float64(p.Y1+dy)
	return p
}

// rectDist is the distance from a point to a rectangle (0 inside).
func rectDist(px, py float64, r Prim) float64 {
	dx, dy := 0.0, 0.0
	if px < r.X0 {
		dx = float64(r.X0 - px)
	} else if px > r.X1 {
		dx = float64(px - r.X1)
	}
	if py < r.Y0 {
		dy = float64(r.Y0 - py)
	} else if py > r.Y1 {
		dy = float64(py - r.Y1)
	}
	return math.Sqrt(float64(float64(dx*dx) + float64(dy*dy)))
}

// Overlap reports whether the interiors of a and b overlap by more than Eps.
func Overlap(a, b Prim) bool { return near(a, b, -Eps, false) }

// Near reports whether a and b overlap or lie within tol (> 0) of each other:
// inflating one of them by tol makes them touch (measured as a real
// distance).
func Near(a, b Prim, tol float64) bool { return near(a, b, tol, true) }

// lt is x < y, or x <= y when incl.
func lt(x, y float64, incl bool) bool {
	if incl {
		return x <= y
	}
	return x < y
}

func near(a, b Prim, tol float64, incl bool) bool {
	switch {
	case a.Kind == PrimRect && b.Kind == PrimRect && incl:
		// the real distance between the rectangles, not the gap per axis: a
		// diagonal near miss is not a contact
		gx := math.Max(math.Max(float64(a.X0-b.X1), float64(b.X0-a.X1)), 0)
		gy := math.Max(math.Max(float64(a.Y0-b.Y1), float64(b.Y0-a.Y1)), 0)
		return math.Sqrt(float64(float64(gx*gx)+float64(gy*gy))) <= tol
	case a.Kind == PrimRect && b.Kind == PrimRect:
		return lt(float64(a.X0-tol), b.X1, incl) && lt(float64(b.X0-tol), a.X1, incl) &&
			lt(float64(a.Y0-tol), b.Y1, incl) && lt(float64(b.Y0-tol), a.Y1, incl)
	case a.Kind == PrimCircle && b.Kind == PrimCircle:
		dx, dy := float64(a.CX-b.CX), float64(a.CY-b.CY)
		d := math.Sqrt(float64(float64(dx*dx) + float64(dy*dy)))
		return lt(d, float64(float64(a.R+b.R)+tol), incl)
	case a.Kind == PrimCircle:
		return lt(rectDist(a.CX, a.CY, b), float64(a.R+tol), incl)
	}
	return lt(rectDist(b.CX, b.CY, a), float64(b.R+tol), incl)
}

// Dir is an axis direction of a sweep.
type Dir uint8

// Sweep directions (screen coordinates: Down is +Y).
const (
	Right Dir = iota
	Left
	Down
	Up
)

// Hit is the result of a sweep: Dist is how far the mover may go before it
// touches the obstacle, (NX, NY) the unit normal of the contact pointing from
// the obstacle to the mover.
type Hit struct {
	Dist   float64
	NX, NY float64
}

// canon maps a primitive into the frame where the sweep goes toward +X: Left
// mirrors x, Down and Up swap x and y (Up also mirrors).
func canon(p Prim, d Dir) Prim {
	switch d {
	case Left:
		return mirrorX(p)
	case Down:
		return swapXY(p)
	case Up:
		return mirrorX(swapXY(p))
	}
	return p
}

func mirrorX(p Prim) Prim {
	if p.Kind == PrimCircle {
		p.CX = -p.CX
		return p
	}
	p.X0, p.X1 = -p.X1, -p.X0
	return p
}

func swapXY(p Prim) Prim {
	if p.Kind == PrimCircle {
		p.CX, p.CY = p.CY, p.CX
		return p
	}
	p.X0, p.Y0, p.X1, p.Y1 = p.Y0, p.X0, p.Y1, p.X1
	return p
}

// uncanon maps a vector from the canonical frame back.
func uncanon(nx, ny float64, d Dir) (float64, float64) {
	switch d {
	case Left:
		return -nx, ny
	case Down:
		return ny, nx
	case Up:
		return ny, -nx
	}
	return nx, ny
}

func strictOverlap(a0, a1, b0, b1 float64) bool {
	return float64(a0+Eps) < b1 && float64(b0+Eps) < a1
}

// Sweep moves a by dist (> 0) in direction d against the fixed b and reports the
// first contact. A contact counts when the mover reaches it no earlier than
// -Eps behind its start (an obstacle that already overlaps the mover by more
// than that does not block it, so a body that starts inside a wall can leave)
// and no later than dist. Shapes that only graze (touch along an edge, or a
// circle tangent to a face) do not block.
func Sweep(a Prim, d Dir, dist float64, b Prim) (Hit, bool) {
	if !(dist > 0) {
		return Hit{}, false
	}
	ca, cb := canon(a, d), canon(b, d)
	var h Hit
	var ok bool
	switch {
	case ca.Kind == PrimRect && cb.Kind == PrimRect:
		h, ok = sweepRectRect(ca, cb, dist)
	case ca.Kind == PrimCircle && cb.Kind == PrimCircle:
		h, ok = sweepCircleCircle(ca, cb, dist)
	case ca.Kind == PrimCircle:
		h, ok = sweepCircleRect(ca, cb, dist)
	default:
		// a rectangle against a circle is the circle against the rectangle moving
		// the other way: mirror x so that the circle comes toward +X
		mc, mr := mirrorX(cb), mirrorX(ca)
		h, ok = sweepCircleRect(mc, mr, dist)
		h.NY = -h.NY // normal on the rectangle is the reverse of the one on the circle (mirrored back: x stays)
	}
	if !ok {
		return Hit{}, false
	}
	h.NX, h.NY = uncanon(h.NX, h.NY, d)
	return h, true
}

// A mover that already overlaps the obstacle by more than Eps is not pushed
// out, but it may not go deeper or through: a move toward the obstacle's
// middle (one that would increase the overlap) is blocked at once (Dist 0), a
// move away from it is free. For circles "toward" means toward the centre of
// the circle (or of the rectangle).
func sweepRectRect(a, b Prim, dist float64) (Hit, bool) {
	if !strictOverlap(a.Y0, a.Y1, b.Y0, b.Y1) {
		return Hit{}, false
	}
	gap := float64(b.X0 - a.X1)
	if gap < -Eps {
		if strictOverlap(a.X0, a.X1, b.X0, b.X1) && float64(a.X0+a.X1) <= float64(b.X0+b.X1) {
			return Hit{Dist: 0, NX: -1}, true // inside, and the middle is ahead
		}
		return Hit{}, false
	}
	if gap > dist {
		return Hit{}, false
	}
	return Hit{Dist: math.Max(gap, 0), NX: -1}, true
}

func sweepCircleCircle(a, b Prim, dist float64) (Hit, bool) {
	R := float64(a.R + b.R)
	dy := float64(b.CY - a.CY)
	if !(math.Abs(dy) < float64(R-Eps)) {
		return Hit{}, false
	}
	px := float64(b.CX - a.CX)
	t := float64(px - math.Sqrt(float64(float64(R*R)-float64(dy*dy))))
	if t < -Eps {
		d := math.Sqrt(float64(float64(px*px) + float64(dy*dy)))
		if d < float64(R-Eps) && px > 0 { // overlapping, and b's centre is ahead
			return Hit{Dist: 0, NX: -1}, true
		}
		return Hit{}, false
	}
	if t > dist {
		return Hit{}, false
	}
	t = math.Max(t, 0)
	nx, ny := float64(float64(a.CX+t)-b.CX), float64(a.CY-b.CY)
	l := math.Sqrt(float64(float64(nx*nx) + float64(ny*ny)))
	if l == 0 {
		return Hit{Dist: t, NX: -1}, true
	}
	return Hit{Dist: t, NX: float64(nx / l), NY: float64(ny / l)}, true
}

// sweepCircleRect: circle a moves toward +X against rectangle b.
func sweepCircleRect(a, b Prim, dist float64) (Hit, bool) {
	var dy, cornerY float64
	switch {
	case a.CY < b.Y0:
		dy, cornerY = float64(b.Y0-a.CY), b.Y0
	case a.CY > b.Y1:
		dy, cornerY = float64(a.CY-b.Y1), b.Y1
	}
	if !(dy < float64(a.R-Eps)) {
		return Hit{}, false
	}
	if dy == 0 { // the center is level with the rectangle: the face is hit
		t := float64(float64(b.X0-a.R) - a.CX)
		if t < -Eps {
			if float64(a.CX+Eps) < float64(b.X1+a.R) && a.CX <= float64(b.X0+b.X1)/2 {
				return Hit{Dist: 0, NX: -1}, true // inside, and the middle is ahead
			}
			return Hit{}, false
		}
		if t > dist {
			return Hit{}, false
		}
		return Hit{Dist: math.Max(t, 0), NX: -1}, true
	}
	dx := math.Sqrt(float64(float64(a.R*a.R) - float64(dy*dy)))
	t := float64(float64(b.X0-dx) - a.CX)
	if t < -Eps {
		if a.CX < b.X0 && rectDist(a.CX, a.CY, b) < float64(a.R-Eps) {
			return Hit{Dist: 0, NX: -1}, true // overlapping the corner, moving deeper
		}
		return Hit{}, false
	}
	if t > dist {
		return Hit{}, false
	}
	t = math.Max(t, 0)
	nx, ny := float64(float64(a.CX+t)-b.X0), float64(a.CY-cornerY)
	l := math.Sqrt(float64(float64(nx*nx) + float64(ny*ny)))
	if l == 0 {
		return Hit{Dist: t, NX: -1}, true
	}
	return Hit{Dist: t, NX: float64(nx / l), NY: float64(ny / l)}, true
}
