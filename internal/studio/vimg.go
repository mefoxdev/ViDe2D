package studio

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"time"

	"github.com/vide2d/vide-studio/internal/vimg"
)

// This file is the state and the logic of the Vimg panel that does not draw
// anything: tools, gestures, selection, color picker, view and playback. It
// is driven by vimg_ui.go (widgets, drawing) and tested without a window.

const vimgMaxZoom = 64

// The 14 tools of the earlier editor. Each mouse button has its own tool.
type vimgTool int

const (
	toolPencil vimgTool = iota
	toolEraser
	toolFill
	toolPick // eyedropper
	toolLine
	toolRect
	toolEllipse
	toolSelRect
	toolSelEllipse
	toolWand
	toolSelColor
	toolMoveSel
	toolPan
	toolZoom
	numVimgTools
)

var vimgToolNames = [numVimgTools]string{
	"Pencil", "Eraser", "Fill", "Eyedropper", "Line", "Rectangle", "Ellipse",
	"Select: rectangle", "Select: ellipse", "Magic wand", "Select: by color index",
	"Move selection", "Pan", "Zoom",
}

var vimgToolHints = [numVimgTools]string{
	"Draw by dragging on the selected layer.",
	"Writes the transparent color (added to the palette if missing).",
	"Connected area of one color index, 4 neighbors.",
	"Picks the color of the pixel on the selected layer.",
	"Drag from the start to the end of the line.",
	"Drag a rectangle; Fill shapes switches outline / filled.",
	"Drag an ellipse; Fill shapes switches outline / filled.",
	"Selection of this frame and layer replaces the previous one.",
	"Selection of this frame and layer replaces the previous one.",
	"Selects the connected area of one color index.",
	"All pixels of one color index on the layer, connected or not.",
	"Drag the selection; it is clipped by the image edges.",
	"Drag the canvas. Also: middle button, or Space + left button.",
	"Click: +1; Shift + click: -1.",
}

func (t vimgTool) isShape() bool { return t == toolLine || t == toolRect || t == toolEllipse }
func (t vimgTool) isSelect() bool {
	return t == toolSelRect || t == toolSelEllipse
}

// vimgPrefs are the settings shared by all images and kept between sessions.
type vimgPrefs struct {
	// NoInvertScroll turns off the default: the wheel/touchpad pans by the
	// negative scroll delta. (A negative flag so that the zero value is the
	// default.)
	NoInvertScroll bool `json:"no_invert_scroll"`
}

type vimgGesture int

const (
	gestIdle vimgGesture = iota
	gestPaint
	gestPan
	// gestBlocked: something interrupted a drag (scroll, a dialog, undo...):
	// the pointer must be released and pressed again before it paints.
	gestBlocked
)

// vimgDrag is the tool gesture in progress.
type vimgDrag struct {
	button     int // 0 left, 1 right
	tool       vimgTool
	start, end [2]int
	last       [2]int
	hasLast    bool
	stroke     *vimg.Stroke
	erase      int // palette index the eraser writes
}

// vimgState is the state of the Vimg panel: one open document at a time.
type vimgState struct {
	rel string // open document, project-relative; "" if none
	ed  *vimg.Editor

	frame, layer int
	color        int // current palette index, for both buttons
	picker       vimg.ColorCandidate
	pickerHex    string
	pickerDrag   int // 0 none, 1 SV square, 2 hue bar, 3 alpha slider
	hexFocus     bool

	leftTool, rightTool vimgTool
	filled              bool
	sel                 *vimg.Selection

	zoom         int
	panX, panY   int // canvas center relative to the view center
	gesture      vimgGesture
	gestButton   int // 0 left, 1 right, 2 middle (for pans)
	drag         *vimgDrag
	grid, onion  bool
	sheet        bool // "Export PNG" writes the sheet of all frames, not frame 0
	focus        bool
	sideScroll   int
	toolScroll   int
	frameScroll  int
	animScroll   int
	frameCounter int
	lastCursor   image.Point
	tip          string // hint of the widget under the pointer, shown in the status line

	// animations and the preview player
	animSel      int    // selected animation, -1 none (kept in step with animSelName)
	animSelName  string // the index moves when others change, the name does not
	animSeen     vimg.Anim
	animName     string
	animMs       int
	animSeq      string // the sequence as text: "0, 1, 0"
	animFormFor  int
	playing      bool
	playMs       int
	playAnim     int // animation index, -1 = all frames at 100 ms
	playAnimName string
	lastPlay     time.Time

	newW, newH string

	pending *vimgPending // a switch waiting for Save / Discard / Cancel
	force   bool         // set while a confirmed switch runs: do not ask again

	tex vimgTextures
}

// vimgPending is an action (open another image, create one, convert a PNG)
// that would replace an image with unsaved changes. The panel asks the user.
type vimgPending struct {
	what string
	run  func()
}

func (v *vimgState) open() bool { return v.ed != nil }

func (v *vimgState) dirty() bool { return v.ed != nil && v.ed.Hist.Dirty() }

// newVimgState starts the panel state for a document. old (may be the empty
// state) hands over the options that stay between images.
func newVimgState(rel string, d *vimg.Doc, old *vimgState) vimgState {
	v := vimgState{rel: rel, ed: vimg.NewEditor(d), zoom: 8, color: 1,
		leftTool: toolPencil, rightTool: toolEraser, grid: true,
		animSel: -1, playAnim: -1, animFormFor: -2, newW: "32", newH: "32", animMs: 100}
	if old != nil && old.open() {
		v.leftTool, v.rightTool, v.filled = old.leftTool, old.rightTool, old.filled
		v.grid, v.onion, v.sheet = old.grid, old.onion, old.sheet
	} else if old != nil {
		v.sheet = old.sheet
	}
	v.ed.Hist.MarkSaved()
	if old != nil {
		v.tex = old.tex.shared()
		old.tex.freeDoc()
	}
	if v.color >= len(d.Palette) {
		v.color = 0
	}
	v.selectColor(v.color)
	return v
}

// clamp keeps the selections valid after structural edits and undo.
func (v *vimgState) clamp() {
	if v.ed == nil {
		return
	}
	d := v.ed.Doc
	v.frame = min(max(v.frame, 0), len(d.Frames)-1)
	v.layer = min(max(v.layer, 0), len(d.Frames[v.frame].Layers)-1)
	if v.color >= len(d.Palette) {
		v.selectColor(0)
	}
	if v.sel != nil && !v.sel.Matches(d, v.frame, v.layer) {
		v.sel = nil
		v.cancelDrag()
	}
	v.syncAnim()
}

func animIndex(d *vimg.Doc, name string) int {
	for i, a := range d.Anims {
		if a.Name == name {
			return i
		}
	}
	return -1
}

// syncAnim re-finds the selected and the playing animation by name after any
// edit (frame delete, undo, redo, ...) and refills the form when the selected
// animation was changed behind its back.
func (v *vimgState) syncAnim() {
	d := v.ed.Doc
	if v.animSel >= 0 {
		i := animIndex(d, v.animSelName)
		if i < 0 {
			v.animSel = -1
		} else {
			v.animSel = i
			if a := d.Anims[i]; !animEqual(a, v.animSeen) {
				v.fillForm(a)
			}
		}
	}
	if v.playAnim >= 0 {
		if i := animIndex(d, v.playAnimName); i < 0 {
			v.playAnim = -1
			v.stopPlay()
		} else {
			v.playAnim = i
		}
	}
}

func animEqual(a, b vimg.Anim) bool {
	if a.Name != b.Name || a.DurationMs != b.DurationMs || len(a.Frames) != len(b.Frames) {
		return false
	}
	for i := range a.Frames {
		if a.Frames[i] != b.Frames[i] {
			return false
		}
	}
	return true
}

// selectAnim selects animation i and fills the form from it.
func (v *vimgState) selectAnim(i int) {
	a := v.ed.Doc.Anims[i]
	v.animSel, v.animSelName = i, a.Name
	v.fillForm(a)
}

func (v *vimgState) fillForm(a vimg.Anim) {
	v.animName, v.animMs, v.animSeq = a.Name, a.DurationMs, formatSeq(a.Frames)
	v.animSeen = vimg.Anim{Name: a.Name, DurationMs: a.DurationMs, Frames: append([]int(nil), a.Frames...)}
	v.animFormFor = 0
}

func formatSeq(fs []int) string {
	parts := make([]string, len(fs))
	for i, f := range fs {
		parts[i] = fmt.Sprint(f)
	}
	return strings.Join(parts, ", ")
}

// parseSeq reads "0, 1 ,2" (commas and/or spaces) into frame indices.
func parseSeq(s string) ([]int, error) {
	var out []int
	for _, f := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' || r == ';' }) {
		var n int
		if _, err := fmt.Sscanf(f, "%d", &n); err != nil || fmt.Sprint(n) != f {
			return nil, fmt.Errorf("%q is not a frame number", f)
		}
		out = append(out, n)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("the sequence needs at least one frame")
	}
	return out, nil
}

// ---- layers and frames (selection state) ----

// layers returns the layer set of the current frame.
func (v *vimgState) layers() []*vimg.Layer { return v.ed.Doc.Frames[v.frame].Layers }

func (v *vimgState) selectLayer(i int) {
	if i != v.layer {
		v.cancelDrag()
		v.layer = i
		v.clamp()
	}
}

func (v *vimgState) selectFrame(i int) {
	i = min(max(i, 0), len(v.ed.Doc.Frames)-1)
	if i != v.frame {
		v.cancelDrag()
		v.frame, v.layer = i, 0 // each frame has its own layers: start at the bottom
		v.clamp()
	}
}

// ---- structure edits ----
//
// Adding or removing a layer or a frame renumbers what a selection points at,
// so these drop the selection first (as the earlier editor did). Undo and redo
// drop it too (vimgUndo, vimgRedo). Flip, Rot, Clear and Remove color act on
// the whole layer and ignore the selection; only the drawing tools, fill and
// moving honor it.

func (s *Studio) addLayer() {
	v := &s.vimg
	v.deselect()
	at := v.layer + 1
	if err := v.ed.AddLayer(v.frame, at, fmt.Sprintf("Layer %d", len(v.layers())+1)); err != nil {
		s.vimgFail(err)
		return
	}
	v.selectLayer(at)
}

func (s *Studio) deleteLayer() {
	v := &s.vimg
	v.deselect()
	s.vimgFail(v.ed.DeleteLayer(v.frame, v.layer))
	v.clamp()
}

func (s *Studio) addFrame() {
	v := &s.vimg
	v.deselect()
	if err := v.ed.AddFrame(v.frame + 1); err != nil {
		s.vimgFail(err)
		return
	}
	v.selectFrame(v.frame + 1)
}

func (s *Studio) dupFrame() {
	v := &s.vimg
	v.deselect()
	if err := v.ed.DuplicateFrame(v.frame); err != nil {
		s.vimgFail(err)
		return
	}
	v.selectFrame(v.frame + 1)
}

func (s *Studio) deleteFrame() {
	v := &s.vimg
	v.deselect()
	s.vimgFail(v.ed.DeleteFrame(v.frame))
	v.stopPlay()
	v.clamp()
}

// ---- color ----

func (v *vimgState) selectedRGBA() color.NRGBA { return v.ed.Doc.Palette[v.color] }

// selectColor makes palette entry i the current color and resets the picker
// to it.
func (v *vimgState) selectColor(i int) {
	v.cancelDrag()
	v.color = i
	v.cancelPicker()
}

func (v *vimgState) cancelPicker() {
	v.picker = vimg.NewCandidate(v.selectedRGBA())
	v.pickerHex = vimg.FormatColor(v.selectedRGBA())
	v.pickerDrag = 0
}

func (v *vimgState) syncHex() { v.pickerHex = vimg.FormatColor(v.picker.RGBA()) }

// chooseCandidate makes c the current color: an existing palette entry is
// selected, otherwise c is appended to the palette (an undo step) and
// selected. A full palette refuses with an error and keeps the old color.
func (v *vimgState) chooseCandidate(c color.NRGBA) (bool, error) {
	if i := v.ed.Doc.FindColor(c); i >= 0 {
		v.selectColor(i)
		return true, nil
	}
	i, err := v.ed.AddColor(c)
	if err != nil {
		v.cancelPicker()
		return false, fmt.Errorf("The palette is full (256 colors): the new color was not added. Pick an existing swatch.")
	}
	v.cancelDrag()
	v.color = i
	v.picker = vimg.NewCandidate(c)
	v.syncHex()
	return true, nil
}

// commitPicker applies the picker's hex text: called when a drag on the
// square, hue bar or alpha slider is released and when the hex field is
// confirmed. The hue is kept through gray and black.
func (v *vimgState) commitPicker() error {
	c, err := vimg.ParseColor(strings.TrimSpace(v.pickerHex))
	if err != nil {
		return err
	}
	cand := v.picker
	ok, err := v.chooseCandidate(c)
	if ok {
		v.picker = cand
		v.syncHex()
	}
	return err
}

// setHex takes a typed hex value: the picker follows it when it is valid.
func (v *vimgState) setHex(text string) {
	v.pickerHex = text
	if c, err := vimg.ParseColor(strings.TrimSpace(text)); err == nil {
		v.picker = vimg.NewCandidate(c)
	}
}

// ---- view ----

// canvasRect is the screen rectangle of the image inside a view.
func (v *vimgState) canvasRect(view image.Rectangle) image.Rectangle {
	d := v.ed.Doc
	w, h := d.W*v.zoom, d.H*v.zoom
	cx, cy := (view.Min.X+view.Max.X)/2+v.panX, (view.Min.Y+view.Max.Y)/2+v.panY
	x0, y0 := cx-w/2, cy-h/2
	return image.Rect(x0, y0, x0+w, y0+h)
}

// pixelAt maps a screen point to a pixel; ok is false outside the image.
func (v *vimgState) pixelAt(rect image.Rectangle, p image.Point) (x, y int, ok bool) {
	d := v.ed.Doc
	if !p.In(rect) {
		return 0, 0, false
	}
	return min((p.X-rect.Min.X)/v.zoom, d.W-1), min((p.Y-rect.Min.Y)/v.zoom, d.H-1), true
}

// clampedPixel maps a point to the nearest pixel of the visible part of the
// image (a shape endpoint dragged outside stays on the edge).
func (v *vimgState) clampedPixel(rect, view image.Rectangle, p image.Point) (x, y int, ok bool) {
	vis := rect.Intersect(view)
	if vis.Empty() {
		return 0, 0, false
	}
	p.X = min(max(p.X, vis.Min.X), vis.Max.X-1)
	p.Y = min(max(p.Y, vis.Min.Y), vis.Max.Y-1)
	return v.pixelAt(rect, p)
}

func (v *vimgState) setZoom(z int) {
	z = min(max(z, 1), vimgMaxZoom)
	if z != v.zoom {
		v.cancelDrag()
		v.zoom = z
	}
}

// centerView puts the image back in the middle of the view.
func (v *vimgState) centerView() {
	v.cancelDrag()
	v.panX, v.panY = 0, 0
	v.gesture = gestBlocked
}

// fitZoom picks the largest integer zoom at which the image fits the view.
func (v *vimgState) fitZoom(view image.Rectangle) {
	d := v.ed.Doc
	z := min((view.Dx()-16)/d.W, (view.Dy()-16)/d.H)
	v.zoom = min(max(z, 1), vimgMaxZoom)
	v.panX, v.panY = 0, 0
}

// ---- canvas gestures ----

// vimgPointer is the input of one frame for the canvas.
type vimgPointer struct {
	Pos      image.Point
	InView   bool    // the pointer is inside the canvas view
	Down     [3]bool // left, right, middle
	Pressed  [3]bool // went down this frame
	Released [3]bool // went up this frame
	Delta    image.Point
	Space    bool // Space held, no text field focused
	Shift    bool
	Ctrl     bool
	ScrollX  float64
	ScrollY  float64
}

func (v *vimgState) tool(button int) vimgTool {
	if button == 0 {
		return v.leftTool
	}
	return v.rightTool
}

func (v *vimgState) assignTool(button int, t vimgTool) {
	v.cancelDrag()
	if button == 0 {
		v.leftTool = t
	} else {
		v.rightTool = t
	}
}

// cancelDrag abandons the tool gesture in progress, undoing its preview, and
// requires a fresh press before painting again.
func (v *vimgState) cancelDrag() {
	if v.drag != nil && v.drag.stroke != nil {
		v.drag.stroke.Cancel()
	}
	v.drag = nil
	if v.gesture == gestPaint {
		v.gesture = gestBlocked
	}
}

// finishDrag commits an open stroke without ending the gesture.
func (v *vimgState) finishStroke() {
	if v.drag != nil && v.drag.stroke != nil {
		v.drag.stroke.Commit()
		v.drag.stroke = nil
	}
}

// canvasStep processes one frame of pointer input over a view. blocked is
// true while a question is open: nothing may be painted or navigated.
func (s *Studio) canvasStep(view image.Rectangle, in vimgPointer, blocked bool) {
	v := &s.vimg
	if !v.open() {
		return
	}
	v.clamp()
	if blocked {
		v.cancelDrag()
		v.gesture = gestBlocked
	} else {
		if in.InView && (in.ScrollX != 0 || in.ScrollY != 0) {
			if in.Ctrl {
				v.setZoom(v.zoom + sign(in.ScrollY))
			} else {
				k := 1.0
				if !s.vimgPrefs.NoInvertScroll {
					k = -1
				}
				v.panX += int(k * in.ScrollX)
				v.panY += int(k * in.ScrollY)
			}
			v.cancelDrag()
		}
		// Space or the middle button may take over a brush stroke, never the reverse.
		if v.gesture == gestPaint && (in.Space || in.Down[2]) {
			v.cancelDrag()
			v.gesture, v.gestButton = gestPan, 0
			if in.Down[2] {
				v.gestButton = 2
			}
		}
		if v.gesture == gestPan {
			if in.Down[v.gestButton] || in.Released[v.gestButton] {
				if !in.Pressed[v.gestButton] { // the press frame's delta may include travel from outside
					v.panX += in.Delta.X
					v.panY += in.Delta.Y
				}
			}
			if !in.Down[v.gestButton] {
				v.gesture = gestBlocked
			}
		}
	}
	rect := v.canvasRect(view)
	if v.gesture == gestIdle && !blocked && in.InView {
		for _, b := range []int{2, 0, 1} {
			if !in.Pressed[b] {
				continue
			}
			t := v.tool(b)
			switch {
			case b == 2 || (b == 0 && in.Space) || (b < 2 && t == toolPan):
				v.gesture, v.gestButton = gestPan, b
			default:
				if x, y, ok := v.pixelAt(rect, in.Pos); ok {
					v.gesture = gestPaint
					s.startDrag(b, t, x, y, in)
				}
			}
			break
		}
	}
	if v.gesture == gestPaint && v.drag != nil {
		s.continueDrag(view, rect, in)
	}
	if !in.Down[0] && !in.Down[1] && !in.Down[2] {
		v.finishStroke()
		v.drag = nil
		v.gesture = gestIdle
	}
	v.lastCursor = in.Pos
}

func sign(f float64) int {
	if f < 0 {
		return -1
	}
	return 1
}

// startDrag handles the press of a tool button on pixel (x,y).
func (s *Studio) startDrag(button int, t vimgTool, x, y int, in vimgPointer) {
	v := &s.vimg
	d := &vimgDrag{button: button, tool: t, start: [2]int{x, y}, end: [2]int{x, y}}
	v.drag = d
	doc := v.ed.Doc
	switch t {
	case toolFill:
		if st, err := v.ed.BeginStroke(v.frame, v.layer, v.sel); err == nil {
			st.Fill(x, y, v.color)
			st.Commit()
		}
		v.drag = nil
	case toolWand:
		v.sel = doc.SelectWand(v.frame, v.layer, x, y)
		v.drag = nil
	case toolSelColor:
		v.sel = doc.SelectColor(v.frame, v.layer, x, y)
		v.drag = nil
	case toolPick:
		if i, ok := v.ed.Pick(v.frame, v.layer, x, y); ok {
			v.selectColor(i)
		}
		v.drag = nil
	case toolZoom:
		step := 1
		if in.Shift {
			step = -1
		}
		v.setZoom(v.zoom + step)
		v.drag = nil
	case toolPencil, toolEraser, toolLine, toolRect, toolEllipse:
		st, err := v.ed.BeginStroke(v.frame, v.layer, v.sel)
		if err != nil {
			s.Logf("Cannot draw: %v", err)
			v.drag = nil
			return
		}
		d.stroke = st
		if t == toolEraser {
			idx, err := st.EraseIndex()
			if err != nil {
				s.Logf("Eraser: the palette is full (256 colors) and has no fully transparent color.")
				st.Cancel()
				v.drag = nil
				return
			}
			d.erase = idx
		}
		s.paintDrag(d)
	}
}

// paintDrag draws the current state of a drag into its stroke.
func (s *Studio) paintDrag(d *vimgDrag) {
	v := &s.vimg
	st := d.stroke
	switch d.tool {
	case toolPencil, toolEraser:
		c := v.color
		if d.tool == toolEraser {
			c = d.erase
		}
		from := d.start
		if d.hasLast {
			from = d.last
		}
		st.Line(from[0], from[1], d.end[0], d.end[1], c)
		d.last, d.hasLast = d.end, true
	case toolLine:
		st.Reset()
		st.Shape(vimg.ShapeLine, false, d.start[0], d.start[1], d.end[0], d.end[1], v.color)
	case toolRect:
		st.Reset()
		st.Shape(vimg.ShapeRect, v.filled, d.start[0], d.start[1], d.end[0], d.end[1], v.color)
	case toolEllipse:
		st.Reset()
		st.Shape(vimg.ShapeEllipse, v.filled, d.start[0], d.start[1], d.end[0], d.end[1], v.color)
	}
}

// continueDrag follows the pointer while a tool button is held and finishes
// the gesture when it is released.
func (s *Studio) continueDrag(view, rect image.Rectangle, in vimgPointer) {
	v := &s.vimg
	d := v.drag
	if d.stroke == nil && !(d.tool == toolMoveSel || d.tool.isSelect()) {
		// the stroke was committed under the gesture (a save): start afresh
		v.drag = nil
		v.gesture = gestBlocked
		return
	}
	released := in.Released[d.button]
	switch d.tool {
	case toolPencil, toolEraser:
		if x, y, ok := v.pixelAt(rect, in.Pos); ok && in.InView {
			d.end = [2]int{x, y}
			s.paintDrag(d)
		} else {
			d.hasLast = false // left the canvas: do not connect to the re-entry point
		}
	default:
		// Shapes, selections and moves: the endpoint is clamped to the visible
		// image, also on a release outside it.
		if x, y, ok := v.clampedPixel(rect, view, in.Pos); ok {
			d.end = [2]int{x, y}
		}
		if d.stroke != nil {
			s.paintDrag(d)
		}
	}
	if !released {
		return
	}
	switch {
	case d.tool.isSelect():
		kind := vimg.SelectRect
		if d.tool == toolSelEllipse {
			kind = vimg.SelectEllipse
		}
		v.sel = v.ed.Doc.SelectRegion(kind, v.frame, v.layer, d.start[0], d.start[1], d.end[0], d.end[1])
	case d.tool == toolMoveSel:
		if v.sel != nil {
			moved, err := v.ed.MoveSelection(v.sel, d.end[0]-d.start[0], d.end[1]-d.start[1])
			if err != nil {
				s.Logf("Move: the palette needs a fully transparent color (use the eraser once, or add one).")
			} else {
				v.sel = moved
			}
		}
	}
	v.finishStroke()
	v.drag = nil
	v.gesture = gestBlocked // until every button is up
}

// deselect drops the selection (view state: not an undo step).
func (v *vimgState) deselect() {
	v.cancelDrag()
	v.sel = nil
}

// cropToSelection crops every frame and layer to the rectangular selection.
func (s *Studio) cropToSelection() bool {
	v := &s.vimg
	v.cancelDrag()
	if v.sel == nil || !v.sel.Matches(v.ed.Doc, v.frame, v.layer) {
		return false
	}
	ok, err := v.ed.Crop(v.sel)
	if err != nil {
		s.Logf("Crop: the selection must be a solid rectangle without gaps.")
		return false
	}
	if ok {
		v.sel = nil
		v.tex.freeDoc()
		v.clamp()
		v.panX, v.panY = 0, 0
	}
	return ok
}

// ---- preview player ----

// previewFrame is the frame the preview shows.
func (v *vimgState) previewFrame() int {
	if !v.playing && v.playMs == 0 {
		return v.frame
	}
	d := v.ed.Doc
	if v.playAnim >= 0 && v.playAnim < len(d.Anims) {
		return d.AnimFrame(v.playAnim, v.playMs)
	}
	return (v.playMs / vimg.DefaultMs) % len(d.Frames)
}

// playStep advances the preview by dt milliseconds of real time.
func (v *vimgState) playStep(dt int) {
	if v.playing && v.ed != nil {
		v.playMs += dt
	}
}

func (v *vimgState) togglePlay(now time.Time) {
	if v.playing {
		v.playing = false
		return
	}
	v.playing, v.playMs, v.lastPlay = true, 0, now
}

// stopPlay stops the preview and returns it to the edited frame.
func (v *vimgState) stopPlay() { v.playing, v.playMs = false, 0 }
