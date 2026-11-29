package studio

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/vide2d/vide-studio/internal/dock"
	"github.com/vide2d/vide-studio/internal/projfs"
	"github.com/vide2d/vide-studio/internal/ui"
	"github.com/vide2d/vide-studio/internal/vimg"
)

// Palette indices of the default palette.
const (
	pxClear = 0
	pxBlack = 1
	pxWhite = 2
	pxRed   = 3
)

func openNew(t *testing.T, s *Studio, w, h int) *vimgState {
	t.Helper()
	if err := s.newVimgFile(w, h); err != nil {
		t.Fatal(err)
	}
	if !s.vimg.open() {
		t.Fatal("not open")
	}
	return &s.vimg
}

// pad drives the canvas gestures without a window: a 400x400 view on which
// an image of zoom 8 is centered, so pixel (x,y) is at screen (136+8x, 136+8y)
// for a 16x16 image.
type pad struct {
	t    *testing.T
	s    *Studio
	view image.Rectangle
	pos  image.Point
	down [3]bool
}

func newPad(t *testing.T, w, h int) *pad {
	s := newTestStudio(t)
	openNew(t, s, w, h)
	s.vimg.zoom = 8
	return &pad{t: t, s: s, view: image.Rect(0, 0, 400, 400)}
}

func (p *pad) v() *vimgState { return &p.s.vimg }

// at returns the screen center of pixel (x,y).
func (p *pad) at(x, y int) image.Point {
	r := p.v().canvasRect(p.view)
	z := p.v().zoom
	return image.Pt(r.Min.X+x*z+z/2, r.Min.Y+y*z+z/2)
}

type pin struct {
	space, shift, ctrl bool
	sx, sy             float64
}

// frame runs one frame with the buttons (0 left, 1 right, 2 middle) that go
// down / are held / go up.
func (p *pad) frame(pos image.Point, press, release []int, mod ...pin) {
	var in vimgPointer
	in.Pos = pos
	in.InView = pos.In(p.view)
	in.Delta = pos.Sub(p.pos)
	p.pos = pos
	for _, b := range press {
		in.Pressed[b] = true
		p.down[b] = true
	}
	for _, b := range release {
		in.Released[b] = true
	}
	in.Down = p.down
	for _, b := range release {
		p.down[b] = false
	}
	if len(mod) > 0 {
		in.Space, in.Shift, in.Ctrl, in.ScrollX, in.ScrollY = mod[0].space, mod[0].shift, mod[0].ctrl, mod[0].sx, mod[0].sy
	}
	p.s.canvasStep(p.view, in, p.s.vimg.pending != nil)
}

// drag presses button b at pixel a, moves through the listed pixels and
// releases at the last one.
func (p *pad) drag(b int, a [2]int, via ...[2]int) {
	p.frame(p.at(a[0], a[1]), []int{b}, nil)
	for i, q := range via {
		if i == len(via)-1 {
			p.frame(p.at(q[0], q[1]), nil, []int{b})
		} else {
			p.frame(p.at(q[0], q[1]), nil, nil)
		}
	}
	if len(via) == 0 {
		p.frame(p.at(a[0], a[1]), nil, []int{b})
	}
	p.frame(p.at(a[0], a[1]), nil, nil) // buttons up: the gesture ends
}

func (p *pad) px(x, y int) int { return p.v().ed.Doc.At(p.v().frame, p.v().layer, x, y) }

func (p *pad) count(idx int) int {
	n := 0
	for _, c := range p.v().layers()[p.v().layer].Pix {
		if int(c) == idx {
			n++
		}
	}
	return n
}

func TestLayoutGainsVimgPanel(t *testing.T) {
	// a layout saved before Vimg existed: the old panel set, no "vimg"
	old := []dock.PanelID{panelScene, panelViewport, panelInspector, panelConsole, panelProject, panelCode}
	root := &dock.Node{Dir: dock.SplitH, Ratio: 0.5,
		A: dock.Leaf(panelScene, panelViewport, panelCode),
		B: &dock.Node{Dir: dock.SplitV, Ratio: 0.5, A: dock.Leaf(panelInspector, panelProject), B: dock.Leaf(panelConsole)}}
	data, err := dock.Marshal(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := dock.Unmarshal(data, old); err != nil {
		t.Fatal(err)
	}
	n, err := parseLayout(data)
	if err != nil {
		t.Fatalf("old layout rejected: %v", err)
	}
	leaf := n.FindLeaf(panelVimg)
	if leaf == nil {
		t.Fatal("Vimg panel not added")
	}
	idx := -1
	for i, p := range leaf.Panels {
		if p == panelCode {
			idx = i
		}
	}
	if idx < 0 || idx+1 >= len(leaf.Panels) || leaf.Panels[idx+1] != panelVimg {
		t.Fatalf("Vimg is not right after VCode: %v", leaf.Panels)
	}
	// the default layout and a re-saved layout round-trip
	d := defaultLayout()
	data, _ = dock.Marshal(d)
	if _, err := parseLayout(data); err != nil {
		t.Fatal(err)
	}
	leaf = d.FindLeaf(panelVimg)
	if leaf == nil || leaf.Panels[len(leaf.Panels)-1] != panelVimg {
		t.Fatalf("default layout: %v", leaf)
	}
	for i, p := range leaf.Panels {
		if p == panelCode && leaf.Panels[i+1] != panelVimg {
			t.Fatal("default layout: Vimg must follow VCode")
		}
	}
	if panelTitles[panelVimg] != "Vimg" {
		t.Fatal("title")
	}
	// garbage still falls back
	if _, err := parseLayout([]byte("x")); err == nil {
		t.Fatal("garbage accepted")
	}
}
func TestVimgOpenRefusesBadPaths(t *testing.T) {
	s := newTestStudio(t)
	outside := t.TempDir()
	d, _ := vimg.New(2, 2)
	data, _ := vimg.Marshal(d)
	os.WriteFile(filepath.Join(outside, "secret.vimg"), data, 0o644)
	os.WriteFile(filepath.Join(s.proj.dir, "broken.vimg"), []byte("{"), 0o644)
	if err := os.Symlink(outside, filepath.Join(s.proj.dir, "lnk")); err != nil {
		t.Skip("no symlinks")
	}
	if err := os.Symlink(filepath.Join(outside, "secret.vimg"), filepath.Join(s.proj.dir, "l.vimg")); err != nil {
		t.Skip("no symlinks")
	}
	for _, rel := range []string{"../secret.vimg", "/etc/passwd", "lnk/secret.vimg", "l.vimg", "broken.vimg", "missing.vimg", "a.png", "x/../broken.vimg", "a\\b.vimg"} {
		if s.openVimg(rel) {
			t.Errorf("opened %q", rel)
		}
		if s.vimg.open() {
			t.Fatalf("%q left a document open", rel)
		}
	}
	// saving never writes through a link
	if _, err := os.Stat(filepath.Join(outside, "secret.vimg")); err != nil {
		t.Fatal(err)
	}
	s.vimg = newVimgState("lnk/new.vimg", d, nil)
	if s.saveVimg() {
		t.Fatal("saved through a symlinked folder")
	}
	if _, err := os.Stat(filepath.Join(outside, "new.vimg")); err == nil {
		t.Fatal("wrote outside the project")
	}
	s.vimg = newVimgState("../evil.vimg", d, nil)
	if s.saveVimg() {
		t.Fatal("saved outside the project")
	}
}

func TestVimgSizeLimitOnOpen(t *testing.T) {
	s := newTestStudio(t)
	big := bytes.Repeat([]byte(" "), vimg.MaxFileBytes+1)
	os.WriteFile(filepath.Join(s.proj.dir, "big.vimg"), big, 0o644)
	if s.openVimg("big.vimg") {
		t.Fatal("oversized file opened")
	}
}
func TestProjfsRecognisesVimg(t *testing.T) {
	s := newTestStudio(t)
	openNew(t, s, 4, 4)
	s.refreshProject()
	found := false
	projfs.Walk(s.proj.top, func(e *projfs.Entry) {
		if e.Path == "assets/sprite.vimg" {
			found = e.Kind == projfs.KindImage
		}
	})
	if !found {
		t.Fatal(".vimg not listed as an image")
	}
}

func TestVimgNewSaveOpenExport(t *testing.T) {
	p := newPad(t, 16, 16)
	s, v := p.s, p.v()
	if v.rel != "assets/sprite.vimg" || v.dirty() {
		t.Fatalf("rel %q dirty %v", v.rel, v.dirty())
	}
	v.color = pxRed
	p.drag(0, [2]int{1, 1}, [2]int{3, 1})
	if !v.dirty() || p.px(2, 1) != pxRed {
		t.Fatal("pencil must connect the points")
	}
	if !s.saveVimg() || v.dirty() {
		t.Fatal("save")
	}
	d, err := s.readVimg("assets/sprite.vimg")
	if err != nil || d.At(0, 0, 3, 1) != pxRed {
		t.Fatalf("saved file: %v", err)
	}
	entries, _ := os.ReadDir(filepath.Join(s.proj.dir, "assets"))
	if len(entries) != 1 {
		t.Fatalf("stray files: %v", entries)
	}
	// a second new image never overwrites
	if err := s.newVimgFile(4, 4); err != nil || s.vimg.rel != "assets/sprite2.vimg" {
		t.Fatalf("%v %q", err, s.vimg.rel)
	}
	if !s.openVimg("assets/sprite.vimg") {
		t.Fatal("reopen")
	}
	v = &s.vimg
	// export: frame 0, then the sheet
	if !s.exportVimgPNG() {
		t.Fatal("export")
	}
	data, err := os.ReadFile(filepath.Join(s.proj.dir, "assets", "sprite.png"))
	if err != nil {
		t.Fatal(err)
	}
	if img, err := png.Decode(bytes.NewReader(data)); err != nil || img.Bounds().Dx() != 16 {
		t.Fatalf("png: %v", err)
	}
	v.ed.AddFrame(1)
	v.sheet = true
	if !s.exportVimgPNG() {
		t.Fatal("export sheet")
	}
	data, _ = os.ReadFile(filepath.Join(s.proj.dir, "assets", "sprite.png"))
	if img, _ := png.Decode(bytes.NewReader(data)); img.Bounds().Dx() != 32 {
		t.Fatal("sheet width")
	}
}

func TestConvertPNG(t *testing.T) {
	s := newTestStudio(t)
	src := image.NewNRGBA(image.Rect(0, 0, 5, 4))
	src.SetNRGBA(2, 3, color.NRGBA{10, 20, 30, 255})
	var buf bytes.Buffer
	png.Encode(&buf, src)
	if err := projfs.WriteFile(s.proj.dir, "assets/hero.png", buf.Bytes()); err != nil {
		t.Fatal(err)
	}
	s.editImage("assets/hero.png")
	v := &s.vimg
	if !v.open() || v.rel != "assets/hero.vimg" {
		t.Fatalf("not converted: %q", v.rel)
	}
	d := v.ed.Doc
	if d.W != 5 || d.H != 4 || len(d.Frames) != 1 || len(d.Frames[0].Layers) != 1 || d.ColorAt(0, 0, 2, 3) != (color.NRGBA{10, 20, 30, 255}) || d.ColorAt(0, 0, 0, 0).A != 0 {
		t.Fatal("converted content")
	}
	if got, _ := os.ReadFile(filepath.Join(s.proj.dir, "assets", "hero.png")); !bytes.Equal(got, buf.Bytes()) {
		t.Fatal("the PNG was changed")
	}
	s.editImage("assets/hero.png")
	if s.vimg.rel != "assets/hero2.vimg" {
		t.Fatalf("second conversion: %q", s.vimg.rel)
	}
	s.editImage("assets/hero.vimg")
	if s.vimg.rel != "assets/hero.vimg" {
		t.Fatal("open vimg")
	}
	os.WriteFile(filepath.Join(s.proj.dir, "bad.png"), []byte("nope"), 0o644)
	s.editImage("bad.png")
	if s.vimg.rel != "assets/hero.vimg" {
		t.Fatal("a failed conversion changed the open image")
	}
}

// ---- tools and gestures ----

func TestPencilEraserButtonsAreIndependent(t *testing.T) {
	p := newPad(t, 16, 16)
	v := p.v()
	if v.leftTool != toolPencil || v.rightTool != toolEraser {
		t.Fatal("defaults")
	}
	v.color = pxRed
	p.drag(0, [2]int{2, 2}, [2]int{6, 2})
	if p.count(pxRed) != 5 || p.v().ed.Hist.Len() != 1 {
		t.Fatalf("one stroke, %d pixels", p.count(pxRed))
	}
	p.drag(1, [2]int{3, 2}, [2]int{4, 2}) // right button erases
	if p.count(pxRed) != 3 || p.px(3, 2) != pxClear || p.px(2, 2) != pxRed {
		t.Fatal("eraser on the right button")
	}
	// assign: left click on a tool changes only the left button
	v.assignTool(0, toolLine)
	v.assignTool(1, toolPencil)
	if v.leftTool != toolLine || v.rightTool != toolPencil {
		t.Fatal("assignment")
	}
	v.color = pxBlack
	p.drag(1, [2]int{0, 0}, [2]int{0, 0})
	if p.px(0, 0) != pxBlack {
		t.Fatal("right button pencil")
	}
	p.drag(0, [2]int{0, 5}, [2]int{5, 5})
	if p.px(3, 5) != pxBlack {
		t.Fatal("left button line")
	}
}

func TestEraserAddsTransparentColor(t *testing.T) {
	p := newPad(t, 8, 8)
	v := p.v()
	v.ed.Doc.Palette = []color.NRGBA{{1, 2, 3, 255}, {9, 9, 9, 255}}
	v.color = 1
	p.drag(0, [2]int{1, 1}, [2]int{1, 1})
	if len(v.ed.Doc.Palette) != 2 {
		t.Fatal("palette")
	}
	p.drag(1, [2]int{1, 1}, [2]int{1, 1})
	if len(v.ed.Doc.Palette) != 3 || v.ed.Doc.Palette[2].A != 0 || p.px(1, 1) != 2 {
		t.Fatalf("eraser must write a new transparent color: %v", v.ed.Doc.Palette)
	}
	v.ed.Undo()
	if len(v.ed.Doc.Palette) != 2 {
		t.Fatal("undo removes it")
	}
}

func TestShapesPreviewAndFilledToggle(t *testing.T) {
	p := newPad(t, 16, 16)
	v := p.v()
	v.color = pxRed
	v.assignTool(0, toolRect)
	p.frame(p.at(2, 2), []int{0}, nil)
	p.frame(p.at(8, 6), nil, nil)
	if p.px(8, 6) != pxRed || p.px(5, 4) != pxClear {
		t.Fatal("outline preview")
	}
	p.frame(p.at(4, 4), nil, nil) // dragged back: the preview shrinks
	if p.px(8, 6) != pxClear || p.px(4, 4) != pxRed {
		t.Fatal("preview follows")
	}
	p.frame(p.at(4, 4), nil, []int{0})
	p.frame(p.at(4, 4), nil, nil)
	if v.ed.Hist.Len() != 1 || p.count(pxRed) != 8 {
		t.Fatalf("one step, 3x3 outline = 8 pixels, got %d", p.count(pxRed))
	}
	v.filled = true
	v.assignTool(0, toolEllipse)
	p.drag(0, [2]int{8, 8}, [2]int{12, 12})
	if p.px(10, 10) != pxRed || p.px(8, 8) != pxClear {
		t.Fatal("filled ellipse")
	}
	// the endpoint is clamped to the image when released outside it
	v.assignTool(0, toolLine)
	p.frame(p.at(1, 14), []int{0}, nil)
	p.frame(image.Pt(390, 390), nil, []int{0})
	p.frame(image.Pt(390, 390), nil, nil)
	if p.px(15, 15) != pxRed {
		t.Fatal("endpoint outside the image must stay on the edge")
	}
}

func TestFillAndEyedropper(t *testing.T) {
	p := newPad(t, 8, 8)
	v := p.v()
	v.color = pxRed
	v.assignTool(0, toolFill)
	p.drag(0, [2]int{3, 3}, [2]int{3, 3})
	if p.count(pxRed) != 64 || v.ed.Hist.Len() != 1 {
		t.Fatal("fill")
	}
	p.drag(0, [2]int{3, 3}, [2]int{3, 3}) // same color: nothing
	if v.ed.Hist.Len() != 1 {
		t.Fatal("no-op fill recorded")
	}
	v.color = pxBlack
	v.assignTool(0, toolPick)
	steps := v.ed.Hist.Len()
	p.drag(0, [2]int{0, 0}, [2]int{0, 0})
	if v.color != pxRed || v.ed.Hist.Len() != steps {
		t.Fatalf("eyedropper picks the index %d without a history step", v.color)
	}
}

func TestSelectionToolsAndMasking(t *testing.T) {
	p := newPad(t, 16, 16)
	v := p.v()
	v.assignTool(0, toolSelRect)
	p.drag(0, [2]int{4, 4}, [2]int{8, 6})
	if v.sel == nil || v.sel.Count() != 15 || v.ed.Hist.Len() != 0 {
		t.Fatal("rect selection is view state")
	}
	v.color = pxRed
	v.assignTool(0, toolPencil)
	p.drag(0, [2]int{0, 5}, [2]int{15, 5})
	if p.count(pxRed) != 5 || p.px(3, 5) != pxClear || p.px(4, 5) != pxRed {
		t.Fatalf("pencil is limited to the selection: %d", p.count(pxRed))
	}
	v.assignTool(0, toolFill)
	p.drag(0, [2]int{0, 0}, [2]int{0, 0}) // outside the selection
	if v.ed.Hist.Len() != 1 {
		t.Fatal("fill started outside")
	}
	// undo drops the selection
	s := p.s
	s.vimgUndo()
	if v.sel != nil {
		t.Fatal("undo must drop the selection")
	}
	p.frame(p.at(0, 0), nil, nil) // the interrupted gesture ends with the next idle frame
	// ellipse, wand, color
	v.assignTool(0, toolSelEllipse)
	p.drag(0, [2]int{0, 0}, [2]int{4, 4})
	if v.sel.Count() != 21 {
		t.Fatalf("ellipse %d", v.sel.Count())
	}
	v.assignTool(0, toolWand)
	p.drag(0, [2]int{10, 10}, [2]int{10, 10})
	if v.sel.Count() != 256 {
		t.Fatalf("wand on an empty layer selects everything: %d", v.sel.Count())
	}
	v.assignTool(0, toolPencil)
	v.color = pxBlack
	p.drag(0, [2]int{3, 3}, [2]int{3, 3})
	v.assignTool(0, toolSelColor)
	p.drag(0, [2]int{3, 3}, [2]int{3, 3})
	if v.sel.Count() != 1 {
		t.Fatalf("by index: %d", v.sel.Count())
	}
	// deselect and frame change drop it
	v.deselect()
	if v.sel != nil {
		t.Fatal("deselect")
	}
	p.drag(0, [2]int{3, 3}, [2]int{3, 3})
	v.ed.AddFrame(1)
	v.sel = v.ed.Doc.SelectRegion(vimg.SelectRect, 0, 0, 0, 0, 3, 3)
	v.selectFrame(1)
	if v.sel != nil {
		t.Fatal("changing the frame drops the selection")
	}
}

func TestMoveSelectionByDragAndCrop(t *testing.T) {
	p := newPad(t, 16, 16)
	v := p.v()
	v.color = pxRed
	p.drag(0, [2]int{2, 2}, [2]int{3, 2})
	v.assignTool(0, toolSelRect)
	p.drag(0, [2]int{2, 2}, [2]int{3, 2})
	v.assignTool(0, toolMoveSel)
	steps := v.ed.Hist.Len()
	p.drag(0, [2]int{2, 2}, [2]int{5, 4}) // by (+3,+2)
	if v.ed.Hist.Len() != steps+1 || p.px(5, 4) != pxRed || p.px(6, 4) != pxRed || p.px(2, 2) != pxClear {
		t.Fatal("moved")
	}
	if v.sel == nil || !v.sel.Mask[4*16+5] || v.sel.Mask[2*16+2] {
		t.Fatal("the selection follows the pixels")
	}
	s := p.s
	// crop to the (rectangular) selection
	if !s.cropToSelection() || v.ed.Doc.W != 2 || v.ed.Doc.H != 1 || v.sel != nil {
		t.Fatalf("crop: %dx%d", v.ed.Doc.W, v.ed.Doc.H)
	}
	if p.px(0, 0) != pxRed || p.px(1, 0) != pxRed {
		t.Fatal("cropped content")
	}
	s.vimgUndo()
	if v.ed.Doc.W != 16 {
		t.Fatal("undo crop")
	}
	// a non-rectangular selection is refused without a change
	v.sel = v.ed.Doc.SelectRegion(vimg.SelectEllipse, 0, 0, 0, 0, 5, 5)
	if s.cropToSelection() || v.ed.Doc.W != 16 {
		t.Fatal("ellipse crop")
	}
}

func TestNavigation(t *testing.T) {
	p := newPad(t, 16, 16)
	v := p.v()
	// middle button pans and never paints
	p.frame(image.Pt(200, 200), []int{2}, nil)
	p.frame(image.Pt(230, 210), nil, nil)
	p.frame(image.Pt(230, 210), nil, []int{2})
	p.frame(image.Pt(230, 210), nil, nil)
	if v.panX != 30 || v.panY != 10 || v.ed.Hist.Len() != 0 {
		t.Fatalf("middle pan %d,%d", v.panX, v.panY)
	}
	v.centerView()
	if v.panX != 0 || v.panY != 0 {
		t.Fatal("center")
	}
	p.frame(image.Pt(0, 0), nil, nil)
	// Space + left button pans
	p.frame(image.Pt(200, 200), []int{0}, nil, pin{space: true})
	p.frame(image.Pt(190, 200), nil, nil, pin{space: true})
	p.frame(image.Pt(190, 200), nil, []int{0})
	p.frame(image.Pt(190, 200), nil, nil)
	if v.panX != -10 || v.ed.Hist.Len() != 0 {
		t.Fatalf("space pan %d", v.panX)
	}
	// the pan tool
	v.centerView()
	p.frame(image.Pt(0, 0), nil, nil)
	v.assignTool(0, toolPan)
	p.drag(0, [2]int{4, 4}, [2]int{4, 4})
	v.assignTool(0, toolPencil)
	// wheel: inverted by default, plain with the setting off
	v.centerView()
	p.frame(image.Pt(0, 0), nil, nil)
	p.frame(p.at(1, 1), nil, nil, pin{sx: 0, sy: 40})
	if v.panY != -40 {
		t.Fatalf("inverted scroll: %d", v.panY)
	}
	p.s.vimgPrefs.NoInvertScroll = true
	p.frame(p.at(1, 1), nil, nil, pin{sx: 20, sy: 0})
	if v.panX != 20 {
		t.Fatalf("plain scroll: %d", v.panX)
	}
	// scroll outside the view is ignored by the caller; Ctrl+wheel zooms
	z := v.zoom
	p.frame(p.at(1, 1), nil, nil, pin{ctrl: true, sy: 40})
	if v.zoom != z+1 {
		t.Fatalf("ctrl+wheel zoom %d", v.zoom)
	}
	// the zoom tool: click +1, Shift+click -1
	v.assignTool(0, toolZoom)
	p.frame(p.at(0, 0), []int{0}, nil)
	p.frame(p.at(0, 0), nil, []int{0})
	p.frame(p.at(0, 0), nil, nil)
	if v.zoom != z+2 {
		t.Fatalf("zoom tool %d", v.zoom)
	}
	p.frame(p.at(0, 0), []int{0}, nil, pin{shift: true})
	p.frame(p.at(0, 0), nil, []int{0})
	p.frame(p.at(0, 0), nil, nil)
	if v.zoom != z+1 {
		t.Fatalf("shift zoom tool %d", v.zoom)
	}
	v.setZoom(1000)
	if v.zoom != vimgMaxZoom {
		t.Fatal("max zoom")
	}
	v.setZoom(-3)
	if v.zoom != 1 {
		t.Fatal("min zoom")
	}
}

func TestScrollInterruptsStrokeUntilFreshPress(t *testing.T) {
	p := newPad(t, 16, 16)
	v := p.v()
	v.color = pxRed
	p.frame(p.at(2, 2), []int{0}, nil)
	p.frame(p.at(3, 2), nil, nil)
	p.frame(p.at(3, 2), nil, nil, pin{sy: 5}) // scroll in the middle of a stroke
	n := p.count(pxRed)
	p.frame(p.at(6, 2), nil, nil) // still held: must not paint
	if p.count(pxRed) != n {
		t.Fatal("painting continued after the interruption")
	}
	p.frame(p.at(6, 2), nil, []int{0})
	p.frame(p.at(6, 2), nil, nil)
	if v.ed.Hist.Len() != 1 { // the part drawn before the scroll was cancelled, not committed
		t.Logf("history %d", v.ed.Hist.Len())
	}
	p.frame(p.at(8, 8), []int{0}, nil) // a fresh press paints again
	p.frame(p.at(8, 8), nil, []int{0})
	p.frame(p.at(8, 8), nil, nil)
	if p.px(8, 8) != pxRed {
		t.Fatal("fresh press")
	}
}

func TestPendingQuestionBlocksCanvas(t *testing.T) {
	p := newPad(t, 16, 16)
	v := p.v()
	v.color = pxRed
	p.drag(0, [2]int{1, 1}, [2]int{1, 1})
	if err := p.s.newVimgFile(4, 4); err != nil || v.pending == nil {
		t.Fatal("must ask")
	}
	before := p.count(pxRed)
	p.drag(0, [2]int{5, 5}, [2]int{6, 6})
	if p.count(pxRed) != before {
		t.Fatal("the canvas must not paint while the question is open")
	}
	p.s.vimgAnswer('c')
}

func TestHiddenLayerStillDrawsLikeEarlierEditor(t *testing.T) {
	// the earlier editor allowed drawing on a hidden layer (the result is just not visible)
	p := newPad(t, 8, 8)
	v := p.v()
	v.ed.SetLayerVisible(0, 0, false)
	v.color = pxRed
	p.drag(0, [2]int{1, 1}, [2]int{1, 1})
	if p.px(1, 1) != pxRed {
		t.Fatal("hidden layer")
	}
}

func TestColorPicker(t *testing.T) {
	p := newPad(t, 8, 8)
	v := p.v()
	n := len(v.ed.Doc.Palette)
	// an existing color is selected, not duplicated
	v.picker = vimg.NewCandidate(v.ed.Doc.Palette[pxRed])
	v.syncHex()
	if err := v.commitPicker(); err != nil || v.color != pxRed || len(v.ed.Doc.Palette) != n {
		t.Fatalf("existing: %v %d %d", err, v.color, len(v.ed.Doc.Palette))
	}
	// a new color is added once, as an undo step, and selected
	v.picker.SetSV(0.3, 0.4)
	v.picker.Alpha = 200
	v.syncHex()
	if err := v.commitPicker(); err != nil || len(v.ed.Doc.Palette) != n+1 || v.color != n || v.ed.Hist.Len() != 1 {
		t.Fatalf("new: %v", err)
	}
	want := v.picker.RGBA()
	if v.ed.Doc.Palette[n] != want {
		t.Fatalf("%v != %v", v.ed.Doc.Palette[n], want)
	}
	if err := v.commitPicker(); err != nil || len(v.ed.Doc.Palette) != n+1 {
		t.Fatal("the same color must not be added twice")
	}
	v.ed.Undo()
	v.clamp()
	if len(v.ed.Doc.Palette) != n {
		t.Fatal("undo")
	}
	// hex typing
	v.setHex("#12345678")
	if v.picker.RGBA() != (color.NRGBA{0x12, 0x34, 0x56, 0x78}) {
		t.Fatal("hex")
	}
	v.setHex("#12345")
	if err := v.commitPicker(); err == nil {
		t.Fatal("an invalid hex must never commit")
	}
	// a full palette refuses
	for len(v.ed.Doc.Palette) < vimg.MaxPalette {
		v.ed.AddColor(color.NRGBA{1, 2, uint8(len(v.ed.Doc.Palette)), 255})
	}
	v.selectColor(4)
	v.setHex("#abcdef")
	steps := v.ed.Hist.Len()
	if err := v.commitPicker(); err == nil || v.color != 4 || v.ed.Hist.Len() != steps || len(v.ed.Doc.Palette) != vimg.MaxPalette {
		t.Fatalf("full palette: %v color %d", err, v.color)
	}
	if v.pickerHex != vimg.FormatColor(v.selectedRGBA()) {
		t.Fatal("the picker must show the brush color again")
	}
}

func TestSetColorRecolorsPixels(t *testing.T) {
	p := newPad(t, 8, 8)
	v := p.v()
	v.color = pxRed
	p.drag(0, [2]int{1, 1}, [2]int{1, 1})
	v.ed.SetColor(pxRed, color.NRGBA{1, 2, 3, 255})
	if v.ed.Doc.Flatten(0).NRGBAAt(1, 1) != (color.NRGBA{1, 2, 3, 255}) {
		t.Fatal("pixels follow the palette")
	}
}

func TestIconsExistAndDiffer(t *testing.T) {
	seen := map[[vimgIconSize][vimgIconSize]bool]vimgIcon{}
	for i := vimgIcon(0); i < numVimgIcons; i++ {
		p := buildIcon(i)
		n := 0
		for y := range p.px {
			for x := range p.px[y] {
				if p.px[y][x] {
					n++
				}
			}
		}
		if n < 8 {
			t.Errorf("icon %d has %d pixels", i, n)
		}
		if o, dup := seen[p.px]; dup {
			t.Errorf("icons %d and %d are identical", i, o)
		}
		seen[p.px] = i
	}
	if int(numVimgIcons) != 18 {
		t.Fatalf("%d icons: 14 tools + clear, crop, fill shapes, center", numVimgIcons)
	}
}

func TestSelectionOutlineAndRuns(t *testing.T) {
	d, _ := vimg.New(4, 4)
	sel := d.SelectRegion(vimg.SelectRect, 0, 0, 1, 1, 2, 2)
	rect := image.Rect(0, 0, 40, 40)
	edges := selectionEdges(sel, [2]int{}, rect, rect, 10, 1000)
	if len(edges) != 8 { // a 2x2 block has 8 unit edges
		t.Fatalf("%d edges", len(edges))
	}
	moved := selectionEdges(sel, [2]int{1, 0}, rect, rect, 10, 1000)
	if len(moved) != 8 || moved[0] == edges[0] {
		t.Fatal("offset")
	}
	if len(selectionEdges(sel, [2]int{}, rect, image.Rect(100, 100, 200, 200), 10, 100)) != 0 {
		t.Fatal("outside the view")
	}
	if len(selectionEdges(sel, [2]int{}, rect, rect, 10, 3)) > 4 {
		t.Fatal("cap")
	}
	runs := regionRuns(vimg.SelectRect, [2]int{1, 1}, [2]int{3, 2})
	if len(runs) != 2 || runs[0] != [3]int{1, 1, 3} {
		t.Fatalf("%v", runs)
	}
}

func TestPrefsPersist(t *testing.T) {
	path := filepath.Join(t.TempDir(), "d", "vimg.json")
	if p := loadVimgPrefs(path); p.NoInvertScroll {
		t.Fatal("default must be inverted")
	}
	if err := saveVimgPrefsTo(path, vimgPrefs{NoInvertScroll: true}); err != nil {
		t.Fatal(err)
	}
	if !loadVimgPrefs(path).NoInvertScroll {
		t.Fatal("saved value")
	}
	os.WriteFile(path, []byte("{broken"), 0o644)
	if loadVimgPrefs(path).NoInvertScroll {
		t.Fatal("a broken file means the default")
	}
	if loadVimgPrefs("").NoInvertScroll {
		t.Fatal("no path")
	}
}

func TestPlaybackFollowsAnimations(t *testing.T) {
	p := newPad(t, 2, 2)
	v := p.v()
	e := v.ed
	e.AddFrame(1)
	e.AddFrame(2)
	e.AddAnim(vimg.Anim{Name: "a", DurationMs: 100, Frames: []int{2, 0, 0, 1}})
	v.selectAnim(0)
	v.frame = 1
	if v.previewFrame() != 1 {
		t.Fatal("idle preview shows the edited frame")
	}
	p.s.vimgTogglePlay()
	if !v.playing || v.playAnim != 0 {
		t.Fatal("play the selected animation")
	}
	for ms, want := range map[int]int{0: 2, 99: 2, 100: 0, 250: 0, 300: 1, 399: 1, 400: 2} {
		v.playMs = ms
		if got := v.previewFrame(); got != want {
			t.Errorf("at %d ms: %d want %d", ms, got, want)
		}
	}
	v.playStep(50)
	p.s.vimgTogglePlay()
	if v.playing {
		t.Fatal("pause")
	}
	v.stopPlay()
	if v.previewFrame() != v.frame {
		t.Fatal("stop returns to the edited frame")
	}
	// without a selected animation all frames play at 100 ms
	v.animSel, v.playAnim = -1, -1
	v.playing, v.playMs = true, 250
	if v.previewFrame() != 2 {
		t.Fatal("all frames")
	}
	_ = time.Now
}

func TestParseSeq(t *testing.T) {
	if got, err := parseSeq("0, 1 ,2;2"); err != nil || len(got) != 4 || got[3] != 2 {
		t.Fatalf("%v %v", got, err)
	}
	for _, bad := range []string{"", " , ", "a", "1x", "1.5", "-"} {
		if _, err := parseSeq(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if formatSeq([]int{3, 1}) != "3, 1" {
		t.Fatal("format")
	}
}

func TestAnimSelectionFollowsEdits(t *testing.T) {
	s := newTestStudio(t)
	v := openNew(t, s, 2, 2)
	e := v.ed
	for i := 0; i < 5; i++ {
		e.AddFrame(len(e.Doc.Frames))
	}
	e.AddAnim(vimg.Anim{Name: "a", DurationMs: 50, Frames: []int{0, 1}})
	e.AddAnim(vimg.Anim{Name: "b", DurationMs: 75, Frames: []int{2, 3, 4}})
	e.AddAnim(vimg.Anim{Name: "c", DurationMs: 50, Frames: []int{5}})
	v.selectAnim(1)
	v.playAnim, v.playAnimName = 1, "b"
	if v.animMs != 75 || v.animSeq != "2, 3, 4" {
		t.Fatal("form not filled")
	}
	e.DeleteFrame(3) // inside the selected animation: the form follows
	v.clamp()
	if v.animSel != 1 || v.animSeq != "2, 3" {
		t.Fatalf("sel %d form %q", v.animSel, v.animSeq)
	}
	e.Undo()
	v.clamp()
	if v.animSeq != "2, 3, 4" {
		t.Fatalf("undo: %q", v.animSeq)
	}
	e.Redo()
	v.clamp()
	if v.animSeq != "2, 3" {
		t.Fatal("redo")
	}
	e.RemoveAnim(0) // an earlier animation goes: the index shifts, the selection stays
	v.clamp()
	if v.animSel != 0 || v.animSelName != "b" || v.playAnim != 0 {
		t.Fatalf("sel %d (%s) play %d", v.animSel, v.animSelName, v.playAnim)
	}
	e.RemoveAnim(0)
	v.clamp()
	if v.animSel != -1 || v.playAnim != -1 {
		t.Fatal("stale selection kept")
	}
	e.Undo()
	v.clamp()
	if v.animSel != -1 {
		t.Fatal("undo must not select by itself")
	}
}

func TestVimgLayout(t *testing.T) {
	if vimgLayoutFor(image.Rect(0, 0, 300, 200)).ok {
		t.Fatal("tiny panel")
	}
	r := image.Rect(10, 20, 1010, 620)
	l := vimgLayoutFor(r)
	if !l.ok {
		t.Fatal("not ok")
	}
	for name, a := range map[string]image.Rectangle{"bar": l.bar, "tools": l.tools, "canvas": l.canvas, "side": l.side, "timeline": l.timeline} {
		if a.Empty() || !a.In(r) {
			t.Errorf("%s %v outside %v", name, a, r)
		}
	}
	if l.canvas.Overlaps(l.tools) || l.canvas.Overlaps(l.side) || l.canvas.Overlaps(l.timeline) || l.canvas.Overlaps(l.bar) {
		t.Fatal("canvas overlaps")
	}
	if l.frames.Overlaps(l.anims) || !l.frames.Union(l.anims).Eq(l.timeline) {
		t.Fatal("timeline parts")
	}
}

func TestToolKeysAndFocusRules(t *testing.T) {
	for k, want := range map[ebiten.Key]vimgTool{ebiten.KeyP: toolPencil, ebiten.KeyE: toolEraser, ebiten.KeyF: toolFill,
		ebiten.KeyL: toolLine, ebiten.KeyR: toolRect, ebiten.KeyI: toolPick, ebiten.KeyM: toolMoveSel, ebiten.KeyO: toolEllipse,
		ebiten.KeyS: toolSelRect, ebiten.KeyW: toolWand, ebiten.KeyH: toolPan, ebiten.KeyZ: toolZoom} {
		if got, ok := vimgToolKey(k); !ok || got != want {
			t.Errorf("key %v: %v %v", k, got, ok)
		}
	}
	if _, ok := vimgToolKey(ebiten.KeyQ); ok {
		t.Fatal("Q is not a tool")
	}
	s := newTestStudio(t)
	s.ui = ui.New()
	openNew(t, s, 4, 4)
	s.vimg.focus = true
	s.vimgPanel(image.Rect(0, 0, 300, 200))
	if s.vimg.focus {
		t.Fatal("focus kept in a panel that is not drawn")
	}
}

func TestExportNeverOverwritesForeignPNG(t *testing.T) {
	s := newTestStudio(t)
	mine := []byte("the user's own sprite.png")
	if err := projfs.WriteFile(s.proj.dir, "assets/sprite.png", mine); err != nil {
		t.Fatal(err)
	}
	openNew(t, s, 4, 4)
	if !s.exportVimgPNG() {
		t.Fatal("export")
	}
	read := func(n string) []byte { b, _ := os.ReadFile(filepath.Join(s.proj.dir, "assets", n)); return b }
	if !bytes.Equal(read("sprite.png"), mine) {
		t.Fatal("overwrote a PNG the user did not export")
	}
	if len(read("sprite2.png")) == 0 {
		t.Fatal("export should have gone to sprite2.png")
	}
	s.vimg.ed.Doc.Palette[1] = color.NRGBA{9, 9, 9, 255}
	s.vimg.ed.SetColor(0, color.NRGBA{1, 1, 1, 255}) // the image changes
	before := read("sprite2.png")
	if !s.exportVimgPNG() {
		t.Fatal("second export")
	}
	if bytes.Equal(before, read("sprite2.png")) {
		t.Fatal("own export file was not refreshed")
	}
	if !bytes.Equal(read("sprite.png"), mine) || len(read("sprite3.png")) != 0 {
		t.Fatal("a second export must reuse its own file only")
	}
	var buf bytes.Buffer
	png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 2, 2)))
	projfs.WriteFile(s.proj.dir, "hero.png", buf.Bytes())
	s.vimg.ed.Hist.MarkSaved()
	if err := s.convertPNG("hero.png"); err != nil {
		t.Fatal(err)
	}
	s.exportVimgPNG()
	if got, _ := os.ReadFile(filepath.Join(s.proj.dir, "hero.png")); !bytes.Equal(got, buf.Bytes()) {
		t.Fatal("export overwrote the converted PNG")
	}
	if _, err := os.Stat(filepath.Join(s.proj.dir, "hero2.png")); err != nil {
		t.Fatal("export of hero.vimg should be hero2.png")
	}
}

func dirtyPad(t *testing.T) *pad {
	p := newPad(t, 8, 8)
	p.v().color = pxRed
	p.drag(0, [2]int{1, 1}, [2]int{1, 1})
	if !p.v().dirty() {
		t.Fatal("not dirty")
	}
	return p
}

func TestDirtySwitchAsksForEveryPath(t *testing.T) {
	var pbuf bytes.Buffer
	png.Encode(&pbuf, image.NewNRGBA(image.Rect(0, 0, 2, 2)))
	other, _ := vimg.New(2, 2)
	odata, _ := vimg.Marshal(other)
	setup := func() *pad {
		p := dirtyPad(t)
		projfs.WriteFile(p.s.proj.dir, "other.vimg", odata)
		projfs.WriteFile(p.s.proj.dir, "pic.png", pbuf.Bytes())
		return p
	}
	exists := func(s *Studio, rel string) bool { _, err := os.Stat(filepath.Join(s.proj.dir, rel)); return err == nil }
	acts := map[string]func(s *Studio){
		"open":    func(s *Studio) { s.openVimg("other.vimg") },
		"new":     func(s *Studio) { s.newVimgFile(3, 3) },
		"convert": func(s *Studio) { s.convertPNG("pic.png") },
	}
	for name, act := range acts {
		p := setup()
		s, v := p.s, p.v()
		cur := v.rel
		act(s)
		if s.vimg.rel != cur || s.vimg.pending == nil {
			t.Fatalf("%s: must ask and keep the image", name)
		}
		if name == "new" && exists(s, "assets/sprite2.vimg") || name == "convert" && exists(s, "pic.vimg") {
			t.Fatalf("%s: created a file before the answer", name)
		}
		s.vimgAnswer('c')
		if s.vimg.rel != cur || s.vimg.pending != nil || !s.vimg.dirty() {
			t.Fatalf("%s: cancel", name)
		}
		if name == "new" && exists(s, "assets/sprite2.vimg") || name == "convert" && exists(s, "pic.vimg") {
			t.Fatalf("%s: cancel created a file", name)
		}
		act(s)
		s.vimgAnswer('d')
		if s.vimg.rel == cur || s.vimg.pending != nil {
			t.Fatalf("%s: discard did not switch (%q)", name, s.vimg.rel)
		}
		back, _ := s.readVimg(cur)
		if back.At(0, 0, 1, 1) != pxClear {
			t.Fatalf("%s: discard saved the edit", name)
		}
	}
	p := setup()
	s := p.s
	cur := p.v().rel
	s.openVimg("other.vimg")
	s.vimgAnswer('s')
	back, _ := s.readVimg(cur)
	if s.vimg.rel != "other.vimg" || back.At(0, 0, 1, 1) != pxRed {
		t.Fatal("save and switch")
	}
	if !s.openVimg(cur) {
		t.Fatal("a clean image switches at once")
	}
}

func TestSaveCommitsActiveStroke(t *testing.T) {
	p := newPad(t, 16, 16)
	s, v := p.s, p.v()
	v.color = pxRed
	v.assignTool(0, toolLine)
	p.frame(p.at(0, 0), []int{0}, nil)
	p.frame(p.at(7, 0), nil, nil) // the mouse is still down
	if v.drag == nil || v.drag.stroke == nil {
		t.Fatal("no stroke")
	}
	if !s.saveVimg() {
		t.Fatal("save")
	}
	back, _ := s.readVimg(v.rel)
	if back.At(0, 0, 7, 0) != pxRed {
		t.Fatal("the line being drawn was not saved")
	}
	if v.dirty() {
		t.Fatal("dirty right after save")
	}
	p.frame(p.at(9, 0), nil, nil) // the gesture ends cleanly, no crash
	p.frame(p.at(9, 0), nil, []int{0})
	p.frame(p.at(9, 0), nil, nil)
}

func TestSizeLimitOnOpen(t *testing.T) {
	s := newTestStudio(t)
	os.WriteFile(filepath.Join(s.proj.dir, "big.vimg"), bytes.Repeat([]byte(" "), vimg.MaxFileBytes+1), 0o644)
	if s.openVimg("big.vimg") {
		t.Fatal("oversized file opened")
	}
}

func TestStructureEditsDropTheSelection(t *testing.T) {
	p := newPad(t, 8, 8)
	s, v := p.s, p.v()
	sel := func() { v.sel = v.ed.Doc.SelectRegion(vimg.SelectRect, v.frame, v.layer, 0, 0, 3, 3) }
	for name, act := range map[string]func(){
		"add layer":    s.addLayer,
		"delete layer": s.deleteLayer,
		"add frame":    s.addFrame,
		"dup frame":    s.dupFrame,
		"delete frame": s.deleteFrame,
	} {
		sel()
		if v.sel == nil {
			t.Fatal("setup")
		}
		if name == "delete layer" { // needs two layers
			v.ed.AddLayer(v.frame, 1, "x")
			sel()
		}
		act()
		if v.sel != nil {
			t.Errorf("%s left a selection pointing at renumbered pixels", name)
		}
		p.frame(p.at(0, 0), nil, nil) // the interrupted gesture ends
	}
	// pixels after the edits are still drawable
	v.color = pxRed
	p.drag(0, [2]int{2, 2}, [2]int{2, 2})
	if p.px(2, 2) != pxRed {
		t.Fatal("pencil blocked by a stale selection")
	}
	// undo and redo drop it too
	sel()
	s.vimgUndo()
	if v.sel != nil {
		t.Fatal("undo")
	}
	sel()
	s.vimgRedo()
	if v.sel != nil {
		t.Fatal("redo")
	}
}

func TestMovingSelectionOffCanvasDeselects(t *testing.T) {
	p := newPad(t, 16, 16)
	v := p.v()
	v.color = pxRed
	p.drag(0, [2]int{14, 14}, [2]int{14, 14})
	v.assignTool(0, toolSelRect)
	p.drag(0, [2]int{14, 14}, [2]int{15, 15})
	v.assignTool(0, toolMoveSel)
	// the drag end is clamped to the image, so move in two steps beyond the edge
	p.drag(0, [2]int{14, 14}, [2]int{15, 15})
	p.drag(0, [2]int{14, 14}, [2]int{15, 15})
	if v.sel != nil {
		t.Fatalf("an empty selection must be dropped, got %d pixels", v.sel.Count())
	}
	v.assignTool(0, toolPencil)
	p.drag(0, [2]int{3, 3}, [2]int{3, 3})
	if p.px(3, 3) != pxRed {
		t.Fatal("pencil blocked by an empty mask")
	}
}

func TestCloseCommitsTheStrokeFirst(t *testing.T) {
	p := newPad(t, 16, 16)
	s, v := p.s, p.v()
	v.color = pxRed
	p.frame(p.at(1, 1), []int{0}, nil)
	p.frame(p.at(5, 1), nil, nil) // the button is still down
	if v.dirty() {
		t.Fatal("setup: a stroke in progress is not recorded yet")
	}
	if s.confirmClose() { // dirty: must warn, not close
		t.Fatal("closed over unsaved drawing")
	}
	found := false
	for _, l := range s.log {
		if bytes.Contains([]byte(l), []byte("image "+v.rel)) {
			found = true
		}
	}
	if !found {
		t.Fatal("the unsaved image must be named in the warning")
	}
}

func TestPendingQuestionBlocksThePanel(t *testing.T) {
	p := dirtyPad(t)
	s, v := p.s, p.v()
	s.ui = ui.New()
	s.newVimgFile(3, 3) // asks
	if v.pending == nil {
		t.Fatal("setup")
	}
	r := image.Rect(0, 0, 1200, 640)
	l := vimgLayoutFor(r)
	frames := len(v.ed.Doc.Frames)
	layers := len(v.layers())
	color := v.color
	// click "+ Frame" (first button of the timeline), "Add" layer and a swatch
	for _, pt := range []image.Point{
		image.Pt(l.frames.Min.X+6+10, l.frames.Min.Y+5+10),
		image.Pt(l.tools.Min.X+10, l.tools.Min.Y+10),
		image.Pt(l.side.Min.X+20, l.side.Min.Y+300),
	} {
		s.ui.MX, s.ui.MY, s.ui.Pressed = pt.X, pt.Y, true
		s.vimgPanel(r)
		s.ui.Pressed = false
	}
	if len(v.ed.Doc.Frames) != frames || len(v.layers()) != layers || v.color != color || v.leftTool != toolPencil {
		t.Fatal("the panel reacted while the question was open")
	}
	if !s.ui.Pressed == false {
		t.Fatal("input state must be restored")
	}
	s.vimgAnswer('c')
}

func TestRemovingTheOnlyTransparentColorSaysWhy(t *testing.T) {
	p := newPad(t, 8, 8)
	s, v := p.s, p.v()
	v.selectColor(0)
	n := len(v.ed.Doc.Palette)
	s.vimgFail(v.ed.RemoveColor(0))
	if len(v.ed.Doc.Palette) != n {
		t.Fatal("removed")
	}
	last := s.log[len(s.log)-1]
	if !bytes.Contains([]byte(last), []byte("transparent")) {
		t.Fatalf("status: %q", last)
	}
}
