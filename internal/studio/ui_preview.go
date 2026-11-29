package studio

import (
	"fmt"
	"image"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/mefoxdev/vide-formats/projfs"
	"github.com/vide2d/vide-studio/internal/runtime"
	"github.com/mefoxdev/vide-formats/scene"
	"github.com/vide2d/vide-studio/internal/ui"
	"github.com/vide2d/vide-studio/internal/uilayout"
	"github.com/mefoxdev/vide-formats/uispec"
)

// The UI view of the viewport: the real UI of the document, laid out and drawn
// by the runtime (runtime.NewUI + UIRenderer) in a fake window of a chosen
// size and scale, shown centered with a frame. The document is never touched:
// runtime.UI copies the properties into its own tree, which is rebuilt only when
// the document changes (s.uiVer), the window size or scale changes, or the
// selected node is inside a pop-up that has to be shown. Nothing is built or
// drawn while another view mode is active, so a document without UI costs
// nothing.

// uiSize is a preview window size in device pixels.
type uiSize struct {
	Name string
	W, H int
}

// uiSizes are the presets of the preview window.
var uiSizes = []uiSize{
	{"1280×720", 1280, 720},
	{"1920×1080", 1920, 1080},
	{"800×600", 800, 600},
	{"390×844 phone", 390, 844},
	{"844×390 phone", 844, 390},
}

// uiScales are the device scale factors of the preview.
var uiScales = []float64{1, 1.5, 2}

const (
	uiMinPreview = 64
	uiMaxPreview = 4096
)

// clampPreview limits a custom preview size.
func clampPreview(v int) int { return min(max(v, uiMinPreview), uiMaxPreview) }

// previewFrame returns the screen rectangle for a window of w×h device pixels
// centered in avail with a margin, and the screen pixels per device pixel (it
// shrinks to fit and never magnifies). Drawing and picking both use the
// rectangle's corner and the returned scale, so they agree to the pixel.
func previewFrame(avail image.Rectangle, w, h, margin int) (image.Rectangle, float64) {
	aw, ah := avail.Dx()-2*margin, avail.Dy()-2*margin
	if aw < 1 || ah < 1 || w < 1 || h < 1 {
		return image.Rectangle{}, 0
	}
	disp := min(1, min(float64(aw)/float64(w), float64(ah)/float64(h)))
	fw, fh := float64(w)*disp, float64(h)*disp
	x := float64(avail.Min.X) + (float64(avail.Dx())-fw)/2
	y := float64(avail.Min.Y) + (float64(avail.Dy())-fh)/2
	return image.Rect(int(math.Round(x)), int(math.Round(y)), int(math.Round(x))+int(math.Ceil(fw)), int(math.Round(y))+int(math.Ceil(fh))), disp
}

// projFS gives the UI the files of the project folder (no links out of it).
type projFS struct{ dir string }

func (f projFS) ReadFile(rel string, max int64) ([]byte, error) {
	return projfs.ReadFile(f.dir, rel, max)
}

// uiPreview is the state of the UI view.
type uiPreview struct {
	size   int // index into uiSizes; len(uiSizes) means custom
	cw, ch int // the custom size
	scale  int // index into uiScales
	play   bool

	// the built preview
	key    uiPrevKey
	built  bool
	rt     *runtime.UI
	rend   *runtime.UIRenderer
	toNode map[*uilayout.Node]*scene.Node
	toUI   map[*scene.Node]*uilayout.Node
	off    *ebiten.Image
	dirty  bool // the offscreen image must be drawn again

	frame image.Rectangle // where the window is on screen
	disp  float64         // screen pixels per device pixel
	hover *scene.Node

	pressInside    bool // the left button went down inside the preview (Play: only then it drags)
	lastMX, lastMY int
	hoverVer       int // uiVer the hover was computed for
}

// uiPrevKey is what a built preview depends on.
type uiPrevKey struct {
	sc     *scene.Scene
	ver    int
	w, h   int
	scale  float64
	forced *scene.Node // the pop-up shown because the selection is inside it
}

func (p *uiPreview) windowSize() (int, int) {
	if p.size < len(uiSizes) {
		return uiSizes[p.size].W, uiSizes[p.size].H
	}
	return clampPreview(p.cw), clampPreview(p.ch)
}

// floatingOf returns the pop-up (Popup, Dialog, Menu) n is, or is inside.
func floatingOf(n *scene.Node) *scene.Node {
	for p := n; p != nil; p = p.Parent {
		if scene.IsUIKind(p.Kind) && uispec.Kind(p.Kind).Floating() {
			return p
		}
	}
	return nil
}

// buildUIPreview builds the preview tree of the document in a window of w×h
// device pixels at the device scale, with forced (a pop-up, may be nil) shown.
// It does not change the document.
func (s *Studio) buildUIPreview(p *uiPreview, w, h int, scale float64, forced *scene.Node) {
	if p.rend != nil { // the old tree's cached GPU images go with it
		p.rend.Release()
		p.rend = nil
	}
	rt := runtime.NewUI(s.scene, projFS{s.proj.dir}, nil)
	p.toNode, p.toUI = map[*uilayout.Node]*scene.Node{}, map[*scene.Node]*uilayout.Node{}
	var build func(n *scene.Node, parent *uilayout.Node)
	build = func(n *scene.Node, parent *uilayout.Node) {
		if n.Template {
			return
		}
		un := parent
		if scene.IsUIKind(n.Kind) {
			un = rt.AddNode(parent, n)
			p.toNode[un], p.toUI[n] = n, un
		}
		for _, c := range n.Children {
			if scene.IsUIKind(c.Kind) || !scene.IsUIKind(n.Kind) {
				build(c, un)
			}
		}
	}
	build(s.scene.Root, nil)
	rt.SetWindow(w, h, scale)
	if forced != nil {
		if un := p.toUI[forced]; un != nil {
			rt.Tree.SetHidden(un, false)
		}
	}
	rt.Tree.Layout()
	p.rt, p.built, p.dirty = rt, true, true
}

// ensureUIPreview rebuilds the preview if what it depends on changed.
func (s *Studio) ensureUIPreview() {
	p := &s.uiPrev
	w, h := p.windowSize()
	key := uiPrevKey{sc: s.scene, ver: s.uiVer, w: w, h: h, scale: uiScales[p.scale], forced: floatingOf(s.sel)}
	if p.built && key == p.key {
		return
	}
	p.key = key
	s.buildUIPreview(p, w, h, key.scale, key.forced)
}

// release frees the preview's tree and GPU images (another view mode is
// active, or the document has no UI).
func (p *uiPreview) release() {
	if !p.built && p.off == nil && p.rend == nil {
		return
	}
	if p.off != nil {
		p.off.Deallocate()
		p.off = nil
	}
	if p.rend != nil {
		p.rend.Release()
		p.rend = nil
	}
	p.rt, p.built, p.hover = nil, false, nil
	p.toNode, p.toUI = nil, nil
}

var hugeClip = uilayout.Rect{X0: -1 << 30, Y0: -1 << 30, X1: 1 << 30, Y1: 1 << 30}

// clipsKids reports whether the node cuts its children by its rectangle (as
// the layout does: Clip, Scroll, ItemList and pop-ups).
func clipsKids(n *uilayout.Node) bool {
	return n.P.Clip || n.Kind == uispec.Scroll || n.Kind == uispec.ItemList || n.Kind.Floating()
}

// hitUI returns the topmost node under the device point (x, y); what an
// ancestor clips away cannot be hit.
func hitUI(n *uilayout.Node, x, y float64, clip uilayout.Rect) *uilayout.Node {
	if n.IsHidden() {
		return nil
	}
	childClip := clip
	if clipsKids(n) {
		childClip = clip.Intersect(n.R)
	}
	if !childClip.Empty() {
		for i := len(n.Kids) - 1; i >= 0; i-- {
			c := n.Kids[i]
			cc := childClip
			if c.Kind.Floating() {
				cc = hugeClip
			}
			if r := hitUI(c, x, y, cc); r != nil {
				return r
			}
		}
	}
	if n.R.Contains(x, y) && clip.Contains(x, y) {
		return n
	}
	return nil
}

// visibleR is the device rectangle of a node as the user sees it: cut by the
// clipping ancestors.
func visibleR(n *uilayout.Node) uilayout.Rect {
	r := n.R
	for a := n.Parent; a != nil && !n.Kind.Floating(); a = a.Parent {
		if clipsKids(a) {
			r = r.Intersect(a.R)
		}
		if a.Kind.Floating() {
			break
		}
	}
	return r
}

// pickUI returns the document node at a device point: the topmost one, or with
// parent set its UI parent. Nodes the runtime makes by itself (the buttons of a
// Dialog, the list of an OptionButton) give their owner.
func (p *uiPreview) pickUI(x, y float64, parent bool) *scene.Node {
	if p.rt == nil {
		return nil
	}
	var hit *uilayout.Node
	for i := len(p.rt.Tree.Roots) - 1; i >= 0 && hit == nil; i-- {
		hit = hitUI(p.rt.Tree.Roots[i], x, y, hugeClip)
	}
	for ; hit != nil; hit = hit.Parent {
		if n, ok := p.toNode[hit]; ok {
			if parent && n.Parent != nil && scene.IsUIKind(n.Parent.Kind) {
				return n.Parent
			}
			return n
		}
	}
	return nil
}

// uiRect returns the screen rectangle of a document node in the preview.
func (p *uiPreview) uiRect(n *scene.Node) (image.Rectangle, bool) {
	un := p.toUI[n]
	if un == nil || un.IsHidden() || p.disp == 0 {
		return image.Rectangle{}, false
	}
	vr := visibleR(un) // what a clipping parent cuts away has no outline
	if vr.Empty() {
		return image.Rectangle{}, false
	}
	f := p.frame.Min
	return image.Rect(f.X+int(math.Floor(float64(vr.X0)*p.disp)), f.Y+int(math.Floor(float64(vr.Y0)*p.disp)),
		f.X+int(math.Ceil(float64(vr.X1)*p.disp)), f.Y+int(math.Ceil(float64(vr.Y1)*p.disp))), true
}

// uiPreviewView handles and draws the UI view in the viewport area r.
func (s *Studio) uiPreviewView(r image.Rectangle) {
	u, p := s.ui, &s.uiPrev
	if p.cw == 0 {
		p.cw, p.ch = 1024, 600
	}
	strip := s.uiPreviewBar(r)
	body := image.Rect(r.Min.X, strip.Max.Y, r.Max.X, r.Max.Y)
	if !s.hasUI() {
		p.release()
		u.Fill(body, color.RGBA{0x16, 0x17, 0x1c, 0xff})
		u.Text(image.Rect(body.Min.X+16, body.Min.Y+16, body.Max.X-16, body.Min.Y+16+ui.LineHeight), "This document has no UI yet.", u.Theme.Text)
		u.Text(image.Rect(body.Min.X+16, body.Min.Y+16+ui.LineHeight+4, body.Max.X-16, body.Min.Y+16+2*ui.LineHeight+4), "Add some: + Object → UI ▸ (a Canvas is made for you), or select a node and press Add.", u.Theme.TextDim)
		return
	}
	s.ensureUIPreview()
	w, h := p.windowSize()
	p.frame, p.disp = previewFrame(body, w, h, 16)
	if p.disp == 0 {
		return
	}
	// pointer in device pixels of the preview window
	mx, my := float64(u.MX-p.frame.Min.X)/p.disp, float64(u.MY-p.frame.Min.Y)/p.disp
	// a menu, a pick list or a dialog over the viewport owns the mouse: the
	// preview neither highlights nor reacts while one is open
	live := !s.modalOpen()
	inside := live && u.Hover(p.frame)
	if !u.Down {
		p.pressInside = false
	} else if u.Pressed && inside {
		p.pressInside = true
	}
	if !inside || !live {
		p.hover = nil
	}
	if inside && !p.play {
		if u.MX != p.lastMX || u.MY != p.lastMY || p.hoverVer != s.uiVer || p.hover == nil { // the pick is cheap but not free: only when something moved
			p.hover = p.pickUI(mx, my, false)
			p.lastMX, p.lastMY, p.hoverVer = u.MX, u.MY, s.uiVer
		}
		if u.Pressed {
			if n := p.pickUI(mx, my, ebiten.IsKeyPressed(ebiten.KeyControl)); n != nil {
				s.sel = n
				s.expandTo(n)
			}
		}
	}
	if p.play {
		p.rt.Update(p.playInput(live, inside, u.Down, mx, my, float64(s.tick)/60))
		p.rt.Tree.TakeEvents() // events are for scripts: the preview drops them
		p.dirty = true
	}

	sel := s.sel
	selRect, selOK := image.Rectangle{}, false
	if sel != nil {
		selRect, selOK = p.uiRect(sel)
	}
	var hovRect image.Rectangle
	hovOK := false
	if p.hover != nil && p.hover != sel {
		hovRect, hovOK = p.uiRect(p.hover)
	}
	frame, disp, now := p.frame, p.disp, float64(s.tick)/60
	u.Emit(func(d *ebiten.Image) {
		sub := d.SubImage(body).(*ebiten.Image)
		ui.FillRect(sub, body, color.RGBA{0x16, 0x17, 0x1c, 0xff})
		checker(sub, frame.Inset(-1))
		if p.off == nil || p.off.Bounds().Dx() != w || p.off.Bounds().Dy() != h {
			if p.off != nil {
				p.off.Deallocate()
			}
			p.off = ebiten.NewImage(w, h)
			p.dirty = true
		}
		if p.dirty {
			p.off.Clear()
			if p.rend == nil {
				p.rend = runtime.NewUIRenderer()
			}
			p.rend.Draw(p.off, p.rt, now)
			p.dirty = false
		}
		op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
		op.GeoM.Scale(disp, disp)
		op.GeoM.Translate(float64(frame.Min.X), float64(frame.Min.Y))
		sub.DrawImage(p.off, op)
		ui.StrokeRect(sub, frame.Inset(-1), u.Theme.Border)
		if hovOK {
			ui.StrokeRect(sub, hovRect, color.RGBA{0xff, 0xff, 0xff, 0x70})
		}
		if selOK {
			ui.StrokeRect(sub, selRect, u.Theme.Accent)
			ui.StrokeRect(sub, selRect.Inset(1), color.RGBA{0x00, 0x00, 0x00, 0x80})
		}
	})
	if hovOK || (p.hover != nil && live) {
		// the node under the pointer is named at the bottom
		name := ""
		if p.hover != nil {
			name = fmt.Sprintf("%s (%s)", p.hover.Name, p.hover.Kind)
		}
		if name != "" {
			u.Text(image.Rect(body.Min.X+8, body.Max.Y-ui.LineHeight-4, body.Max.X-8, body.Max.Y-4), name, u.Theme.TextDim)
		}
	}
}

// playInput is the input the Play preview gives the UI this frame. While a
// menu, pick list or dialog is open (live is false) or the pointer is outside the
// preview, the pointer is parked off the window; a press that began outside the
// preview never becomes a drag inside it.
func (p *uiPreview) playInput(live, inside, down bool, mx, my, now float64) *uilayout.Input {
	in := &uilayout.Input{MouseX: -1, MouseY: -1, Now: now}
	if live && inside {
		in.MouseX, in.MouseY = mx, my
		in.MouseDown = down && p.pressInside
	}
	return in
}

// hasUI reports whether the document has UI (a node, or a scene setting). The
// answer is cached per document version: no walk of the tree per frame.
func (s *Studio) hasUI() bool {
	c := &s.uiHas
	if c.sc != s.scene || c.ver != s.uiVer || !c.ok {
		c.sc, c.ver, c.ok = s.scene, s.uiVer, true
		c.val = s.scene.HasUI() || hasUINode(s.scene.Root)
	}
	return c.val
}

type uiHasCache struct {
	sc  *scene.Scene
	ver int
	ok  bool
	val bool
}

// hasUINode reports whether the tree has a UI node (HasUI also counts the scene's UI settings).
func hasUINode(root *scene.Node) bool {
	found := false
	root.Walk(func(n *scene.Node, _ int) { found = found || scene.IsUIKind(n.Kind) })
	return found
}

// uiPreviewBar draws the controls above the preview: window size, scale, play.
func (s *Studio) uiPreviewBar(r image.Rectangle) image.Rectangle {
	u, p := s.ui, &s.uiPrev
	bar := image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+2*30+4)
	u.Fill(bar, u.Theme.PanelHead)
	x, y := r.Min.X+6, r.Min.Y+4
	for i, sz := range uiSizes {
		w := int(u.TextWidth(sz.Name)) + 18
		if u.Toggle(image.Rect(x, y, x+w, y+24), sz.Name, p.size == i) {
			p.size = i
		}
		x += w + 4
	}
	x, y = r.Min.X+6, r.Min.Y+34
	if u.Toggle(image.Rect(x, y, x+64, y+24), "Custom px", p.size == len(uiSizes)) { // device pixels
		p.size = len(uiSizes)
	}
	x += 70
	if v, ok := u.Field("uiprev-w", image.Rect(x, y, x+56, y+24), fmt.Sprint(p.cw), true); ok {
		fmt.Sscan(v, &p.cw)
		p.cw, p.size = clampPreview(p.cw), len(uiSizes)
	}
	u.Text(image.Rect(x+58, y, x+72, y+24), "×", u.Theme.TextDim)
	if v, ok := u.Field("uiprev-h", image.Rect(x+72, y, x+128, y+24), fmt.Sprint(p.ch), true); ok {
		fmt.Sscan(v, &p.ch)
		p.ch, p.size = clampPreview(p.ch), len(uiSizes)
	}
	x += 140
	for i, sc := range uiScales {
		label := fmt.Sprintf("%g×", sc)
		if u.Toggle(image.Rect(x, y, x+40, y+24), label, p.scale == i) {
			p.scale = i
		}
		x += 44
	}
	x += 10
	label := "Play preview"
	if u.Toggle(image.Rect(x, y, x+int(u.TextWidth(label))+20, y+24), label, p.play) {
		p.play = !p.play
		p.built = false // a fresh tree: what play changed is forgotten
	}
	w, h := p.windowSize()
	u.Text(image.Rect(x+int(u.TextWidth(label))+30, y, r.Max.X-6, y+24), fmt.Sprintf("%d×%d px, %g×  click: select · Ctrl+click: parent", w, h, uiScales[p.scale]), u.Theme.TextDim)
	return bar
}
