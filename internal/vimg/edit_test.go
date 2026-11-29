package vimg

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"reflect"
	"testing"
)

func TestPencilUndoRedo(t *testing.T) {
	e := newEd(t, 8, 8)
	draw(t, e, func(s *Stroke) { s.Set(1, 1, cRed); s.Set(2, 1, cRed); s.Set(1, 1, cBlack) })
	if e.Doc.At(0, 0, 1, 1) != cBlack || e.Doc.At(0, 0, 2, 1) != cRed {
		t.Fatal("pixels not drawn")
	}
	draw(t, e, func(s *Stroke) { s.Set(1, 1, cClear) })
	if !e.Undo() || e.Doc.At(0, 0, 1, 1) != cBlack {
		t.Fatal("undo second stroke")
	}
	if !e.Undo() || e.Doc.At(0, 0, 1, 1) != cClear || e.Doc.At(0, 0, 2, 1) != cClear {
		t.Fatal("undo stroke")
	}
	if e.Undo() {
		t.Fatal("undo past the beginning")
	}
	if !e.Redo() || !e.Redo() || e.Doc.At(0, 0, 1, 1) != cClear || e.Doc.At(0, 0, 2, 1) != cRed {
		t.Fatal("redo")
	}
	if e.Redo() {
		t.Fatal("redo past the end")
	}
	e.Undo()
	draw(t, e, func(s *Stroke) { s.Set(0, 0, cBlack) })
	if e.Hist.CanRedo() {
		t.Fatal("redo stack survived a new edit")
	}
}

func TestStrokeClipsAndIgnoresNoChange(t *testing.T) {
	e := newEd(t, 4, 4)
	draw(t, e, func(s *Stroke) {
		s.Set(-1, 0, cRed)
		s.Set(4, 0, cRed)
		s.Set(0, 4, cRed)
		s.Set(0, -1, cRed)
		s.Set(0, 0, 71) // not in the palette
		s.Set(0, 0, -1)
	})
	if e.Hist.CanUndo() {
		t.Fatal("clipped stroke recorded")
	}
	draw(t, e, func(s *Stroke) { s.Set(0, 0, cRed); s.Set(0, 0, cClear) })
	if e.Hist.CanUndo() {
		t.Fatal("net no-op stroke recorded")
	}
}

func TestStrokeResetCancel(t *testing.T) {
	e := newEd(t, 8, 8)
	s, _ := e.BeginStroke(0, 0, nil)
	s.Line(0, 0, 7, 7, cRed)
	if s.Changed() != 8 {
		t.Fatalf("changed %d", s.Changed())
	}
	s.Reset()
	if e.Doc.At(0, 0, 3, 3) != cClear {
		t.Fatal("reset left pixels")
	}
	s.Shape(ShapeRect, true, 1, 1, 3, 3, cRed)
	s.Cancel()
	if e.Doc.At(0, 0, 2, 2) != cClear || e.Hist.CanUndo() || s.Commit() {
		t.Fatal("cancel")
	}
}

// Ported: the eraser writes the transparent index, adds a transparent palette
// entry if there is none, reuses it, refuses when the palette is full.
func TestEraserTransparentIndex(t *testing.T) {
	e := newEd(t, 2, 1)
	e.Doc.Palette = []color.NRGBA{{0x10, 0x20, 0x30, 255}, {255, 255, 255, 255}}
	pixels(e, 0, 0)[0], pixels(e, 0, 0)[1] = 1, 1
	initial := append([]byte(nil), pixels(e, 0, 0)...)
	erase := func() {
		s, _ := e.BeginStroke(0, 0, nil)
		i, err := s.EraseIndex()
		if err != nil {
			s.Cancel()
			return
		}
		s.Set(0, 0, i)
		s.Set(1, 0, i)
		s.Commit()
	}
	erase()
	if !bytes.Equal(pixels(e, 0, 0), []byte{2, 2}) || len(e.Doc.Palette) != 3 || e.Doc.Palette[2] != (color.NRGBA{}) || e.Doc.Palette[0].A != 255 {
		t.Fatalf("erase: pix %v palette %v", pixels(e, 0, 0), e.Doc.Palette)
	}
	erase()
	if e.Hist.Len() != 1 || len(e.Doc.Palette) != 3 {
		t.Fatal("a second erase of erased pixels must change nothing")
	}
	e.Undo()
	if !bytes.Equal(pixels(e, 0, 0), initial) || len(e.Doc.Palette) != 2 {
		t.Fatal("undo must remove the added color too")
	}
	e.Redo()
	if len(e.Doc.Palette) != 3 || !bytes.Equal(pixels(e, 0, 0), []byte{2, 2}) {
		t.Fatal("redo must add it again")
	}
	// an eraser stroke that changes nothing leaves the palette alone
	e2 := newEd(t, 1, 1)
	e2.Doc.Palette = []color.NRGBA{{1, 2, 3, 255}}
	s, _ := e2.BeginStroke(0, 0, nil)
	s.EraseIndex()
	if len(e2.Doc.Palette) != 2 {
		t.Fatal("added")
	}
	s.Commit()
	if len(e2.Doc.Palette) != 1 || e2.Hist.CanUndo() {
		t.Fatal("an empty eraser stroke must roll the palette back")
	}
	// a full palette without a transparent color: refused, nothing changes
	e3 := newEd(t, 2, 1)
	e3.Doc.Palette = e3.Doc.Palette[:0]
	for i := 0; i < MaxPalette; i++ {
		e3.Doc.Palette = append(e3.Doc.Palette, color.NRGBA{uint8(i), 0, 0, 255})
	}
	s, _ = e3.BeginStroke(0, 0, nil)
	if _, err := s.EraseIndex(); !errors.Is(err, ErrPaletteFull) {
		t.Fatalf("full palette: %v", err)
	}
	s.Cancel()
	e3.Doc.Palette[255] = color.NRGBA{0xab, 0xcd, 0xef, 0}
	s, _ = e3.BeginStroke(0, 0, nil)
	if i, err := s.EraseIndex(); err != nil || i != 255 {
		t.Fatalf("reuse of an existing transparent color: %d %v", i, err)
	}
}

// Ported: fill works on the selected layer only, by index, 4 neighbors, and a
// no-op fill leaves no history step.
func TestFill(t *testing.T) {
	e := newEd(t, 3, 3)
	copy(pixels(e, 0, 0), []byte{0, 2, 0, 2, 0, 0, 0, 0, 0})
	e.AddLayer(0, 1, "B")
	for i := range pixels(e, 0, 1) {
		pixels(e, 0, 1)[i] = 3
	}
	steps := e.Hist.Len()
	var n int
	draw(t, e, func(s *Stroke) { n = s.Fill(0, 0, cBlack) })
	if n != 1 || !bytes.Equal(pixels(e, 0, 0), []byte{1, 2, 0, 2, 0, 0, 0, 0, 0}) {
		t.Fatalf("fill: %d %v (4-connected: the diagonal must not leak)", n, pixels(e, 0, 0))
	}
	if !bytes.Equal(pixels(e, 0, 1), bytes.Repeat([]byte{3}, 9)) {
		t.Fatal("another layer changed")
	}
	draw(t, e, func(s *Stroke) { s.Fill(0, 0, cBlack) }) // same index: no-op
	if e.Hist.Len() != steps+1 {
		t.Fatal("no-op fill recorded a step")
	}
	filled := append([]byte(nil), pixels(e, 0, 0)...)
	e.Undo()
	if pixels(e, 0, 0)[0] != 0 {
		t.Fatal("undo fill")
	}
	e.Redo()
	if !bytes.Equal(pixels(e, 0, 0), filled) {
		t.Fatal("redo fill")
	}
	draw(t, e, func(s *Stroke) { s.Fill(2, 2, cBlack) })
	if !bytes.Equal(pixels(e, 0, 0), []byte{1, 2, 1, 2, 1, 1, 1, 1, 1}) {
		t.Fatalf("%v", pixels(e, 0, 0))
	}
	s, _ := e.BeginStroke(0, 0, nil)
	if s.Fill(-1, 0, cRed) != 0 || s.Fill(0, 99, cRed) != 0 || s.Fill(0, 0, 200) != 0 {
		t.Fatal("bad fills changed pixels")
	}
	s.Cancel()
}

func TestFillLargeAreaIsFast(t *testing.T) {
	e := newEd(t, 1024, 1024)
	var n int
	draw(t, e, func(s *Stroke) { n = s.Fill(5, 5, cRed) })
	if n != 1<<20 || e.Hist.Bytes() > 7<<20 {
		t.Fatalf("filled %d, history %d bytes", n, e.Hist.Bytes())
	}
}

// Ported: selection masks pencil, eraser, fill and filled shapes.
func TestSelectionMasksEdits(t *testing.T) {
	e := newEd(t, 5, 5)
	sel := e.Doc.SelectRegion(SelectRect, 0, 0, 3, 3, 1, 1)
	if sel == nil || sel.Count() != 9 {
		t.Fatal("selection")
	}
	if e.Hist.CanUndo() {
		t.Fatal("selecting is not an edit")
	}
	drawOn(t, e, 0, 0, sel, func(s *Stroke) { s.Line(0, 2, 4, 2, cBlack) })
	if !bytes.Equal(pixels(e, 0, 0)[10:15], []byte{0, 1, 1, 1, 0}) {
		t.Fatalf("pencil inside the mask only: %v", pixels(e, 0, 0)[10:15])
	}
	drawOn(t, e, 0, 0, sel, func(s *Stroke) { s.Line(0, 2, 4, 2, cClear) })
	for _, p := range pixels(e, 0, 0) {
		if p != 0 {
			t.Fatal("eraser through the mask")
		}
	}
	steps := e.Hist.Len()
	drawOn(t, e, 0, 0, sel, func(s *Stroke) {
		if s.Fill(0, 0, cBlack) != 0 {
			t.Error("fill started outside the selection")
		}
	})
	if e.Hist.Len() != steps {
		t.Fatal("recorded")
	}
	drawOn(t, e, 0, 0, sel, func(s *Stroke) { s.Fill(1, 1, cBlack) })
	n := 0
	for _, p := range pixels(e, 0, 0) {
		if p == cBlack {
			n++
		}
	}
	if n != 9 {
		t.Fatalf("fill is confined to the selection: %d", n)
	}
	drawOn(t, e, 0, 0, sel, func(s *Stroke) { s.Shape(ShapeRect, true, 0, 0, 4, 4, cClear) })
	for _, p := range pixels(e, 0, 0) {
		if p != 0 {
			t.Fatal("filled rect through the mask")
		}
	}
	// a selection of another layer or size is ignored by BeginStroke
	e.AddLayer(0, 1, "B")
	drawOn(t, e, 0, 1, sel, func(s *Stroke) { s.Set(0, 0, cRed) })
	if e.Doc.At(0, 1, 0, 0) != cRed {
		t.Fatal("a stale selection must not mask another layer")
	}
}

func TestSelections(t *testing.T) {
	e := newEd(t, 5, 5)
	d := e.Doc
	sel := d.SelectRegion(SelectEllipse, 0, 0, 4, 4, 0, 0)
	if sel.Contains(0) || !sel.Contains(2) || !sel.Contains(12) || !sel.Contains(22) {
		t.Fatal("ellipse shape")
	}
	for y := 0; y < 5; y++ {
		for x := 0; x < 5; x++ {
			if sel.Mask[y*5+x] != sel.Mask[(4-y)*5+4-x] {
				t.Fatal("not symmetric")
			}
		}
	}
	if s := d.SelectRegion(SelectEllipse, 0, 0, 2, 0, 2, 4); s.Count() != 5 {
		t.Fatal("degenerate ellipse")
	}
	if d.SelectRegion(SelectRect, 0, 0, 5, 0, 0, 0) != nil {
		t.Fatal("a corner outside the canvas must not select")
	}
	if d.SelectRegion(SelectRect, 0, 3, 0, 0, 0, 0) != nil {
		t.Fatal("bad layer")
	}
	// wand and color
	l := pixels(e, 0, 0)
	for i := range l {
		l[i] = 1
	}
	l[0], l[6] = 0, 0 // the diagonal is not connected
	if s := d.SelectWand(0, 0, 0, 0); s.Count() != 1 {
		t.Fatalf("wand count %d", s.Count())
	}
	if s := d.SelectWand(0, 0, 4, 4); s.Count() != 23 {
		t.Fatalf("wand count %d", s.Count())
	}
	if s := d.SelectColor(0, 0, 0, 0); s.Count() != 2 {
		t.Fatalf("by index, disconnected regions included: %d", s.Count())
	}
	if d.SelectWand(0, 0, -1, 0) != nil || d.SelectColor(0, 0, 0, 9) != nil {
		t.Fatal("outside")
	}
	// color selection only looks at the layer it is on
	e.AddLayer(0, 1, "B")
	for i := range pixels(e, 0, 1) {
		pixels(e, 0, 1)[i] = 5
	}
	if s := d.SelectColor(0, 1, 0, 0); s.Count() != 25 || s.Layer != 1 {
		t.Fatal("other layer")
	}
	if e.Hist.Len() != 1 { // only the AddLayer
		t.Fatal("selecting must not touch the history")
	}
	if !sel.Matches(d, 0, 0) || sel.Matches(d, 0, 1) || sel.Matches(d, 1, 0) {
		t.Fatal("Matches")
	}
}

// Ported: moving a selection: overlap, clipping, transparency, history.
func TestMoveSelection(t *testing.T) {
	e := newEd(t, 4, 1)
	e.Doc.Palette = []color.NRGBA{{255, 0, 0, 255}, {}, {0, 255, 0, 255}}
	copy(pixels(e, 0, 0), []byte{0, 2, 1, 2})
	before := append([]byte(nil), pixels(e, 0, 0)...)
	sel := e.Doc.SelectRegion(SelectRect, 0, 0, 0, 0, 2, 0)
	moved, err := e.MoveSelection(sel, 1, 0)
	if err != nil {
		t.Fatal(err)
	}
	// sources are read before writing; transparent selected cells overwrite
	if !bytes.Equal(pixels(e, 0, 0), []byte{1, 0, 2, 1}) {
		t.Fatalf("%v", pixels(e, 0, 0))
	}
	if !reflect.DeepEqual(moved.Mask, []bool{false, true, true, true}) {
		t.Fatalf("moved mask %v", moved.Mask)
	}
	if e.Hist.Len() != 1 {
		t.Fatal("one undo step")
	}
	after := append([]byte(nil), pixels(e, 0, 0)...)
	e.Undo()
	if !bytes.Equal(pixels(e, 0, 0), before) {
		t.Fatal("undo")
	}
	e.Redo()
	if !bytes.Equal(pixels(e, 0, 0), after) {
		t.Fatal("redo")
	}
	// clipping: the part pushed off the canvas is lost
	sel = e.Doc.SelectRegion(SelectRect, 0, 0, 1, 0, 3, 0)
	moved, _ = e.MoveSelection(sel, -3, 0)
	if !bytes.Equal(pixels(e, 0, 0), []byte{1, 1, 1, 1}) || !reflect.DeepEqual(moved.Mask, []bool{true, false, false, false}) {
		t.Fatalf("clip: %v %v", pixels(e, 0, 0), moved.Mask)
	}
	// without a transparent color there is nothing to leave behind
	e.Doc.Palette[1] = color.NRGBA{0, 0, 0, 255}
	steps, snap := e.Hist.Len(), append([]byte(nil), pixels(e, 0, 0)...)
	if _, err := e.MoveSelection(moved, 1, 0); !errors.Is(err, ErrNoClear) {
		t.Fatalf("%v", err)
	}
	if e.Hist.Len() != steps || !bytes.Equal(pixels(e, 0, 0), snap) {
		t.Fatal("a refused move changed something")
	}
	// zero move is a no-op
	e.Doc.Palette[1] = color.NRGBA{}
	if _, err := e.MoveSelection(moved, 0, 0); err != nil || e.Hist.Len() != steps {
		t.Fatal("zero move")
	}
}

func TestMoveSelectionOnlyCurrentLayer(t *testing.T) {
	e := newEd(t, 3, 1)
	e.AddLayer(0, 1, "B")
	copy(pixels(e, 0, 1), []byte{1, 0, 0})
	other := append([]byte(nil), pixels(e, 0, 0)...)
	sel := e.Doc.SelectRegion(SelectRect, 0, 1, 0, 0, 0, 0)
	e.MoveSelection(sel, 1, 0)
	if !bytes.Equal(pixels(e, 0, 0), other) || !bytes.Equal(pixels(e, 0, 1), []byte{0, 1, 0}) {
		t.Fatal("scope")
	}
}

// Ported: crop applies to every frame and layer, keeps animations, is one undo
// step, and refuses what is not a rectangle.
func TestCrop(t *testing.T) {
	e := newEd(t, 4, 3)
	e.AddLayer(0, 1, "Hidden")
	for i := range pixels(e, 0, 0) {
		pixels(e, 0, 0)[i] = byte(i)
		pixels(e, 0, 1)[11-i] = byte(i)
	}
	e.SetLayerVisible(0, 1, false)
	e.SetLayerOpacity(0, 1, 123)
	e.AddFrame(1)
	e.AddFrame(2)
	for f, fr := range e.Doc.Frames {
		for l, ly := range fr.Layers {
			for i := range ly.Pix {
				ly.Pix[i] = byte(i + f*20 + l*12)
			}
		}
	}
	e.AddAnim(Anim{"Loop", 75, []int{1, 0, 2}})
	snapshot := func() *Doc {
		data, err := Marshal(e.Doc)
		if err != nil {
			t.Fatal(err)
		}
		d, err := Unmarshal(data)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	before := snapshot()
	steps := e.Hist.Len()
	sel := e.Doc.SelectRegion(SelectRect, 2, 1, 2, 1, 1, 0) // columns 1..2, rows 0..1
	ok, err := e.Crop(sel)
	if !ok || err != nil {
		t.Fatalf("crop: %v %v", ok, err)
	}
	if e.Doc.W != 2 || e.Doc.H != 2 || e.Hist.Len() != steps+1 {
		t.Fatalf("size %dx%d steps %d", e.Doc.W, e.Doc.H, e.Hist.Len())
	}
	for f, fr := range before.Frames {
		for l, ly := range fr.Layers {
			src := ly.Pix
			got := e.Doc.Frames[f].Layers[l]
			if !bytes.Equal(got.Pix, []byte{src[1], src[2], src[5], src[6]}) || got.Name != ly.Name || got.Visible != ly.Visible || got.Opacity != ly.Opacity {
				t.Fatalf("frame %d layer %d: %v", f, l, got.Pix)
			}
		}
	}
	if !reflect.DeepEqual(e.Doc.Anims, before.Anims) {
		t.Fatal("animations changed")
	}
	if err := e.Doc.Validate(); err != nil {
		t.Fatal(err)
	}
	if _, err := Marshal(e.Doc); err != nil {
		t.Fatal(err)
	}
	cropped := snapshot()
	e.Undo()
	if got := snapshot(); !reflect.DeepEqual(got.Frames, before.Frames) || got.W != 4 || got.H != 3 {
		t.Fatal("undo")
	}
	e.Redo()
	if got := snapshot(); !reflect.DeepEqual(got.Frames, cropped.Frames) || got.W != 2 {
		t.Fatal("redo")
	}
}

func TestCropRefusals(t *testing.T) {
	e := newEd(t, 5, 5)
	d := e.Doc
	snap := func() ([]byte, int) { b, _ := Marshal(d); return b, e.Hist.Len() }
	before, steps := snap()
	whole := d.SelectRegion(SelectRect, 0, 0, 0, 0, 4, 4)
	if ok, err := e.Crop(whole); ok || err != nil {
		t.Fatalf("the full canvas is a no-op: %v %v", ok, err)
	}
	if ok, err := e.Crop(d.SelectRegion(SelectEllipse, 0, 0, 0, 0, 4, 4)); ok || !errors.Is(err, ErrNotRect) {
		t.Fatalf("ellipse: %v %v", ok, err)
	}
	if ok, _ := e.Crop(&Selection{Frame: 0, Layer: 0, W: 5, H: 5, Mask: make([]bool, 25)}); ok {
		t.Fatal("empty selection")
	}
	if _, err := e.Crop(nil); err == nil {
		t.Fatal("nil")
	}
	if _, err := e.Crop(&Selection{W: 3, H: 3, Mask: make([]bool, 9)}); err == nil {
		t.Fatal("size mismatch")
	}
	if after, st := snap(); !bytes.Equal(after, before) || st != steps {
		t.Fatal("a refused crop changed the document")
	}
	// a 1x1 crop works
	if ok, err := e.Crop(d.SelectRegion(SelectRect, 0, 0, 2, 2, 2, 2)); !ok || err != nil || d.W != 1 || d.H != 1 {
		t.Fatal("1x1")
	}
}

func TestLayers(t *testing.T) {
	e := newEd(t, 4, 4)
	if err := e.AddLayer(0, 1, "Top"); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []struct {
		f, at int
		n     string
	}{{0, 9, "x"}, {0, 0, ""}, {0, 0, "a\nb"}, {3, 0, "x"}} {
		if e.AddLayer(bad.f, bad.at, bad.n) == nil {
			t.Fatalf("%+v accepted", bad)
		}
	}
	drawOn(t, e, 0, 1, nil, func(s *Stroke) { s.Set(0, 0, cRed) })
	e.RenameLayer(0, 1, "Hat")
	e.SetLayerVisible(0, 1, false)
	e.SetLayerOpacity(0, 1, 128)
	l := e.Doc.Frames[0].Layers[1]
	if l.Name != "Hat" || l.Visible || l.Opacity != 128 {
		t.Fatal("layer props")
	}
	e.MoveLayer(0, 1, 0)
	if e.Doc.Frames[0].Layers[0].Name != "Hat" {
		t.Fatal("move layer")
	}
	e.DeleteLayer(0, 0)
	if len(e.Doc.Frames[0].Layers) != 1 || e.DeleteLayer(0, 0) == nil {
		t.Fatal("delete / last layer")
	}
	for e.Undo() {
	}
	if len(e.Doc.Frames[0].Layers) != 1 || e.Doc.Frames[0].Layers[0].Name != "Layer 1" {
		t.Fatal("undo all")
	}
	for e.Redo() {
	}
	e.Undo() // undo the delete: the pixel returns
	if e.Doc.At(0, 0, 0, 0) != cRed {
		t.Fatal("deleted layer lost its pixels")
	}
	for len(e.Doc.Frames[0].Layers) < MaxLayers {
		if err := e.AddLayer(0, 0, "L"); err != nil {
			t.Fatal(err)
		}
	}
	if e.AddLayer(0, 0, "L") == nil {
		t.Fatal("layer limit not enforced")
	}
}

func TestEveryFrameHasItsOwnLayers(t *testing.T) {
	e := newEd(t, 2, 2)
	e.AddFrame(1)
	e.AddLayer(1, 1, "Only in frame 1")
	if len(e.Doc.Frames[0].Layers) != 1 || len(e.Doc.Frames[1].Layers) != 2 {
		t.Fatal("layer sets are independent")
	}
	e.DuplicateFrame(1)
	if len(e.Doc.Frames[2].Layers) != 2 || e.Doc.Frames[2].Layers[1].Name != "Only in frame 1" {
		t.Fatal("a copy keeps the layers")
	}
	if err := e.Doc.Validate(); err != nil {
		t.Fatal(err)
	}
	// the data limit counts every layer of every frame
	big := newEd(t, 1024, 1024)
	for i := 0; i < 7; i++ {
		if err := big.AddLayer(0, 1, "L"); err != nil {
			t.Fatalf("layer %d: %v", i, err)
		}
	}
	if err := big.AddFrame(1); !errors.Is(err, ErrTooBig) {
		t.Fatalf("8 MiB reached: %v", err)
	}
	if err := big.AddLayer(0, 1, "L"); !errors.Is(err, ErrTooBig) {
		t.Fatalf("one layer more: %v", err)
	}
	if err := big.DuplicateFrame(0); !errors.Is(err, ErrTooBig) {
		t.Fatalf("dup: %v", err)
	}
}

func TestFramesAndAnimations(t *testing.T) {
	e := newEd(t, 4, 4)
	draw(t, e, func(s *Stroke) { s.Set(0, 0, cRed) })
	e.AddFrame(1)
	e.AddFrame(2)
	e.AddFrame(3)
	drawOn(t, e, 2, 0, nil, func(s *Stroke) { s.Set(1, 1, cBlack) })
	if len(e.Doc.Frames) != 4 {
		t.Fatal("frames")
	}
	if err := e.AddAnim(Anim{"walk", 100, []int{0, 1, 2, 3, 2, 1}}); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []Anim{{"walk", 100, []int{0}}, {"x", 100, nil}, {"x", 100, []int{4}}, {"x", 100, []int{-1}}, {"x", 0, []int{0}}, {"x", 60001, []int{0}}, {"", 100, []int{0}}} {
		if e.AddAnim(bad) == nil {
			t.Fatalf("bad anim accepted: %+v", bad)
		}
	}
	e.AddAnim(Anim{"idle", 50, []int{1}})
	e.AddAnim(Anim{"tail", 50, []int{2, 3}})

	e.DuplicateFrame(0) // the copy is frame 1; every step keeps showing the same content
	if len(e.Doc.Frames) != 5 || e.Doc.At(1, 0, 0, 0) != cRed {
		t.Fatal("duplicate")
	}
	want := [][]int{{0, 2, 3, 4, 3, 2}, {2}, {3, 4}}
	for i, w := range want {
		if !reflect.DeepEqual(e.Doc.Anims[i].Frames, w) {
			t.Fatalf("anim %d after insert: %v want %v", i, e.Doc.Anims[i].Frames, w)
		}
	}
	drawOn(t, e, 1, 0, nil, func(s *Stroke) { s.Set(0, 0, cBlack) })
	if e.Doc.At(0, 0, 0, 0) != cRed {
		t.Fatal("duplicate shares pixels")
	}
	e.Undo()
	e.DeleteFrame(4) // the old last frame: steps showing it vanish
	if got := e.Doc.Anims[2].Frames; !reflect.DeepEqual(got, []int{3}) {
		t.Fatalf("tail: %v", got)
	}
	e.DeleteFrame(2) // idle shows only this frame: gone
	if len(e.Doc.Anims) != 2 || e.Doc.Anims[0].Name != "walk" || e.Doc.Anims[1].Name != "tail" {
		t.Fatalf("%+v", e.Doc.Anims)
	}
	if err := e.Doc.Validate(); err != nil {
		t.Fatal(err)
	}
	for e.Undo() {
	}
	if len(e.Doc.Frames) != 1 || len(e.Doc.Anims) != 0 {
		t.Fatalf("undo all: %d frames %d anims", len(e.Doc.Frames), len(e.Doc.Anims))
	}
	for e.Redo() {
	}
	if err := e.Doc.Validate(); err != nil {
		t.Fatal(err)
	}
	e2 := newEd(t, 2, 2)
	if e2.DeleteFrame(0) == nil {
		t.Fatal("deleted the last frame")
	}
	for len(e2.Doc.Frames) < MaxFrames {
		if err := e2.AddFrame(len(e2.Doc.Frames)); err != nil {
			t.Fatal(err)
		}
	}
	if e2.AddFrame(0) == nil || e2.DuplicateFrame(0) == nil {
		t.Fatal("frame limit")
	}
}

func TestAnimationsEditing(t *testing.T) {
	e := newEd(t, 2, 2)
	e.AddFrame(1)
	e.AddAnim(Anim{"a", 100, []int{0, 1, 0}})
	e.AddAnim(Anim{"b", 100, []int{1}})
	if e.UpdateAnim(1, Anim{"a", 100, []int{1}}) == nil {
		t.Fatal("name taken")
	}
	if err := e.UpdateAnim(0, Anim{"a2", 250, []int{1, 1, 0, 0}}); err != nil {
		t.Fatal(err)
	}
	if a := e.Doc.Anims[0]; a.Name != "a2" || a.DurationMs != 250 || len(a.Frames) != 4 {
		t.Fatal("update")
	}
	steps := e.Hist.Len()
	e.UpdateAnim(0, e.Doc.Anims[0])
	if e.Hist.Len() != steps {
		t.Fatal("identical update recorded")
	}
	e.Undo()
	if e.Doc.Anims[0].Name != "a" || !reflect.DeepEqual(e.Doc.Anims[0].Frames, []int{0, 1, 0}) {
		t.Fatal("undo update")
	}
	e.RemoveAnim(0)
	e.Undo()
	if len(e.Doc.Anims) != 2 || e.RemoveAnim(5) == nil || e.UpdateAnim(-1, Anim{}) == nil {
		t.Fatal("remove/undo/range")
	}
	// the stored sequence is not aliased to the caller's slice
	seq := []int{0, 1}
	e.AddAnim(Anim{"c", 10, seq})
	seq[0] = 1
	if e.Doc.Anims[2].Frames[0] != 0 {
		t.Fatal("aliasing")
	}
}

// The palette is indexed: editing a color recolors its pixels.
func TestPaletteRecolorsPixels(t *testing.T) {
	e := newEd(t, 2, 1)
	draw(t, e, func(s *Stroke) { s.Set(0, 0, cRed); s.Set(1, 0, cRed) })
	if err := e.SetColor(cRed, color.NRGBA{1, 2, 3, 255}); err != nil {
		t.Fatal(err)
	}
	img := e.Doc.Flatten(0)
	if img.NRGBAAt(0, 0) != (color.NRGBA{1, 2, 3, 255}) || img.NRGBAAt(1, 0) != (color.NRGBA{1, 2, 3, 255}) {
		t.Fatal("pixels must follow the palette")
	}
	e.Undo()
	if e.Doc.Flatten(0).NRGBAAt(0, 0) != (color.NRGBA{255, 0x40, 0x40, 255}) {
		t.Fatal("undo")
	}
	n := len(e.Doc.Palette)
	i, err := e.AddColor(color.NRGBA{9, 9, 9, 9})
	if err != nil || i != n || e.Doc.FindColor(color.NRGBA{9, 9, 9, 9}) != n || e.Doc.FindColor(color.NRGBA{8, 8, 8, 8}) != -1 {
		t.Fatal("add / find")
	}
	e.Undo()
	if len(e.Doc.Palette) != n {
		t.Fatal("undo add")
	}
	for len(e.Doc.Palette) < MaxPalette {
		e.AddColor(color.NRGBA{1, 1, uint8(len(e.Doc.Palette)), 255})
	}
	if _, err := e.AddColor(color.NRGBA{}); !errors.Is(err, ErrPaletteFull) {
		t.Fatal("palette limit")
	}
	if e.SetColor(300, color.NRGBA{}) == nil || e.RemoveColor(-1) == nil {
		t.Fatal("range")
	}
}

func TestRemoveColorReindexes(t *testing.T) {
	e := newEd(t, 3, 1)
	e.AddFrame(1)
	copy(pixels(e, 0, 0), []byte{5, 7, 6})
	copy(pixels(e, 1, 0), []byte{7, 5, 5})
	pal := append([]color.NRGBA(nil), e.Doc.Palette...)
	before0 := e.Doc.Flatten(0)
	if err := e.RemoveColor(6); err != nil {
		t.Fatal(err)
	}
	if len(e.Doc.Palette) != len(pal)-1 || !bytes.Equal(pixels(e, 0, 0), []byte{5, 6, 0}) || !bytes.Equal(pixels(e, 1, 0), []byte{6, 5, 5}) {
		t.Fatalf("%v %v", pixels(e, 0, 0), pixels(e, 1, 0))
	}
	after := e.Doc.Flatten(0)
	if after.NRGBAAt(0, 0) != before0.NRGBAAt(0, 0) || after.NRGBAAt(1, 0) != before0.NRGBAAt(1, 0) {
		t.Fatal("other colors must keep their look")
	}
	e.Undo()
	if !reflect.DeepEqual(e.Doc.Palette, pal) || !bytes.Equal(pixels(e, 0, 0), []byte{5, 7, 6}) || !bytes.Equal(pixels(e, 1, 0), []byte{7, 5, 5}) {
		t.Fatal("undo")
	}
	e.Redo()
	if err := e.Doc.Validate(); err != nil {
		t.Fatal(err)
	}
	one := newEd(t, 1, 1)
	one.Doc.Palette = one.Doc.Palette[:1]
	if one.RemoveColor(0) == nil {
		t.Fatal("removed the last color")
	}
}

func TestTransforms(t *testing.T) {
	e := newEd(t, 4, 4)
	draw(t, e, func(s *Stroke) { s.Set(0, 0, cRed); s.Set(1, 0, cBlack); s.Set(3, 3, cWhite) })
	snap := func() []byte { return append([]byte(nil), pixels(e, 0, 0)...) }
	orig := snap()
	at := func(x, y int) int { return e.Doc.At(0, 0, x, y) }

	e.FlipH(0, 0)
	if at(3, 0) != cRed || at(2, 0) != cBlack || at(0, 3) != cWhite {
		t.Fatal("flip h")
	}
	e.Undo()
	e.FlipV(0, 0)
	if at(0, 3) != cRed || at(3, 0) != cWhite {
		t.Fatal("flip v")
	}
	e.Undo()
	e.Rotate90(0, 0, true)
	if at(3, 0) != cRed || at(3, 1) != cBlack || at(0, 3) != cWhite {
		t.Fatal("rotate cw")
	}
	e.Undo()
	e.Rotate90(0, 0, false)
	if at(0, 3) != cRed || at(0, 2) != cBlack || at(3, 0) != cWhite {
		t.Fatal("rotate ccw")
	}
	e.Undo()
	for i := 0; i < 4; i++ {
		e.Rotate90(0, 0, true)
	}
	if !bytes.Equal(snap(), orig) {
		t.Fatal("4x rotate")
	}
	for i := 0; i < 4; i++ {
		e.Undo()
	}
	e.Shift(0, 0, 1, 1)
	if at(1, 1) != cRed || at(2, 1) != cBlack || at(3, 3) != cClear {
		t.Fatal("shift clips off-canvas pixels")
	}
	e.Undo()
	e.Clear(0, 0)
	if at(0, 0) != cClear || at(3, 3) != cClear {
		t.Fatal("clear")
	}
	e.Undo()
	if !bytes.Equal(snap(), orig) {
		t.Fatal("undo")
	}
	if r := newEd(t, 4, 2); r.Rotate90(0, 0, true) != ErrSquare {
		t.Fatal("rotate on non-square canvas")
	}
	if e.Shift(0, 0, 1<<30, 0) == nil || e.FlipH(0, 5) == nil || e.FlipH(5, 0) == nil {
		t.Fatal("bad arguments accepted")
	}
	// Clear fills with the transparent index even when it is not 0
	e.Doc.Palette = append([]color.NRGBA{{9, 9, 9, 255}}, e.Doc.Palette...)
	for i := range pixels(e, 0, 0) {
		pixels(e, 0, 0)[i]++
	}
	e.Clear(0, 0)
	if at(2, 2) != 1 {
		t.Fatalf("clear used index %d", at(2, 2))
	}
}

func TestPick(t *testing.T) {
	e := newEd(t, 4, 4)
	draw(t, e, func(s *Stroke) { s.Set(2, 2, 9) })
	if i, ok := e.Pick(0, 0, 2, 2); !ok || i != 9 {
		t.Fatal("pick")
	}
	if i, ok := e.Pick(0, 0, 0, 0); !ok || i != cClear {
		t.Fatal("index 0 is an ordinary pick")
	}
	if _, ok := e.Pick(0, 0, 9, 9); ok {
		t.Fatal("outside")
	}
	if _, ok := e.Pick(0, 4, 0, 0); ok {
		t.Fatal("bad layer")
	}
}

func TestHistoryLimits(t *testing.T) {
	// 128 steps across both stacks
	e := newEd(t, 64, 1)
	for i := 0; i < 200; i++ {
		x := i % 64
		draw(t, e, func(s *Stroke) { s.Set(x, 0, 1+i%5) })
	}
	if e.Hist.Len() != MaxHistorySteps {
		t.Fatalf("%d steps kept", e.Hist.Len())
	}
	for i := 0; i < 20; i++ {
		e.Undo()
	}
	if e.Hist.Len()+e.Hist.RedoLen() != MaxHistorySteps {
		t.Fatalf("undo %d + redo %d", e.Hist.Len(), e.Hist.RedoLen())
	}
	// bytes
	e2 := newEd(t, 64, 64)
	e2.Hist.Cap = 20000
	for i := 0; i < 50; i++ {
		x := i
		draw(t, e2, func(s *Stroke) {
			for y := 0; y < 64; y++ {
				s.Set(x, y, 1+i%2)
			}
		})
	}
	if e2.Hist.Bytes() > 20000 || e2.Hist.Len() < 10 || e2.Hist.Len() >= 50 {
		t.Fatalf("%d bytes, %d steps", e2.Hist.Bytes(), e2.Hist.Len())
	}
	// one huge edit above the cap is still undoable
	e2.Hist.Cap = 100
	draw(t, e2, func(s *Stroke) { s.Shape(ShapeRect, true, 0, 0, 63, 63, 7) })
	if e2.Hist.Len() != 1 || !e2.Undo() {
		t.Fatal("newest command must be kept")
	}
	if MaxHistoryBytes != 64<<20 || MaxHistorySteps != 128 {
		t.Fatal("history limits")
	}
}

func TestDiffNotFullCopy(t *testing.T) {
	e := newEd(t, 1024, 1024)
	draw(t, e, func(s *Stroke) { s.Set(5, 5, cRed) })
	if e.Hist.Bytes() > 200 {
		t.Fatalf("one pixel costs %d bytes of history", e.Hist.Bytes())
	}
}

func TestDirtyFlag(t *testing.T) {
	e := newEd(t, 4, 4)
	e.Hist.MarkSaved()
	if e.Hist.Dirty() {
		t.Fatal("dirty after save")
	}
	draw(t, e, func(s *Stroke) { s.Set(0, 0, cRed) })
	if !e.Hist.Dirty() {
		t.Fatal("clean after edit")
	}
	e.Undo()
	if e.Hist.Dirty() {
		t.Fatal("undo to the saved state should be clean")
	}
	e.Redo()
	e.Hist.MarkSaved()
	draw(t, e, func(s *Stroke) { s.Set(1, 0, cRed) })
	e.Undo()
	if e.Hist.Dirty() {
		t.Fatal("saved state after redo")
	}
	e.Undo()
	if !e.Hist.Dirty() {
		t.Fatal("older state is not the saved one")
	}
}

func TestDirtyAfterHistoryTrim(t *testing.T) {
	e := newEd(t, 8, 8)
	e.Hist.Cap = 200
	e.Hist.MarkSaved()
	for i := 0; i < 20; i++ {
		x, y := i%8, i/8
		draw(t, e, func(s *Stroke) { s.Set(x, y, cRed) })
	}
	if e.Hist.Len() >= 20 {
		t.Fatal("history was not trimmed")
	}
	for e.Undo() {
	}
	if !e.Hist.Dirty() {
		t.Fatal("undoing everything that is left is not the saved state: must be dirty")
	}
	e.Hist.Clear()
	if !e.Hist.Dirty() {
		t.Fatal("Clear")
	}
	e.Hist.MarkSaved()
	if e.Hist.Dirty() {
		t.Fatal("clean after save")
	}
}

func TestRevChanges(t *testing.T) {
	e := newEd(t, 4, 4)
	r := e.Doc.Rev()
	s, _ := e.BeginStroke(0, 0, nil)
	s.Set(0, 0, cRed)
	if e.Doc.Rev() == r {
		t.Fatal("rev must change during a stroke")
	}
}

func TestStaleStrokeIsDropped(t *testing.T) {
	e := newEd(t, 4, 4)
	e.AddLayer(0, 1, "B")
	s, _ := e.BeginStroke(0, 1, nil)
	s.Set(0, 0, cRed)
	e.DeleteLayer(0, 1) // the layer disappears under the stroke
	if s.Commit() {
		t.Fatal("a stroke on a deleted layer must not record")
	}
	e.Undo() // undo the delete
	if e.Doc.At(0, 1, 0, 0) != cRed {
		// the pixel was written to the detached buffer before delete was undone; it is the same buffer
		t.Log("note: the stroke wrote into the layer's own buffer")
	}
}

func TestColorCandidate(t *testing.T) {
	// round trip over a coarse color cube
	for r := 0; r < 256; r += 51 {
		for g := 0; g < 256; g += 51 {
			for b := 0; b < 256; b += 17 {
				c := color.NRGBA{uint8(r), uint8(g), uint8(b), 200}
				if got := NewCandidate(c).RGBA(); got != c {
					t.Fatalf("%v -> %v", c, got)
				}
			}
		}
	}
	cand := NewCandidate(color.NRGBA{255, 0, 0, 255})
	if cand.H != 0 || cand.S != 1 || cand.V != 1 {
		t.Fatalf("%+v", cand)
	}
	// hue is kept through gray and black
	cand = NewCandidate(color.NRGBA{0, 0, 255, 255})
	h := cand.H
	cand.SetSV(0.5, 1) // black
	if cand.RGBA() != (color.NRGBA{0, 0, 0, 255}) || cand.H != h {
		t.Fatal("black keeps the hue")
	}
	cand.SetSV(0, 0)
	if cand.RGBA() != (color.NRGBA{255, 255, 255, 255}) {
		t.Fatal("white")
	}
	cand.SetSV(-5, 7) // clamped
	if cand.S != 0 || cand.V != 0 {
		t.Fatal("clamp")
	}
	cand.SetHue(2)
	if cand.H != 1 {
		t.Fatal("hue clamp")
	}
	cand.Alpha = 10
	cand.SetSV(1, 0)
	cand.SetHue(1.0 / 3)
	if got := cand.RGBA(); got != (color.NRGBA{0, 255, 0, 10}) {
		t.Fatalf("%v", got)
	}
	if NewCandidate(color.NRGBA{0x80, 0x80, 0x80, 0}).Alpha != 0 {
		t.Fatal("alpha is independent")
	}
}

func TestHugeFilledEllipseIsClipped(t *testing.T) {
	e := newEd(t, 16, 16)
	s, _ := e.BeginStroke(0, 0, nil)
	if err := s.Shape(ShapeEllipse, true, -60000, -60000, 60000, 60000, cRed); err != nil {
		t.Fatal(err)
	}
	if s.Get(8, 8) != cRed || s.Get(0, 0) != cRed {
		t.Fatal("the visible part of a huge disk must be filled")
	}
	s.Cancel()
	// a clipped ellipse equals the visible part of the unclipped one
	want := map[pt]bool{}
	FillEllipse(-3, -2, 12, 9, func(x, y int) {
		if x >= 0 && y >= 0 && x < 16 && y < 16 {
			want[pt{x, y}] = true
		}
	})
	s, _ = e.BeginStroke(0, 0, nil)
	s.Shape(ShapeEllipse, true, -3, -2, 12, 9, cRed)
	got := map[pt]bool{}
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			if s.Get(x, y) == cRed {
				got[pt{x, y}] = true
			}
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatal("clipping changed the shape")
	}
	s.Cancel()
}

func TestRemoveOnlyTransparentColorRefused(t *testing.T) {
	e := newEd(t, 2, 2)
	before := append([]color.NRGBA(nil), e.Doc.Palette...)
	if err := e.RemoveColor(0); !errors.Is(err, ErrLastClear) {
		t.Fatalf("%v", err)
	}
	if !reflect.DeepEqual(e.Doc.Palette, before) || e.Hist.Len() != 0 {
		t.Fatal("a refused removal changed something")
	}
	// with a second transparent color it is fine, and BlankIndex stays valid
	e.AddColor(color.NRGBA{5, 5, 5, 0})
	if err := e.RemoveColor(0); err != nil {
		t.Fatal(err)
	}
	if i := e.Doc.TransparentIndex(); i < 0 || e.Doc.Palette[i].A != 0 {
		t.Fatal("no transparent color left")
	}
	// a palette without any transparent color may lose any entry
	e2 := newEd(t, 2, 2)
	e2.Doc.Palette = []color.NRGBA{{1, 1, 1, 255}, {2, 2, 2, 255}}
	if err := e2.RemoveColor(0); err != nil {
		t.Fatal(err)
	}
}

func TestMoveSelectionOffCanvasLeavesNoSelection(t *testing.T) {
	e := newEd(t, 4, 4)
	draw(t, e, func(s *Stroke) { s.Set(1, 1, cRed) })
	sel := e.Doc.SelectRegion(SelectRect, 0, 0, 1, 1, 1, 1)
	moved, err := e.MoveSelection(sel, 10, 0)
	if err != nil || moved != nil {
		t.Fatalf("moved %v err %v", moved, err)
	}
	if e.Doc.At(0, 0, 1, 1) != cClear {
		t.Fatal("the pixel is gone with it")
	}
	e.Undo()
	if e.Doc.At(0, 0, 1, 1) != cRed {
		t.Fatal("undo")
	}
}

func TestFlattenIntoMatchesFlatten(t *testing.T) {
	e := newEd(t, 8, 8)
	draw(t, e, func(s *Stroke) { s.Set(1, 1, cRed); s.Set(2, 3, cRed) })
	buf := e.Doc.Flatten(0)
	draw(t, e, func(s *Stroke) { s.Set(5, 5, cRed) }) // buf is now stale and dirty
	if !e.Doc.FlattenInto(buf, 0) {
		t.Fatal("same size must be accepted")
	}
	if !bytes.Equal(buf.Pix, e.Doc.Flatten(0).Pix) {
		t.Fatal("reused buffer differs from a fresh Flatten")
	}
	if e.Doc.FlattenInto(image.NewNRGBA(image.Rect(0, 0, 3, 3)), 0) {
		t.Fatal("wrong size must be refused")
	}
}
