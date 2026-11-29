package phys

import (
	"math"
	"testing"
)

func approx(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestOverlapPairs(t *testing.T) {
	r := Rect2(0, 0, 10, 10)
	tests := []struct {
		name string
		a, b Prim
		want bool
	}{
		{"rect rect", r, Rect2(5, 5, 15, 15), true},
		{"rect edge", r, Rect2(10, 0, 20, 10), false},
		{"rect apart", r, Rect2(11, 0, 20, 10), false},
		{"circle circle", Circ(0, 0, 5), Circ(8, 0, 5), true},
		{"circle tangent", Circ(0, 0, 5), Circ(10, 0, 5), false},
		{"circle rect", Circ(13, 5, 4), r, true},
		{"circle rect tangent", Circ(14, 5, 4), r, false},
		{"circle rect corner miss", Circ(13, 13, 4), r, false}, // corner distance is sqrt(18) > 4
		{"circle rect corner hit", Circ(12, 12, 4), r, true},
		{"circle inside rect", Circ(5, 5, 1), r, true},
		{"rect circle", r, Circ(12, 5, 3), true},
	}
	for _, tc := range tests {
		if got := Overlap(tc.a, tc.b); got != tc.want {
			t.Errorf("%s: Overlap = %v", tc.name, got)
		}
		if got := Overlap(tc.b, tc.a); got != tc.want {
			t.Errorf("%s (swapped): Overlap = %v", tc.name, got)
		}
	}
	if !Near(r, Rect2(10, 0, 20, 10), 1e-3) || Near(r, Rect2(10.01, 0, 20, 10), 1e-3) {
		t.Error("Near for rects")
	}
	if !Near(Circ(0, 0, 5), Circ(10, 0, 5), 1e-3) || Near(Circ(0, 0, 5), Circ(10.01, 0, 5), 1e-3) {
		t.Error("Near for circles")
	}
}

func TestSweepRectRect(t *testing.T) {
	a := Rect2(0, 0, 10, 10)
	b := Rect2(30, 5, 40, 15)
	h, ok := Sweep(a, Right, 100, b)
	if !ok || !approx(h.Dist, 20) || h.NX != -1 || h.NY != 0 {
		t.Fatalf("%+v %v", h, ok)
	}
	if _, ok := Sweep(a, Right, 19, b); ok {
		t.Fatal("blocked too early")
	}
	if _, ok := Sweep(a, Left, 100, b); ok {
		t.Fatal("blocked by what is behind")
	}
	// directions
	b2 := Rect2(5, 30, 15, 40)
	if h, ok := Sweep(a, Down, 100, b2); !ok || !approx(h.Dist, 20) || h.NY != -1 {
		t.Fatalf("down %+v %v", h, ok)
	}
	b3 := Rect2(5, -40, 15, -30)
	if h, ok := Sweep(a, Up, 100, b3); !ok || !approx(h.Dist, 30) || h.NY != 1 {
		t.Fatalf("up %+v %v", h, ok)
	}
	b4 := Rect2(-40, 0, -30, 10)
	if h, ok := Sweep(a, Left, 100, b4); !ok || !approx(h.Dist, 30) || h.NX != 1 {
		t.Fatalf("left %+v %v", h, ok)
	}
	// a graze along an edge does not block
	if _, ok := Sweep(a, Right, 100, Rect2(30, 10, 40, 20)); ok {
		t.Fatal("grazing blocked")
	}
	// already flush: blocked at once
	if h, ok := Sweep(a, Right, 5, Rect2(10, 0, 20, 10)); !ok || h.Dist != 0 {
		t.Fatalf("%+v %v", h, ok)
	}
	// already overlapping deeply: not pushed out, but it may not go deeper
	if h, ok := Sweep(a, Right, 5, Rect2(5, 0, 20, 10)); !ok || h.Dist != 0 {
		t.Fatalf("moving into the obstacle must be blocked: %+v %v", h, ok)
	}
	if _, ok := Sweep(a, Left, 5, Rect2(5, 0, 20, 10)); ok {
		t.Fatal("moving out of the obstacle must be free")
	}
	if _, ok := Sweep(Rect2(12, 0, 22, 10), Right, 5, Rect2(5, 0, 20, 10)); ok {
		t.Fatal("past the middle, moving on out is free")
	}
	if _, ok := Sweep(a, Right, 0, b); ok {
		t.Fatal("zero distance blocked")
	}
}

func TestSweepCircles(t *testing.T) {
	a := Circ(0, 0, 5)
	h, ok := Sweep(a, Right, 100, Circ(30, 0, 5))
	if !ok || !approx(h.Dist, 20) || !approx(h.NX, -1) || !approx(h.NY, 0) {
		t.Fatalf("%+v %v", h, ok)
	}
	// off-center: contact at an angle
	h, ok = Sweep(a, Right, 100, Circ(30, 6, 5))
	if !ok {
		t.Fatal("no hit")
	}
	want := 30 - math.Sqrt(100-36)
	if !approx(h.Dist, want) || h.NX >= 0 || h.NY >= 0 {
		t.Fatalf("%+v want dist %v", h, want)
	}
	if n := math.Hypot(h.NX, h.NY); !approx(n, 1) {
		t.Fatalf("normal length %v", n)
	}
	if _, ok := Sweep(a, Right, 100, Circ(30, 10, 5)); ok {
		t.Fatal("tangent pass blocked")
	}
	// circle against rect: face and corner
	r := Rect2(30, -10, 40, 10)
	if h, ok := Sweep(a, Right, 100, r); !ok || !approx(h.Dist, 25) {
		t.Fatalf("face %+v %v", h, ok)
	}
	rc := Rect2(30, 3, 40, 20) // top-left corner (30,3): dy=3
	h, ok = Sweep(a, Right, 100, rc)
	if !ok || !approx(h.Dist, 30-4) {
		t.Fatalf("corner %+v %v", h, ok)
	}
	// rect against circle
	h, ok = Sweep(Rect2(0, -10, 10, 10), Right, 100, Circ(30, 0, 5))
	if !ok || !approx(h.Dist, 15) || !approx(h.NX, -1) {
		t.Fatalf("rect->circle %+v %v", h, ok)
	}
	// down onto a circle: the normal points up (negative y)
	h, ok = Sweep(Rect2(-5, 0, 5, 10), Down, 100, Circ(0, 30, 5))
	if !ok || !approx(h.Dist, 15) || h.NY >= 0 {
		t.Fatalf("rect down->circle %+v %v", h, ok)
	}
	// circle landing on a floor
	h, ok = Sweep(Circ(0, 0, 5), Down, 100, Rect2(-50, 20, 50, 30))
	if !ok || !approx(h.Dist, 15) || h.NY != -1 {
		t.Fatalf("circle down->rect %+v %v", h, ok)
	}
	// resting on the floor then moving sideways: no block
	if _, ok := Sweep(Circ(0, 15, 5), Right, 100, Rect2(-50, 20, 50, 30)); ok {
		t.Fatal("circle resting on the floor blocked sideways")
	}
}

// A sweep and the overlap test agree: stopping at Dist leaves the shapes
// touching but not overlapping, and a hair further they overlap.
func TestSweepMatchesOverlap(t *testing.T) {
	movers := []Prim{Rect2(0, 0, 7, 9), Circ(3, 4, 4)}
	obstacles := []Prim{Rect2(30, 2, 41, 12), Circ(33, 5, 6), Rect2(25, -3, 33, 4)}
	for _, a := range movers {
		for _, b := range obstacles {
			for d := Right; d <= Up; d++ {
				bb := b
				switch d {
				case Left:
					bb = b.Shift(-60, 0)
				case Down:
					bb = shiftT(b)
				case Up:
					bb = shiftT(b).Shift(0, -60)
				}
				h, ok := Sweep(a, d, 200, bb)
				if !ok {
					continue
				}
				dx, dy := dirVec(d)
				at := a.Shift(dx*h.Dist, dy*h.Dist)
				if Overlap(at, bb) {
					t.Errorf("overlap at the contact: %v %v %v %+v", a, bb, d, h)
				}
				if !Near(at, bb, 1e-6) {
					t.Errorf("not touching at the contact: %v %v %v %+v", a, bb, d, h)
				}
				past := a.Shift(dx*(h.Dist+0.01), dy*(h.Dist+0.01))
				if !Overlap(past, bb) {
					t.Errorf("no overlap past the contact: %v %v %v %+v", a, bb, d, h)
				}
			}
		}
	}
}

func shiftT(p Prim) Prim { // swap x and y of the obstacle so that it lies below
	if p.Kind == PrimCircle {
		return Circ(p.CY, p.CX, p.R)
	}
	return Rect2(p.Y0, p.X0, p.Y1, p.X1)
}

func dirVec(d Dir) (float64, float64) {
	switch d {
	case Right:
		return 1, 0
	case Left:
		return -1, 0
	case Down:
		return 0, 1
	}
	return 0, -1
}

func TestShapePrims(t *testing.T) {
	p, err := NewRect(4, 3).Prims()
	if err != nil || len(p) != 1 || p[0] != Rect2(0, 0, 4, 3) {
		t.Fatalf("%v %v", p, err)
	}
	if p, err := NewCircle(2).Prims(); err != nil || p[0] != Circ(0, 0, 2) {
		t.Fatalf("%v %v", p, err)
	}
	pix, w, h := maskFrom("##.", "###", ".#.")
	m, err := NewMask(pix, w, h)
	if err != nil {
		t.Fatal(err)
	}
	if p, err := m.Prims(); err != nil || len(p) == 0 {
		t.Fatalf("%v %v", p, err)
	}
	bad := []*Shape{
		{Kind: "tri"}, NewRect(0, 5), NewRect(MaxRectSide+1, 1), NewCircle(0), NewCircle(MaxRadius + 1),
		{Kind: ShapeRect, W: 1, H: 1, R: 2}, {Kind: ShapeCircle, R: 1, W: 1},
		{Kind: ShapeMask, W: 2, H: 2, Mask: "x"}, {Kind: ShapeRect, W: 1, H: 1, Source: "vimg"},
		{Kind: ShapeMask, W: 2, H: 2, R: 1, Mask: m.Mask},
	}
	for i, s := range bad {
		if s.Validate() == nil {
			t.Errorf("bad shape %d accepted: %+v", i, s)
		}
	}
}

func TestPresets(t *testing.T) {
	for _, p := range Presets {
		if p.Body.PresetName() != p.Name {
			t.Errorf("%s -> %s", p.Name, p.Body.PresetName())
		}
	}
	if (&Body{Trigger: true, Script: true}).PresetName() != "" {
		t.Error("a trigger with script has no preset")
	}
	b := &Body{Collide: []string{"a"}}
	c := b.Clone()
	c.Collide[0] = "b"
	if b.Collide[0] != "a" {
		t.Error("clone shares the list")
	}
}

func TestSweepWhileOverlapping(t *testing.T) {
	// circle in circle: toward the other centre is blocked, away is free
	a, b := Circ(0, 0, 5), Circ(4, 0, 5)
	if h, ok := Sweep(a, Right, 3, b); !ok || h.Dist != 0 {
		t.Fatalf("%+v %v", h, ok)
	}
	if _, ok := Sweep(a, Left, 3, b); ok {
		t.Fatal("moving away blocked")
	}
	// circle inside a rectangle, centre left of the middle
	r := Rect2(-3, -10, 13, 10)
	if h, ok := Sweep(Circ(0, 0, 2), Right, 3, r); !ok || h.Dist != 0 {
		t.Fatalf("%+v %v", h, ok)
	}
	if _, ok := Sweep(Circ(0, 0, 2), Left, 3, r); ok {
		t.Fatal("moving out of the rect blocked")
	}
	// overlapping a corner
	if h, ok := Sweep(Circ(0, 0, 5), Right, 3, Rect2(3, 3, 9, 9)); !ok || h.Dist != 0 {
		t.Fatalf("corner %+v %v", h, ok)
	}
	// rect inside a circle
	if h, ok := Sweep(Rect2(-2, -2, 2, 2), Right, 3, Circ(4, 0, 6)); !ok || h.Dist != 0 {
		t.Fatalf("rect in circle %+v %v", h, ok)
	}
}

func TestNearIsADistance(t *testing.T) {
	r := Rect2(0, 0, 10, 10)
	if Near(r, Rect2(10.0008, 10.0008, 20, 20), 1e-3) { // per-axis 0.0008, real distance 0.00113
		t.Fatal("a diagonal near miss counted as contact")
	}
	if !Near(r, Rect2(10.0005, 10.0005, 20, 20), 1e-3) {
		t.Fatal("a close diagonal is a contact")
	}
}

func TestEmptyMaskRejected(t *testing.T) {
	s, err := NewMask(make([]byte, 16), 4, 4)
	if err != nil {
		t.Fatal(err)
	}
	if s.Validate() == nil {
		t.Fatal("an all-zero mask was accepted")
	}
}
