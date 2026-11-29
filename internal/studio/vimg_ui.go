package studio

import (
	"fmt"
	"image"
	"image/color"
	"strconv"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/vide2d/vide-studio/internal/projfs"
	"github.com/vide2d/vide-studio/internal/ui"
	"github.com/vide2d/vide-studio/internal/vimg"
)

const (
	vimgBarH      = 30
	vimgToolsW    = 146
	vimgSideW     = 236
	vimgTimeH     = 150
	vimgAnimsW    = 310
	vimgMinW      = 720
	vimgMinH      = 420
	vimgCell      = 52
	vimgSwatch    = 16
	vimgRowH      = 24
	vimgPreviewH  = 76
	vimgAnimRowH  = 20
	vimgAnimRows  = 2
	vimgFieldH    = 22
	vimgBtnH      = 24
	vimgCheckTile = 16
	vimgIconBtn   = 32
	vimgScrollPx  = 40 // pixels per wheel notch
)

var (
	vimgCheckA = color.RGBA{0x2a, 0x2d, 0x35, 0xff}
	vimgCheckB = color.RGBA{0x34, 0x38, 0x42, 0xff}
	colLeft    = color.RGBA{40, 190, 255, 255}
	colRight   = color.RGBA{255, 170, 40, 255}
)

// ---- layout ----

type vimgLayout struct {
	ok                                 bool
	bar, tools, canvas, side, timeline image.Rectangle
	frames, anims                      image.Rectangle
}

func vimgLayoutFor(r image.Rectangle) vimgLayout {
	var l vimgLayout
	if r.Dx() < vimgMinW || r.Dy() < vimgMinH {
		return l
	}
	l.ok = true
	l.bar = image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+vimgBarH)
	l.timeline = image.Rect(r.Min.X, r.Max.Y-vimgTimeH, r.Max.X, r.Max.Y)
	mid := image.Rect(r.Min.X, l.bar.Max.Y, r.Max.X, l.timeline.Min.Y)
	l.tools = image.Rect(mid.Min.X, mid.Min.Y, mid.Min.X+vimgToolsW, mid.Max.Y)
	l.side = image.Rect(mid.Max.X-vimgSideW, mid.Min.Y, mid.Max.X, mid.Max.Y)
	l.canvas = image.Rect(l.tools.Max.X, mid.Min.Y, l.side.Min.X, mid.Max.Y)
	l.anims = image.Rect(l.timeline.Max.X-vimgAnimsW, l.timeline.Min.Y, l.timeline.Max.X, l.timeline.Max.Y)
	l.frames = image.Rect(l.timeline.Min.X, l.timeline.Min.Y, l.anims.Min.X, l.timeline.Max.Y)
	return l
}

// ---- GPU images of the document ----

type vimgImg struct {
	img   *ebiten.Image
	doc   *vimg.Doc
	rev   uint64
	frame int
	w, h  int
	ok    bool
	buf   []byte
	flat  *image.NRGBA // reused CPU buffer of the flattened frame
}

// get returns the flattened frame as an image, re-rendering it only when the
// document changed.
func (t *vimgImg) get(d *vimg.Doc, frame int) *ebiten.Image {
	if t.img == nil || t.w != d.W || t.h != d.H {
		if t.img != nil {
			t.img.Deallocate()
		}
		t.img, t.w, t.h, t.ok = ebiten.NewImage(d.W, d.H), d.W, d.H, false
	}
	if !t.ok || t.doc != d || t.rev != d.Rev() || t.frame != frame {
		if t.flat == nil || !d.FlattenInto(t.flat, frame) {
			t.flat = d.Flatten(frame)
		}
		src := t.flat
		if len(t.buf) != len(src.Pix) {
			t.buf = make([]byte, len(src.Pix))
		}
		premultiply(t.buf, src.Pix)
		t.img.WritePixels(t.buf)
		t.doc, t.rev, t.frame, t.ok = d, d.Rev(), frame, true
	}
	return t.img
}

// premultiply converts straight RGBA to the premultiplied form Ebitengine wants.
func premultiply(dst, src []byte) {
	for i := 0; i+3 < len(src); i += 4 {
		a := uint32(src[i+3])
		dst[i] = uint8((uint32(src[i])*a + 127) / 255)
		dst[i+1] = uint8((uint32(src[i+1])*a + 127) / 255)
		dst[i+2] = uint8((uint32(src[i+2])*a + 127) / 255)
		dst[i+3] = src[i+3]
	}
}

type vimgTextures struct {
	main, onion, prev vimgImg
	tile              *ebiten.Image
	icons             vimgIcons
	sv                *ebiten.Image // saturation/value square of the picker
	svHue             float64
	hue               *ebiten.Image
}

// freeDoc releases the GPU images of the document (the shared tile, icons and
// picker images stay).
func (t *vimgTextures) freeDoc() {
	for _, im := range []*vimgImg{&t.main, &t.onion, &t.prev} {
		if im.img != nil {
			im.img.Deallocate()
		}
		*im = vimgImg{}
	}
}

// shared hands over what does not depend on the document.
func (t *vimgTextures) shared() vimgTextures {
	return vimgTextures{tile: t.tile, icons: t.icons, sv: t.sv, svHue: t.svHue, hue: t.hue}
}

func (t *vimgTextures) checker() *ebiten.Image {
	if t.tile == nil {
		t.tile = ebiten.NewImage(vimgCheckTile, vimgCheckTile)
		h := vimgCheckTile / 2
		t.tile.Fill(vimgCheckA)
		ui.FillRect(t.tile, image.Rect(h, 0, 2*h, h), vimgCheckB)
		ui.FillRect(t.tile, image.Rect(0, h, h, 2*h), vimgCheckB)
	}
	return t.tile
}

const pickerRes = 32

// svSquare returns the picker's saturation/value square for hue h.
func (t *vimgTextures) svSquare(h float64) *ebiten.Image {
	if t.sv == nil || t.svHue != h {
		if t.sv == nil {
			t.sv = ebiten.NewImage(pickerRes, pickerRes)
		}
		pix := make([]byte, pickerRes*pickerRes*4)
		for y := 0; y < pickerRes; y++ {
			for x := 0; x < pickerRes; x++ {
				c := vimg.ColorCandidate{H: h, S: float64(x) / (pickerRes - 1), V: 1 - float64(y)/(pickerRes-1), Alpha: 255}.RGBA()
				o := (y*pickerRes + x) * 4
				pix[o], pix[o+1], pix[o+2], pix[o+3] = c.R, c.G, c.B, 255
			}
		}
		t.sv.WritePixels(pix)
		t.svHue = h
	}
	return t.sv
}

func (t *vimgTextures) hueBar() *ebiten.Image {
	if t.hue == nil {
		const n = 64
		t.hue = ebiten.NewImage(1, n)
		pix := make([]byte, n*4)
		for y := 0; y < n; y++ {
			c := vimg.ColorCandidate{H: float64(y) / (n - 1), S: 1, V: 1, Alpha: 255}.RGBA()
			pix[y*4], pix[y*4+1], pix[y*4+2], pix[y*4+3] = c.R, c.G, c.B, 255
		}
		t.hue.WritePixels(pix)
	}
	return t.hue
}

// ---- panel ----

func (s *Studio) vimgPanel(r image.Rectangle) {
	u, v := s.ui, &s.vimg
	v.frameCounter++
	if !v.open() {
		v.focus = u.Pressed && u.Hover(r) || v.focus && !u.Pressed
		s.vimgEmpty(r)
		return
	}
	v.clamp()
	l := vimgLayoutFor(r)
	if !l.ok {
		v.focus = false // nothing visible to type into: leave Ctrl+S, Tab and F to the studio
		u.Text(image.Rect(r.Min.X+10, r.Min.Y+8, r.Max.X, r.Min.Y+8+ui.LineHeight),
			fmt.Sprintf("Vimg needs a panel of at least %d×%d pixels: enlarge it.", vimgMinW, vimgMinH), u.Theme.TextDim)
		return
	}
	if u.Pressed || u.RightPressed {
		v.focus = u.Hover(r)
	}
	if v.pending != nil && v.focus && !u.Focused() && inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		s.vimgAnswer('c')
	}
	if v.playing {
		now := time.Now()
		dt := int(now.Sub(v.lastPlay) / time.Millisecond)
		v.lastPlay = v.lastPlay.Add(time.Duration(dt) * time.Millisecond)
		v.playStep(min(dt, 250))
	}
	v.tip = ""
	if v.pending != nil {
		s.vimgAsk(l.bar)
		// While the question is open nothing else reacts: the tools, the side
		// column, the timeline and the canvas are drawn but see no input.
		pr, rp, wh, dn, rd := u.Pressed, u.RightPressed, u.Wheel, u.Down, u.RightDown
		u.Pressed, u.RightPressed, u.Wheel, u.Down, u.RightDown = false, false, 0, false, false
		defer func() { u.Pressed, u.RightPressed, u.Wheel, u.Down, u.RightDown = pr, rp, wh, dn, rd }()
	} else {
		s.vimgBar(l.bar)
	}
	s.vimgTools(l.tools)
	s.vimgSide(l.side)
	s.vimgTimeline(l)
	s.vimgCanvas(l.canvas)
	if v.focus && !u.Focused() && v.pending == nil {
		s.vimgKeys()
	}
}

// vimgKeys handles the keyboard shortcuts of the panel (not while a text
// field is being edited).
func (s *Studio) vimgKeys() {
	v := &s.vimg
	// Like the studio's own Ctrl+S, only the Control key counts as Ctrl; Meta
	// (Cmd) and Alt belong to other shortcuts and switch the tool keys off.
	ctrl := ebiten.IsKeyPressed(ebiten.KeyControl)
	shift := ebiten.IsKeyPressed(ebiten.KeyShift)
	alt := ebiten.IsKeyPressed(ebiten.KeyAlt) || ebiten.IsKeyPressed(ebiten.KeyMeta)
	just := inpututil.IsKeyJustPressed
	switch {
	case ctrl && !shift && !alt && ui.KeyRepeat(ebiten.KeyZ):
		s.vimgUndo()
	case ctrl && !alt && (ui.KeyRepeat(ebiten.KeyY) || (shift && ui.KeyRepeat(ebiten.KeyZ))):
		s.vimgRedo()
	case ctrl || alt: // other shortcuts, not ours
	case just(ebiten.KeyEscape):
		if v.drag != nil {
			v.cancelDrag()
		} else {
			v.deselect()
		}
	case toolKeyPressed(v):
	case just(ebiten.KeyB):
		v.filled = !v.filled
		v.cancelDrag()
	case just(ebiten.KeyG):
		v.grid = !v.grid
	case ui.KeyRepeat(ebiten.KeyComma):
		v.selectFrame(v.frame - 1)
	case ui.KeyRepeat(ebiten.KeyPeriod):
		v.selectFrame(v.frame + 1)
	}
}

// vimgToolKey maps a key to the tool it assigns to the left button.
func vimgToolKey(k ebiten.Key) (vimgTool, bool) {
	switch k {
	case ebiten.KeyP:
		return toolPencil, true
	case ebiten.KeyE:
		return toolEraser, true
	case ebiten.KeyF:
		return toolFill, true
	case ebiten.KeyI:
		return toolPick, true
	case ebiten.KeyL:
		return toolLine, true
	case ebiten.KeyR:
		return toolRect, true
	case ebiten.KeyO:
		return toolEllipse, true
	case ebiten.KeyS:
		return toolSelRect, true
	case ebiten.KeyW:
		return toolWand, true
	case ebiten.KeyM:
		return toolMoveSel, true
	case ebiten.KeyH:
		return toolPan, true
	case ebiten.KeyZ:
		return toolZoom, true
	}
	return 0, false
}

var vimgToolKeyList = []ebiten.Key{ebiten.KeyP, ebiten.KeyE, ebiten.KeyF, ebiten.KeyI, ebiten.KeyL, ebiten.KeyR,
	ebiten.KeyO, ebiten.KeyS, ebiten.KeyW, ebiten.KeyM, ebiten.KeyH, ebiten.KeyZ}

// toolKeyPressed assigns the left-button tool if a tool key was just pressed.
func toolKeyPressed(v *vimgState) bool {
	for _, k := range vimgToolKeyList {
		if inpututil.IsKeyJustPressed(k) {
			t, _ := vimgToolKey(k)
			v.assignTool(0, t)
			return true
		}
	}
	return false
}

func (s *Studio) vimgUndo() {
	v := &s.vimg
	v.cancelDrag()
	v.cancelPicker()
	v.sel = nil // like the earlier editor: undo and redo drop the selection
	v.ed.Undo()
	v.gesture = gestBlocked
	v.clamp()
}

func (s *Studio) vimgRedo() {
	v := &s.vimg
	v.cancelDrag()
	v.cancelPicker()
	v.sel = nil
	v.ed.Redo()
	v.gesture = gestBlocked
	v.clamp()
}

// vimgFail logs an editing error.
func (s *Studio) vimgFail(err error) {
	if err != nil {
		s.Logf("Vimg: %v", err)
	}
}

// ---- empty state ----

func (s *Studio) vimgEmpty(r image.Rectangle) {
	u, v := s.ui, &s.vimg
	y := r.Min.Y + 10
	line := func() image.Rectangle {
		rr := image.Rect(r.Min.X+10, y, r.Max.X-10, y+ui.LineHeight)
		y += ui.LineHeight + 4
		return rr
	}
	u.Text(line(), "Vimg: pixel-art editor. Double-click a .vimg file in the Project panel,", u.Theme.TextDim)
	u.Text(line(), "or select a PNG there and press Edit to convert it to a new .vimg.", u.Theme.TextDim)
	y += 6
	if s.proj.dir == "" {
		u.Text(line(), "This project has no folder yet, so images cannot be created.", u.Theme.TextDim)
		return
	}
	if v.newW == "" {
		v.newW, v.newH = "32", "32"
	}
	ro := line()
	x := ro.Min.X
	u.Text(image.Rect(x, ro.Min.Y, x+40, ro.Max.Y), "New", u.Theme.Text)
	x += 44
	if t, ok := u.Field("vimg.newW", image.Rect(x, ro.Min.Y, x+54, ro.Max.Y), v.newW, true); ok {
		v.newW = t
	}
	x += 58
	u.Text(image.Rect(x, ro.Min.Y, x+14, ro.Max.Y), "×", u.Theme.TextDim)
	x += 16
	if t, ok := u.Field("vimg.newH", image.Rect(x, ro.Min.Y, x+54, ro.Max.Y), v.newH, true); ok {
		v.newH = t
	}
	x += 62
	if u.Button(image.Rect(x, ro.Min.Y, x+80, ro.Max.Y), "Create", true) {
		s.vimgCreateFromFields()
	}
	y += 8
	var files []*projfs.Entry
	for _, e := range projfs.Files(s.proj.top, projfs.KindImage) {
		if strings.HasSuffix(strings.ToLower(e.Path), vimg.Ext) {
			files = append(files, e)
		}
	}
	if len(files) > 0 {
		u.Text(line(), "Images in this project:", u.Theme.TextDim)
	}
	for i, e := range files {
		if i >= 12 {
			break
		}
		rr := line()
		b := image.Rect(rr.Min.X, rr.Min.Y, rr.Min.X+min(rr.Dx(), 360), rr.Max.Y)
		if u.Button(b, u.FitText(e.Path, float64(b.Dx()-12)), true) {
			s.openVimg(e.Path)
		}
	}
}

func (s *Studio) vimgCreateFromFields() {
	v := &s.vimg
	w, err1 := strconv.Atoi(strings.TrimSpace(v.newW))
	h, err2 := strconv.Atoi(strings.TrimSpace(v.newH))
	if err1 != nil || err2 != nil || w < 1 || h < 1 || w > vimg.MaxSide || h > vimg.MaxSide || w*h > vimg.MaxPixels {
		s.Logf("Vimg: the size must be 1..%d per side and at most %d pixels in all.", vimg.MaxSide, vimg.MaxPixels)
		return
	}
	sel := [2]string{v.newW, v.newH}
	if err := s.newVimgFile(w, h); err != nil {
		s.Logf("Vimg: cannot create the image: %v", err)
		return
	}
	v.newW, v.newH = sel[0], sel[1]
}

// ---- top bar ----

func (s *Studio) vimgBar(r image.Rectangle) {
	u, v := s.ui, &s.vimg
	u.Fill(r, u.Theme.PanelHead)
	d := v.ed.Doc
	x := r.Max.X - 6
	btn := func(label string, w int, enabled bool) bool {
		x -= w
		b := image.Rect(x, r.Min.Y+3, x+w, r.Max.Y-3)
		x -= 4
		return u.Button(b, label, enabled)
	}
	if btn("Redo", 48, v.ed.Hist.CanRedo()) {
		s.vimgRedo()
	}
	if btn("Undo", 48, v.ed.Hist.CanUndo()) {
		s.vimgUndo()
	}
	if btn("Save", 52, v.dirty()) {
		s.saveVimg()
	}
	x -= 4
	sw := image.Rect(x-52, r.Min.Y+3, x, r.Max.Y-3)
	if u.Toggle(sw, "Sheet", v.sheet) {
		v.sheet = !v.sheet
	}
	x = sw.Min.X - 4
	if btn("Export PNG", 88, true) {
		s.exportVimgPNG()
	}
	name := v.rel
	if v.dirty() {
		name += " *"
	}
	name += fmt.Sprintf("   %d×%d   %d colors", d.W, d.H, len(d.Palette))
	u.Text(image.Rect(r.Min.X+10, r.Min.Y, max(x-8, r.Min.X+10), r.Max.Y), u.FitText(name, float64(max(x-24-r.Min.X, 20))), u.Theme.Text)
}

// vimgAsk replaces the top bar while a switch waits for the user's answer.
func (s *Studio) vimgAsk(r image.Rectangle) {
	u, v := s.ui, &s.vimg
	u.Fill(r, color.RGBA{0x5a, 0x45, 0x1c, 0xff})
	x := r.Max.X - 6
	btn := func(label string, w int) bool {
		x -= w
		b := image.Rect(x, r.Min.Y+3, x+w, r.Max.Y-3)
		x -= 4
		return u.Button(b, label, true)
	}
	if btn("Cancel", 64) {
		s.vimgAnswer('c')
	}
	if btn("Discard", 70) {
		s.vimgAnswer('d')
	}
	if btn("Save", 54) {
		s.vimgAnswer('s')
	}
	msg := fmt.Sprintf("%s has unsaved changes. Before %s:", v.rel, v.pending.what)
	u.Text(image.Rect(r.Min.X+10, r.Min.Y, max(x-8, r.Min.X+10), r.Max.Y), u.FitText(msg, float64(max(x-24-r.Min.X, 20))), u.Theme.Text)
}

// ---- tools column ----

// vimgCol is a vertical column of widgets that scrolls with the wheel. Widgets
// that are not fully inside the visible part are neither drawn nor
// interactive.
type vimgCol struct {
	view image.Rectangle
	y    int
	top  int
}

func newVimgCol(view image.Rectangle, scroll int) *vimgCol {
	return &vimgCol{view: view, y: view.Min.Y + 4 - scroll, top: view.Min.Y + 4 - scroll}
}

// next returns the next full-width row of height h and whether it is fully
// visible.
func (c *vimgCol) next(h int) (image.Rectangle, bool) {
	r := image.Rect(c.view.Min.X+6, c.y, c.view.Max.X-12, c.y+h)
	c.y += h + 4
	return r, c.visible(r)
}

func (c *vimgCol) visible(r image.Rectangle) bool {
	return r.Min.Y >= c.view.Min.Y && r.Max.Y <= c.view.Max.Y
}

// finish clamps the scroll offset and draws a thin scroll bar when the column
// holds more than it shows. It returns the new offset.
func (c *vimgCol) finish(u *ui.Context, scroll int) int {
	content := c.y - c.top
	scroll = min(max(scroll, 0), max(0, content-c.view.Dy()+8))
	if content > c.view.Dy() {
		h := max(c.view.Dy()*c.view.Dy()/content, 16)
		y := c.view.Min.Y + (c.view.Dy()-h)*scroll/max(content-c.view.Dy()+8, 1)
		u.Fill(image.Rect(c.view.Max.X-5, y, c.view.Max.X-2, y+h), u.Theme.ButtonHover)
	}
	return scroll
}

func (s *Studio) vimgTools(r image.Rectangle) {
	u, v := s.ui, &s.vimg
	u.Fill(r, u.Theme.Panel)
	if u.Hover(r) && u.Wheel != 0 {
		v.toolScroll -= int(u.Wheel * 40)
	}
	col := newVimgCol(r, v.toolScroll)
	// the icon grid: 14 tools, then clear selection, crop, fill shapes, center
	const cols = 4
	n := 0
	cell := func() (image.Rectangle, bool) {
		cx, cy := n%cols, n/cols
		n++
		rr := image.Rect(r.Min.X+4+cx*(vimgIconBtn+2), col.top+cy*(vimgIconBtn+2), r.Min.X+4+cx*(vimgIconBtn+2)+vimgIconBtn, col.top+cy*(vimgIconBtn+2)+vimgIconBtn)
		return rr, col.visible(rr)
	}
	icon := func(rr image.Rectangle, ic vimgIcon, active, enabled bool, left, right bool) {
		hover := u.Hover(rr)
		u.Emit(func(dst *ebiten.Image) {
			fill := u.Theme.Button
			if hover && enabled {
				fill = u.Theme.ButtonHover
			}
			if active {
				fill = color.RGBA{0x2f, 0x5f, 0x9e, 0xff}
			}
			ui.FillRect(dst, rr, fill)
			ui.StrokeRect(dst, rr, u.Theme.Border)
			tc := u.Theme.Text
			if !enabled {
				tc = u.Theme.TextDim
			}
			v.tex.icons.draw(dst, ic, rr, tc)
			if left {
				ui.FillRect(dst, image.Rect(rr.Min.X+4, rr.Min.Y+2, rr.Max.X-4, rr.Min.Y+4), colLeft)
			}
			if right {
				ui.FillRect(dst, image.Rect(rr.Min.X+4, rr.Max.Y-4, rr.Max.X-4, rr.Max.Y-2), colRight)
			}
		})
	}
	for t := vimgTool(0); t < numVimgTools; t++ {
		rr, ok := cell()
		if !ok {
			continue
		}
		l, rt := v.leftTool == t, v.rightTool == t
		icon(rr, vimgIcon(t), l || rt, true, l, rt)
		if u.Hover(rr) {
			tip := vimgToolNames[t] + ": " + vimgToolHints[t] + " (left click: left button, right click: right button)"
			v.tip = tip
			if u.Pressed {
				v.assignTool(0, t)
			}
			if u.RightPressed {
				v.assignTool(1, t)
			}
		}
	}
	other := func(ic vimgIcon, tip string, active, enabled bool) bool {
		rr, ok := cell()
		if !ok {
			return false
		}
		icon(rr, ic, active, enabled, false, false)
		if u.Hover(rr) {
			v.tip = tip
			return enabled && u.Pressed
		}
		return false
	}
	if other(iconClearSel, "Deselect. Content and history do not change.", false, true) {
		v.deselect()
	}
	if other(iconCrop, "Crop to the selection: a solid rectangle. Crops every frame and layer.", false, v.sel != nil) {
		s.cropToSelection()
	}
	if other(iconFilled, "Fill shapes: on = filled rectangle/ellipse, off = outline.", v.filled, true) {
		v.filled = !v.filled
		v.cancelDrag()
	}
	if other(iconCenter, "Center the canvas.", false, true) {
		v.centerView()
	}
	col.y = col.top + ((n+cols-1)/cols)*(vimgIconBtn+2) + 4

	// layer operations and view options
	e := v.ed
	grid := 0
	btn := func(label string, active, toggle bool) bool {
		cx, cy := grid%2, grid/2
		grid++
		rr := image.Rect(r.Min.X+4+cx*(66+4), col.y+cy*(vimgBtnH+3), r.Min.X+4+cx*(66+4)+66, col.y+cy*(vimgBtnH+3)+vimgBtnH)
		if !col.visible(rr) {
			return false
		}
		if toggle {
			return u.Toggle(rr, label, active)
		}
		return u.Button(rr, label, true)
	}
	act := func(label string, fn func() error) {
		if btn(label, false, false) {
			v.cancelDrag()
			s.vimgFail(fn())
		}
	}
	act("Flip H", func() error { return e.FlipH(v.frame, v.layer) })
	act("Flip V", func() error { return e.FlipV(v.frame, v.layer) })
	act("Rot R", func() error { return e.Rotate90(v.frame, v.layer, true) })
	act("Rot L", func() error { return e.Rotate90(v.frame, v.layer, false) })
	act("Clear", func() error { return e.Clear(v.frame, v.layer) })
	if btn("Grid", v.grid, true) {
		v.grid = !v.grid
	}
	if btn("Onion", v.onion, true) {
		v.onion = !v.onion
	}
	if btn("Scroll", !s.vimgPrefs.NoInvertScroll, true) {
		s.vimgPrefs.NoInvertScroll = !s.vimgPrefs.NoInvertScroll
		s.saveVimgPrefs()
	}
	if u.Hover(r) {
		// a hint for the scroll toggle (the last cell)
		cx, cy := (grid-1)%2, (grid-1)/2
		rr := image.Rect(r.Min.X+4+cx*70, col.y+cy*(vimgBtnH+3), r.Min.X+4+cx*70+66, col.y+cy*(vimgBtnH+3)+vimgBtnH)
		if u.Hover(rr) {
			v.tip = "Scroll: the wheel/touchpad pans by the negative scroll delta (on = inverted, the default)."
		}
	}
	col.y += ((grid+1)/2)*(vimgBtnH+3) + 6
	// zoom row
	if rr, ok := col.next(vimgBtnH); ok {
		if u.Button(image.Rect(rr.Min.X, rr.Min.Y, rr.Min.X+28, rr.Max.Y), "-", v.zoom > 1) {
			v.setZoom(v.zoom - 1)
		}
		u.Text(image.Rect(rr.Min.X+32, rr.Min.Y, rr.Min.X+88, rr.Max.Y), fmt.Sprintf("zoom %dx", v.zoom), u.Theme.Text)
		if u.Button(image.Rect(rr.Min.X+90, rr.Min.Y, rr.Min.X+118, rr.Max.Y), "+", v.zoom < vimgMaxZoom) {
			v.setZoom(v.zoom + 1)
		}
	}
	if rr, ok := col.next(16); ok {
		u.Text(rr, "Wheel: pan", u.Theme.TextDim)
	}
	if rr, ok := col.next(16); ok {
		u.Text(rr, "Ctrl+wheel: zoom", u.Theme.TextDim)
	}
	if rr, ok := col.next(16); ok {
		u.Text(rr, "Space/middle: pan", u.Theme.TextDim)
	}
	if rr, ok := col.next(16); ok {
		u.Text(rr, "Game: frame 0 only", u.Theme.TextDim)
	}
	v.toolScroll = col.finish(u, v.toolScroll)
}

// ---- canvas ----

// selectionEdges returns the 1-pixel segments (as rectangles) that outline the
// selected pixels inside the visible part of the view, with the selection
// shifted by off (a move being dragged). At most max segments are returned.
func selectionEdges(sel *vimg.Selection, off [2]int, rect, view image.Rectangle, zoom, max int) []image.Rectangle {
	vis := rect.Intersect(view)
	if sel == nil || vis.Empty() {
		return nil
	}
	x0 := max0((vis.Min.X - rect.Min.X) / zoom)
	y0 := max0((vis.Min.Y - rect.Min.Y) / zoom)
	x1 := min((vis.Max.X-rect.Min.X+zoom-1)/zoom, sel.W)
	y1 := min((vis.Max.Y-rect.Min.Y+zoom-1)/zoom, sel.H)
	in := func(x, y int) bool {
		sx, sy := x-off[0], y-off[1]
		return x >= 0 && y >= 0 && x < sel.W && y < sel.H && sx >= 0 && sy >= 0 && sx < sel.W && sy < sel.H && sel.Mask[sy*sel.W+sx]
	}
	var out []image.Rectangle
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			if !in(x, y) {
				continue
			}
			px, py := rect.Min.X+x*zoom, rect.Min.Y+y*zoom
			if !in(x-1, y) {
				out = append(out, image.Rect(px, py, px+1, py+zoom))
			}
			if !in(x+1, y) {
				out = append(out, image.Rect(px+zoom-1, py, px+zoom, py+zoom))
			}
			if !in(x, y-1) {
				out = append(out, image.Rect(px, py, px+zoom, py+1))
			}
			if !in(x, y+1) {
				out = append(out, image.Rect(px, py+zoom-1, px+zoom, py+zoom))
			}
			if len(out) >= max {
				return out
			}
		}
	}
	return out
}

func max0(a int) int { return max(a, 0) }

// regionRuns returns row runs [x0,y,x1] of the pixels a region selection
// between two corners covers (for the drag preview).
func regionRuns(kind vimg.SelectKind, a, b [2]int) [][3]int {
	var runs [][3]int
	add := func(x, y int) {
		if n := len(runs); n > 0 && runs[n-1][1] == y && runs[n-1][2]+1 == x {
			runs[n-1][2] = x
			return
		}
		runs = append(runs, [3]int{x, y, x})
	}
	if kind == vimg.SelectEllipse {
		vimg.FillEllipse(a[0], a[1], b[0], b[1], add)
	} else {
		vimg.FillRect(a[0], a[1], b[0], b[1], add)
	}
	return runs
}

func (s *Studio) vimgCanvas(c image.Rectangle) {
	u, v := s.ui, &s.vimg
	d := v.ed.Doc
	if v.frameCounter == 1 || v.zoom == 0 {
		v.fitZoom(c)
	}
	wx, wy := u.WheelX, u.Wheel
	if u.Shift && wx == 0 { // Shift+wheel scrolls sideways
		wx, wy = wy, 0
	}
	hover := u.Hover(c)
	in := vimgPointer{
		Pos: image.Pt(u.MX, u.MY), InView: hover,
		Down:     [3]bool{u.Down, u.RightDown, u.MiddleDown},
		Pressed:  [3]bool{u.Pressed, u.RightPressed, u.MiddlePressed},
		Released: [3]bool{u.Released, u.RightReleased, u.MiddleReleased},
		Delta:    image.Pt(u.DX, u.DY), Space: u.Space, Shift: u.Shift,
		Ctrl:    ebiten.IsKeyPressed(ebiten.KeyControl),
		ScrollX: wx * vimgScrollPx, ScrollY: wy * vimgScrollPx,
	}
	if !hover { // only a scroll over the canvas belongs to it
		in.ScrollX, in.ScrollY = 0, 0
	}
	s.canvasStep(c, in, v.pending != nil)
	v.clamp()
	d = v.ed.Doc

	img := v.tex.main.get(d, v.frame)
	var onion *ebiten.Image
	if v.onion && v.frame > 0 {
		onion = v.tex.onion.get(d, v.frame-1)
	}
	z := v.zoom
	dst := v.canvasRect(c)
	vis := dst.Intersect(c)
	grid := v.grid && z >= 4
	tile := v.tex.checker()
	px, py, inside := v.pixelAt(dst, image.Pt(u.MX, u.MY))
	showCursor := hover && inside && v.gesture != gestPan
	cur := v.selectedRGBA()
	// selection outline (shifted by a move being dragged) and drag previews
	var edges []image.Rectangle
	off := [2]int{}
	if dr := v.drag; dr != nil && dr.tool == toolMoveSel {
		off = [2]int{dr.end[0] - dr.start[0], dr.end[1] - dr.start[1]}
	}
	if v.sel != nil {
		edges = selectionEdges(v.sel, off, dst, c, z, 20000)
	}
	var preview [][3]int
	if dr := v.drag; dr != nil && dr.tool.isSelect() {
		kind := vimg.SelectRect
		if dr.tool == toolSelEllipse {
			kind = vimg.SelectEllipse
		}
		preview = regionRuns(kind, dr.start, dr.end)
	}
	u.Emit(func(dstImg *ebiten.Image) {
		ui.FillRect(dstImg, c, color.RGBA{0x16, 0x17, 0x1c, 0xff})
		if vis.Empty() {
			return
		}
		sub := dstImg.SubImage(vis).(*ebiten.Image)
		x0 := dst.Min.X + floorDiv(vis.Min.X-dst.Min.X, vimgCheckTile)*vimgCheckTile
		y0 := dst.Min.Y + floorDiv(vis.Min.Y-dst.Min.Y, vimgCheckTile)*vimgCheckTile
		for ty := y0; ty < vis.Max.Y; ty += vimgCheckTile {
			for tx := x0; tx < vis.Max.X; tx += vimgCheckTile {
				op := &ebiten.DrawImageOptions{}
				op.GeoM.Translate(float64(tx), float64(ty))
				sub.DrawImage(tile, op)
			}
		}
		draw := func(im *ebiten.Image, alpha float32) {
			op := &ebiten.DrawImageOptions{Filter: ebiten.FilterNearest}
			op.GeoM.Scale(float64(z), float64(z))
			op.GeoM.Translate(float64(dst.Min.X), float64(dst.Min.Y))
			op.ColorScale.ScaleAlpha(alpha)
			sub.DrawImage(im, op)
		}
		if onion != nil {
			draw(onion, 0.3)
		}
		draw(img, 1)
		if grid {
			gc := color.RGBA{0, 0, 0, 0x50}
			for i := max((vis.Min.X-dst.Min.X)/z, 0); i <= min((vis.Max.X-dst.Min.X)/z, d.W); i++ {
				x := dst.Min.X + i*z
				ui.FillRect(sub, image.Rect(x, vis.Min.Y, x+1, vis.Max.Y), gc)
			}
			for i := max((vis.Min.Y-dst.Min.Y)/z, 0); i <= min((vis.Max.Y-dst.Min.Y)/z, d.H); i++ {
				y := dst.Min.Y + i*z
				ui.FillRect(sub, image.Rect(vis.Min.X, y, vis.Max.X, y+1), gc)
			}
		}
		for _, run := range preview {
			rr := image.Rect(dst.Min.X+run[0]*z, dst.Min.Y+run[1]*z, dst.Min.X+(run[2]+1)*z, dst.Min.Y+(run[1]+1)*z)
			if rr.Overlaps(vis) {
				ui.FillRect(sub, rr, color.RGBA{25, 50, 64, 90})
			}
		}
		for _, e := range edges {
			ui.FillRect(sub, e.Inset(-1), color.RGBA{0, 0, 0, 255})
		}
		for _, e := range edges {
			ui.FillRect(sub, e, color.RGBA{0xad, 0xd8, 0xe6, 255})
		}
		if showCursor {
			pr := image.Rect(dst.Min.X+px*z, dst.Min.Y+py*z, dst.Min.X+(px+1)*z, dst.Min.Y+(py+1)*z)
			ui.StrokeRect(sub, pr, color.RGBA{0xff, 0xff, 0xff, 0xff})
			if z >= 3 {
				ui.StrokeRect(sub, pr.Inset(1), color.RGBA{cur.R, cur.G, cur.B, 0xff})
			}
		}
		ui.StrokeRect(dstImg.SubImage(c).(*ebiten.Image), dst, u.Theme.Border)
	})
	status := fmt.Sprintf("%d×%d   zoom %dx", d.W, d.H, z)
	if showCursor {
		status += fmt.Sprintf("   x %d y %d   index %d", px, py, d.At(v.frame, v.layer, px, py))
	}
	if v.sel != nil {
		status += fmt.Sprintf("   selected %d", v.sel.Count())
	}
	if v.tip != "" {
		status = v.tip
	}
	st := image.Rect(c.Min.X+8, c.Max.Y-20, c.Max.X-8, c.Max.Y-2)
	u.Text(st, u.FitText(status, float64(st.Dx())), u.Theme.TextDim)
}
