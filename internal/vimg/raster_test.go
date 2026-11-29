package vimg

import (
	"reflect"
	"testing"
)

type pt [2]int

func collect(f func(plot func(x, y int))) map[pt]bool {
	m := map[pt]bool{}
	f(func(x, y int) { m[pt{x, y}] = true })
	return m
}

func TestLine(t *testing.T) {
	var pts []pt
	Line(0, 0, 5, 2, func(x, y int) { pts = append(pts, pt{x, y}) })
	want := []pt{{0, 0}, {1, 0}, {2, 1}, {3, 1}, {4, 2}, {5, 2}}
	if !reflect.DeepEqual(pts, want) {
		t.Fatalf("got %v", pts)
	}
	if len(collect(func(p func(x, y int)) { Line(5, 2, 0, 0, p) })) != 6 {
		t.Fatal("reverse")
	}
	n := 0
	Line(3, 3, 3, 3, func(x, y int) { n++ })
	if n != 1 {
		t.Fatal("point")
	}
	for _, p := range [][4]int{{0, 0, 9, 0}, {0, 0, 0, 9}, {0, 0, 9, 9}, {9, 9, 0, 0}, {-3, 4, 7, -2}} {
		n := 0
		Line(p[0], p[1], p[2], p[3], func(x, y int) { n++ })
		if want := max(abs(p[2]-p[0]), abs(p[3]-p[1])) + 1; n != want {
			t.Errorf("%v: %d pixels, want %d", p, n, want)
		}
	}
}

// Ported from the earlier editor: outlines stay inside their box, rectangles
// and ellipses do not depend on the order of the corners, the degenerate cases
// are drawn.
func TestRasterOutlinesAreBoundedSymmetricAndDegenerate(t *testing.T) {
	for name, f := range map[string]func(x0, y0, x1, y1 int, p func(x, y int)){"line": Line, "rect": Rect, "ellipse": Ellipse} {
		for _, end := range []pt{{0, 0}, {0, 7}, {8, 0}, {8, 7}, {1, 7}, {8, 1}} {
			fw := collect(func(p func(x, y int)) { f(0, 0, end[0], end[1], p) })
			if len(fw) == 0 {
				t.Fatalf("%s %v: empty", name, end)
			}
			for q := range fw {
				if q[0] < 0 || q[1] < 0 || q[0] > end[0] || q[1] > end[1] {
					t.Fatalf("%s %v: %v outside the box", name, end, q)
				}
			}
			if name != "line" {
				rv := collect(func(p func(x, y int)) { f(end[0], end[1], 0, 0, p) })
				if !reflect.DeepEqual(fw, rv) {
					t.Fatalf("%s %v: corner order matters", name, end)
				}
			}
		}
	}
	// a 5x5 rectangle outline has 16 pixels, an ellipse in a line-thin box is a line
	if n := len(collect(func(p func(x, y int)) { Rect(0, 0, 4, 4, p) })); n != 16 {
		t.Fatalf("rect outline %d", n)
	}
	if n := len(collect(func(p func(x, y int)) { Ellipse(0, 0, 0, 6, p) })); n != 7 {
		t.Fatalf("degenerate ellipse %d", n)
	}
	// the outline of a bigger ellipse is connected (every pixel touches another)
	set := collect(func(p func(x, y int)) { Ellipse(0, 0, 20, 10, p) })
	for q := range set {
		touch := false
		for dx := -1; dx <= 1; dx++ {
			for dy := -1; dy <= 1; dy++ {
				if (dx != 0 || dy != 0) && set[pt{q[0] + dx, q[1] + dy}] {
					touch = true
				}
			}
		}
		if !touch {
			t.Fatalf("isolated pixel %v", q)
		}
	}
	// symmetric
	for q := range set {
		if !set[pt{20 - q[0], q[1]}] || !set[pt{q[0], 10 - q[1]}] {
			t.Fatalf("not symmetric at %v", q)
		}
	}
}

func TestFillEllipseShape(t *testing.T) {
	set := collect(func(p func(x, y int)) { FillEllipse(0, 0, 4, 4, p) })
	if set[pt{0, 0}] || !set[pt{2, 0}] || !set[pt{2, 2}] || !set[pt{2, 4}] {
		t.Fatal("5x5 disk shape")
	}
	for x := 0; x < 5; x++ {
		for y := 0; y < 5; y++ {
			if set[pt{x, y}] != set[pt{4 - x, 4 - y}] {
				t.Fatal("not symmetric")
			}
		}
	}
	// a one-pixel-wide ellipse box is a full line
	if n := len(collect(func(p func(x, y int)) { FillEllipse(2, 0, 2, 4, p) })); n != 5 {
		t.Fatalf("line-thin ellipse: %d pixels", n)
	}
	if n := len(collect(func(p func(x, y int)) { FillRect(3, 3, 1, 1, p) })); n != 9 {
		t.Fatalf("rect %d", n)
	}
}

func TestStrokeShapes(t *testing.T) {
	e := newEd(t, 5, 5)
	draw(t, e, func(s *Stroke) { s.Shape(ShapeRect, false, 0, 0, 4, 4, cBlack) })
	n := 0
	for _, p := range pixels(e, 0, 0) {
		if p == cBlack {
			n++
		}
	}
	if n != 16 || pixels(e, 0, 0)[12] != cClear {
		t.Fatalf("outline %d", n)
	}
	steps := e.Hist.Len()
	draw(t, e, func(s *Stroke) { s.Shape(ShapeRect, false, 4, 4, 0, 0, cBlack) }) // same shape again
	if e.Hist.Len() != steps {
		t.Fatal("redrawing the same shape is not a change")
	}
	draw(t, e, func(s *Stroke) { s.Shape(ShapeRect, true, 0, 0, 4, 4, cClear) })
	draw(t, e, func(s *Stroke) { s.Shape(ShapeEllipse, true, 0, 0, 4, 4, cBlack) })
	n = 0
	for _, p := range pixels(e, 0, 0) {
		if p == cBlack {
			n++
		}
	}
	if n != 21 { // the 5x5 disk
		t.Fatalf("disk has %d pixels", n)
	}
	s, _ := e.BeginStroke(0, 0, nil)
	if s.Shape(ShapeRect, true, 0, 0, 1<<30, 1, cRed) == nil {
		t.Fatal("huge coordinates accepted")
	}
	if s.Shape(ShapeRect, true, -100000, 0, 4, 4, cRed) == nil {
		t.Fatal("coordinates beyond MaxCoord accepted")
	}
	s.Shape(ShapeRect, true, -1000, -1000, 1000, 1000, cRed) // clipped to the canvas, fast
	if s.Get(2, 2) != cRed {
		t.Fatal("clipped fill")
	}
	s.Cancel()
}
