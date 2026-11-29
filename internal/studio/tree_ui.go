package studio

import (
	"fmt"
	"image"
	"image/color"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/mefoxdev/vide-formats/projfs"
	"github.com/mefoxdev/vide-formats/scene"
	"github.com/vide2d/vide-studio/internal/ui"
)

const (
	treeDragSlop = 6  // pixels the mouse must move with the button down before a drag starts
	treeIndentW  = 16 // indent per level
	treeEdgeZone = 22 // pixels at the top and bottom of the tree where a drag scrolls it
	treeRenameID = "treename"

	// Times are real time, not frames, so they do not depend on the tick rate.
	treeExpandAfter  = 600 * time.Millisecond // over a collapsed node before it opens
	treeDoubleClick  = 400 * time.Millisecond
	treeConfirmDel   = 3 * time.Second // a second Delete within this confirms a big delete
	treeEdgeSpeed    = 150.0           // px/s at the edge of the zone; faster deeper into it
	treeEdgeSpeedMax = 900.0
	treeBigDelete    = 20 // nodes: deleting a subtree with more asks for confirmation
)

var colDropBad = color.RGBA{0xff, 0x6b, 0x6b, 0xff}

// treeState is the state of the scene tree panel that is not in the document:
// which nodes are collapsed, the rows of the last frame, a drag in progress,
// the inline rename and the context menu.
type treeState struct {
	collapsed map[*scene.Node]bool // of the current document (kept in the document while it is in the background)
	rows      []treeRow            // the rows on screen in the last frame
	total     int                  // all visible rows
	rect      image.Rectangle      // the list area of the last frame; empty if the panel is not shown
	drawn     bool                 // the panel was drawn in the current frame
	focus     bool                 // the last click was in the tree: its shortcuts are active

	press     *scene.Node // node pressed, a candidate for dragging
	pressAt   image.Point
	drag      *scene.Node // node being dragged (the drag has started)
	cancelled bool        // Escape was pressed: ignore the rest of this press
	target    dropTarget  // the target of the last frame (feedback only: a drop recomputes it)

	hover      *scene.Node // collapsed node the drag is over, and since when
	hoverSince time.Time
	scrollAt   time.Time // last time the drag scrolled the list
	scrollFrac float64

	lastClick  time.Time
	lastClickN *scene.Node

	renaming   *scene.Node
	renameAge  int
	renameSeen bool

	confirm   *scene.Node // a big delete waiting for a second Delete
	confirmAt time.Time

	// caches that live while something is dragged
	dragH     *int
	dragHFor  *scene.Node
	instCache map[string]bool // canInstance answers

	clock func() time.Time // time.Now unless a test sets it
	ctx   treeCtx
}

func (t *treeState) now() time.Time {
	if t.clock != nil {
		return t.clock()
	}
	return time.Now()
}

type treeCtx struct {
	open, fresh bool
	at          image.Point
	n           *scene.Node
}

// beginFrame runs before the panels of a frame. A drag, a rename or a menu
// does not survive the window losing the focus or the panel not being drawn
// for a frame (it was closed, docked elsewhere or hidden).
func (t *treeState) beginFrame(windowFocused bool) {
	if !windowFocused || !t.drawn {
		t.cancel()
	}
	t.drawn = false
	t.rect, t.rows = image.Rectangle{}, nil
}

// cancelTransient drops a drag in progress, a rename and what depends on the
// last click. The collapsed branches stay: they belong to the document.
func (t *treeState) cancelTransient() {
	t.press, t.drag, t.cancelled, t.hover = nil, nil, false, nil
	t.target = dropTarget{}
	t.renaming = nil
	t.lastClickN = nil
	t.confirm = nil
	t.dragH, t.dragHFor = nil, nil
}

// cancel is cancelTransient plus the context menu and the keyboard focus: used
// when the document under the panel changes or the window loses the focus.
func (t *treeState) cancel() {
	t.cancelTransient()
	t.ctx = treeCtx{}
	t.focus = false
}

// frameStart is called by the studio before the panels of each frame.
func (s *Studio) treeFrameStart() {
	t := &s.tree
	t.beginFrame(ebiten.IsFocused())
	if t.drag != nil || s.proj.drag {
		if t.instCache == nil {
			t.instCache = map[string]bool{}
		}
	} else {
		t.instCache, t.dragH, t.dragHFor = nil, nil, nil
	}
	if s.menu.open || s.dlg.open { // another modal: the tree's own menu and drags end
		t.cancel()
	} else if s.modalOpen() {
		t.cancelTransient()
	}
}

func (s *Studio) treePanel(r image.Rectangle) {
	u, t := s.ui, &s.tree
	t.drawn = true
	foot := s.objectFooter(r)
	c := image.Rect(r.Min.X, r.Min.Y, r.Max.X, foot.Min.Y)
	if u.Hover(c) && u.Wheel != 0 {
		s.treeScroll -= int(u.Wheel * 3 * rowH / 2)
	}
	if t.collapsed == nil {
		t.collapsed = map[*scene.Node]bool{}
	}
	// only the rows on screen are built; row i is at c.Min.Y+4+i*rowH-scroll
	window := func() ([]treeRow, int) {
		from := max(0, (s.treeScroll-4)/rowH-1)
		to := (s.treeScroll-4+c.Dy())/rowH + 2
		return treeRowsWindow(s.scene.Root, t.collapsed, c.Min.X, c.Max.X, c.Min.Y+4-s.treeScroll, from, to)
	}
	rows, total := window()
	if clamped := min(max(s.treeScroll, 0), max(0, total*rowH-c.Dy()+8)); clamped != s.treeScroll {
		s.treeScroll = clamped
		rows, total = window()
	}
	t.rect, t.rows, t.total = c, rows, total
	if u.Pressed {
		t.focus = u.Hover(c)
	}
	dragging := t.drag != nil
	t.renameSeen = false

	for _, row := range rows {
		n := row.n
		rr := row.rect
		if rr.Max.Y < c.Min.Y || rr.Min.Y > c.Max.Y {
			continue
		}
		vis := rr.Intersect(c)
		x0 := rr.Min.X + 8 + row.depth*treeIndentW
		hover := u.Hover(vis) && !dragging
		if hover && u.Pressed && n != t.renaming {
			if len(n.Children) > 0 && image.Pt(u.MX, u.MY).In(image.Rect(x0-4, rr.Min.Y, x0+treeIndentW, rr.Max.Y)) {
				t.collapsed[n] = !t.collapsed[n] // the arrow
			} else {
				s.sel = n
				t.press, t.pressAt = n, image.Pt(u.MX, u.MY)
				if now := t.now(); t.lastClickN == n && now.Sub(t.lastClick) < treeDoubleClick {
					s.startRename(n)
					t.press = nil // a double-click renames; it never starts a drag
				} else {
					t.lastClick, t.lastClickN = now, n
				}
			}
		}
		if hover && u.RightPressed {
			s.sel = n
			t.ctx = treeCtx{open: true, fresh: true, at: image.Pt(u.MX, u.MY), n: n}
		}
		if n == s.sel {
			u.Fill(vis, color.RGBA{0x2f, 0x4a, 0x6e, 0xff})
		} else if hover {
			u.Fill(vis, u.Theme.PanelHead)
		}
		if len(n.Children) > 0 {
			arrow := "▼"
			if t.collapsed[n] {
				arrow = "►"
			}
			s.clippedText(c, image.Rect(x0, rr.Min.Y, x0+treeIndentW, rr.Max.Y), arrow, u.Theme.TextDim)
		}
		tr := image.Rect(x0+treeIndentW-2, rr.Min.Y, rr.Max.X, rr.Max.Y)
		if n == t.renaming {
			s.renameRow(n, image.Rect(tr.Min.X, rr.Min.Y+1, rr.Max.X-6, rr.Max.Y-1))
			continue
		}
		label, textCol := treeLabel(s, n)
		s.clippedText(c, tr, label, textCol)
	}
	if t.renaming != nil && !t.renameSeen {
		s.endRenameOffscreen() // its row was scrolled out: apply what was typed
	}

	s.treeDragUpdate(rows)
	s.treeKeys(rows)
	s.drawTreeDrag()
}

// treeLabel is the text and color of a node's row.
func treeLabel(s *Studio, n *scene.Node) (string, color.RGBA) {
	u := s.ui
	icon := "◦"
	switch n.Kind {
	case scene.KindSprite:
		icon = "■"
	case scene.KindText:
		icon = "T"
	case scene.KindInstance:
		icon = "●"
	case scene.KindChunk:
		icon = "□"
	case scene.KindBody, scene.KindCollider:
		icon = nodeIcon(n)
	}
	textCol := u.Theme.Text
	if ic, col, ok := uiIcon(n.Kind); ok {
		icon, textCol = ic, col
	}
	label := fmt.Sprintf("%s %s%s", icon, n.Name, marks(n))
	if scene.IsUIKind(n.Kind) {
		label += "  · " + string(n.Kind)
		if n.UI != nil && n.UI.Text != "" && n.Kind != scene.KindCanvas {
			label += " “" + oneLine(n.UI.Text, 24) + "”"
		}
	}
	switch n.Kind {
	case scene.KindInstance:
		label += "  → " + baseNoExt(n.Ref)
	case scene.KindBody:
		label += "  · " + presetLabel(n.Body)
		textCol = nodeColor(n)
	case scene.KindCollider:
		textCol = nodeColor(n)
		if n.Shape != nil {
			label += "  · " + string(n.Shape.Kind)
		}
	}
	return label, textCol
}

// ---- rename ----

// startRename begins editing the name of n in place.
func (s *Studio) startRename(n *scene.Node) {
	t := &s.tree
	if n == nil || !s.inTree(n) {
		return
	}
	t.renaming, t.renameAge = n, 0
	s.ui.FocusField(treeRenameID, n.Name)
	s.treeReveal(n)
}

// renameRow draws the name field of the row being renamed and applies it.
func (s *Studio) renameRow(n *scene.Node, r image.Rectangle) {
	u, t := s.ui, &s.tree
	t.renameSeen = true
	t.renameAge++
	v, done := u.Field(treeRenameID, r, n.Name, false)
	switch {
	case done:
		old := n.Name
		got, err := s.renameNode(n, v)
		switch {
		case err != nil:
			s.Logf("Cannot rename %s: %v", old, err)
		case got != old:
			s.Logf("Renamed %s to %s", old, got)
		}
		t.renaming = nil
	case t.renameAge > 2 && !u.Focused():
		t.renaming = nil // Escape or focus went elsewhere
	}
}

// endRenameOffscreen finishes a rename whose row is no longer on screen
// (scrolled away, branch collapsed): the text typed so far is applied, as if
// the user had clicked elsewhere; nothing is dropped silently.
func (s *Studio) endRenameOffscreen() {
	t := &s.tree
	n := t.renaming
	t.renaming = nil
	v, ok := s.ui.FieldBuffer(treeRenameID)
	if !ok || t.renameAge < 3 {
		return
	}
	old := n.Name
	got, err := s.renameNode(n, v)
	switch {
	case err != nil:
		s.Logf("Cannot rename %s: %v", old, err)
	case got != old:
		s.Logf("Renamed %s to %s (its row went out of view)", old, got)
	}
}

// treeReveal scrolls the tree so that the row of n is visible (opening
// collapsed parents).
func (s *Studio) treeReveal(n *scene.Node) {
	s.expandTo(n)
	t := &s.tree
	i := treeRowIndex(s.scene.Root, t.collapsed, n)
	view := t.rect.Dy()
	if i < 0 || view <= 0 {
		return
	}
	top, bottom := 4+i*rowH, 4+(i+1)*rowH
	if top < s.treeScroll+4 {
		s.treeScroll = max(top-4, 0)
	} else if bottom > s.treeScroll+view-4 {
		s.treeScroll = bottom - view + 4
	}
}

// expandTo opens every collapsed ancestor of n.
func (s *Studio) expandTo(n *scene.Node) {
	for p := n.Parent; p != nil; p = p.Parent {
		delete(s.tree.collapsed, p)
	}
}

// ---- drag and drop ----

// nodeTarget is the drop target of dragging node n with the mouse at p.
func (s *Studio) nodeTarget(rows []treeRow, p image.Point, n *scene.Node) dropTarget {
	if !p.In(s.tree.rect) {
		return dropTarget{}
	}
	return computeDrop(rows, p, n, false, func(parent *scene.Node, _ int, _ bool) error { return s.checkMove(n, parent) })
}

// treeDragUpdate runs the drag of a tree node: it starts after the mouse moved
// treeDragSlop pixels with the button down (never while a name is being
// edited), shows the drop target every frame, and on release moves the node to
// the target of the release position. Escape cancels; releasing outside the
// tree does nothing.
func (s *Studio) treeDragUpdate(rows []treeRow) {
	u, t := s.ui, &s.tree
	if t.press == nil {
		return
	}
	p := image.Pt(u.MX, u.MY)
	if !u.Down {
		n, active := t.drag, t.drag != nil
		var tg dropTarget
		if active {
			tg = s.nodeTarget(rows, p, n) // where the mouse is now, not where it was a frame ago
		}
		t.press, t.drag, t.cancelled, t.hover = nil, nil, false, nil
		t.target, t.dragH, t.dragHFor = dropTarget{}, nil, nil
		if active {
			s.finishNodeDrop(n, tg)
		}
		return
	}
	if t.cancelled {
		return
	}
	if t.drag == nil {
		if t.renaming != nil || abs(u.MX-t.pressAt.X)+abs(u.MY-t.pressAt.Y) <= treeDragSlop || t.press.Parent == nil || !s.inTree(t.press) {
			return // a click, a rename in progress, or the root, which cannot be dragged
		}
		t.drag = t.press
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		t.drag, t.cancelled, t.hover, t.target = nil, true, nil, dropTarget{}
		t.dragH, t.dragHFor = nil, nil
		return
	}
	t.target = s.nodeTarget(rows, p, t.drag)
	s.treeDragFeedback(t.target, p)
}

// finishNodeDrop performs the move a drag ended with.
func (s *Studio) finishNodeDrop(n *scene.Node, tg dropTarget) {
	switch {
	case tg.Kind == dropNone || tg.Noop:
		return
	case tg.Err != nil:
		s.Logf("Cannot move %s: %v", n.Name, tg.Err)
		return
	}
	old := n.Name
	if err := s.moveNode(n, tg.Parent, tg.Index); err != nil {
		s.Logf("Cannot move %s: %v", old, err)
		return
	}
	delete(s.tree.collapsed, tg.Parent)
	s.sel = n
	if n.Name != old {
		s.Logf("Moved %s into %s (renamed to %s: the name was taken)", old, tg.Parent.Name, n.Name)
	} else {
		s.Logf("Moved %s into %s", n.Name, tg.Parent.Name)
	}
}

// treeDragFeedback does what is common to every drag over the tree (a node, a
// file): scrolls near the edges and opens a collapsed node the mouse rests on.
func (s *Studio) treeDragFeedback(tg dropTarget, p image.Point) {
	t := &s.tree
	now := t.now()
	dt := now.Sub(t.scrollAt).Seconds()
	if t.scrollAt.IsZero() || dt > 0.1 {
		dt = 0.016 // first frame of a drag, or a stall
	}
	t.scrollAt = now
	if p.X >= t.rect.Min.X && p.X < t.rect.Max.X {
		dir, depth := 0, 0.0
		switch top, bot := p.Y-t.rect.Min.Y, t.rect.Max.Y-p.Y; {
		case top < treeEdgeZone && top > -treeEdgeZone:
			dir, depth = -1, float64(treeEdgeZone-top)/treeEdgeZone
		case bot < treeEdgeZone && bot > -treeEdgeZone:
			dir, depth = 1, float64(treeEdgeZone-bot)/treeEdgeZone
		}
		if dir != 0 {
			t.scrollFrac += float64(dir) * (treeEdgeSpeed + (treeEdgeSpeedMax-treeEdgeSpeed)*min(depth, 1)) * dt
			step := int(t.scrollFrac)
			t.scrollFrac -= float64(step)
			s.treeScroll += step
		}
	}
	var over *scene.Node
	if tg.Kind == dropInto && tg.Row >= 0 && tg.Row < len(t.rows) {
		if n := t.rows[tg.Row].n; len(n.Children) > 0 && t.collapsed[n] {
			over = n
		}
	}
	switch {
	case over == nil:
		t.hover = nil
	case over != t.hover:
		t.hover, t.hoverSince = over, now
	case now.Sub(t.hoverSince) >= treeExpandAfter:
		delete(t.collapsed, over)
		t.hover = nil
	}
}

// drawTreeDrag draws the indicator and the label of the node drag in progress.
func (s *Studio) drawTreeDrag() {
	t := &s.tree
	if t.drag == nil {
		return
	}
	u := s.ui
	text := ""
	switch {
	case t.target.Err != nil:
		text = t.target.Err.Error()
	case t.target.Valid():
		text = dropLabel("Move", t.target, t.rows)
	}
	s.drawDropIndicator(t.target)
	s.drawDropTip(image.Pt(u.MX, u.MY), t.drag.Name, text, t.target.Err != nil)
}

// drawDropIndicator draws where a drop would land: a line between rows (a
// sibling at that place), or a frame around a row (a child of it). Blue is a
// valid drop, red a refused one, grey one that changes nothing.
func (s *Studio) drawDropIndicator(tg dropTarget) {
	t := &s.tree
	if tg.Kind == dropNone || tg.Row < 0 || tg.Row >= len(t.rows) {
		return
	}
	u := s.ui
	col := u.Theme.Accent
	switch {
	case tg.Err != nil:
		col = colDropBad
	case tg.Noop:
		col = u.Theme.TextDim
	}
	row := t.rows[tg.Row]
	clip := t.rect
	x0 := row.rect.Min.X + 8 + row.depth*treeIndentW
	u.Emit(func(d *ebiten.Image) {
		sub := d.SubImage(clip).(*ebiten.Image)
		switch tg.Kind {
		case dropInto:
			fill := color.RGBA{col.R, col.G, col.B, 0x38}
			ui.FillRect(sub, row.rect, fill)
			ui.StrokeRect(sub, row.rect.Inset(1), col)
		default:
			y, x := row.rect.Min.Y, x0
			switch tg.Kind {
			case dropAfter:
				y = row.rect.Max.Y
			case dropFirst:
				y, x = row.rect.Max.Y, x0+treeIndentW
			}
			ui.FillRect(sub, image.Rect(x, y-1, row.rect.Max.X-4, y+1), col)
			ui.FillRect(sub, image.Rect(x-3, y-3, x+3, y+3), col)
		}
	})
}

// drawDropTip draws a small label next to the mouse: ghost (what is dragged,
// may be empty) and text (what the drop does, or why it is refused).
func (s *Studio) drawDropTip(p image.Point, ghost, text string, bad bool) {
	u := s.ui
	y := p.Y + 10
	box := func(label string, col color.RGBA) {
		w := int(u.TextWidth(label)) + 16
		x := min(p.X+10, s.w-w-4)
		g := image.Rect(x, y, x+w, y+22)
		y += 24
		u.Emit(func(d *ebiten.Image) {
			ui.FillRect(d, g, u.Theme.PanelHead)
			ui.StrokeRect(d, g, col)
			u.DrawText(d, label, float64(g.Min.X+8), float64(g.Min.Y+3), col)
		})
	}
	if ghost != "" {
		box(ghost, u.Theme.Text)
	}
	if text != "" {
		col := u.Theme.Accent
		if bad {
			col = colDropBad
		}
		box(text, col)
	}
}

// fileTarget computes where a project file dragged to p would go, and why not.
func (s *Studio) fileTarget(rel string, kind projfs.Kind, p image.Point) (dropTarget, fileDrop, string) {
	alt := ebiten.IsKeyPressed(ebiten.KeyAlt) // on the middle of a Sprite row: add as a child instead of replacing the texture
	t := &s.tree
	tg := computeDrop(t.rows, p, nil, ontoOnly(kind), nil)
	if tg.Kind == dropNone {
		return tg, fileDrop{}, ""
	}
	f := s.dropOnTree(rel, kind, tg, alt)
	what, err := s.planFile(f)
	tg.Err = err
	return tg, f, what
}

// hoverFileOnTree shows a file drag over the tree: the indicator and a tip.
func (s *Studio) hoverFileOnTree(rel string, kind projfs.Kind, p image.Point) {
	tg, f, what := s.fileTarget(rel, kind, p)
	s.treeDragFeedback(tg, p)
	s.drawDropIndicator(tg)
	text := ""
	switch {
	case tg.Err != nil:
		text = tg.Err.Error()
	case f.onto != nil:
		text = what
	default:
		text = dropLabel(what, tg, s.tree.rows)
	}
	// the project panel draws the file's own label at the cursor
	s.drawDropTip(image.Pt(p.X, p.Y+26), "", text, tg.Err != nil)
}

// dropFileOnTree applies a file released over the tree.
func (s *Studio) dropFileOnTree(rel string, kind projfs.Kind, p image.Point) {
	tg, f, _ := s.fileTarget(rel, kind, p)
	if tg.Kind == dropNone {
		return
	}
	if tg.Err != nil {
		s.Logf("Cannot place %s: %v", rel, tg.Err)
		return
	}
	n, err := s.placeFile(f)
	if err != nil {
		s.Logf("Cannot place %s: %v", rel, err)
		return
	}
	if f.parent != nil {
		delete(s.tree.collapsed, f.parent)
	}
	s.sel = n
	s.Logf("Placed %s: %s", rel, n.Name)
}

// ---- keyboard ----

func (s *Studio) deleteSelected() {
	n := s.sel
	if n == nil {
		return
	}
	name := n.Name
	if err := s.deleteNode(n); err != nil {
		s.Logf("Cannot delete %s: %v", name, err)
		return
	}
	s.Logf("Deleted %s", name)
}

func (s *Studio) duplicateSelected() {
	n := s.sel
	if n == nil {
		return
	}
	c, err := s.duplicateNode(n)
	if err != nil {
		s.Logf("Cannot duplicate %s: %v", n.Name, err)
		return
	}
	s.sel = c
	s.Logf("Duplicated %s as %s", n.Name, c.Name)
}

func (s *Studio) moveSelected(delta int) {
	n := s.sel
	if n == nil {
		return
	}
	if err := s.reorderNode(n, delta); err != nil {
		s.Logf("Cannot move %s: %v", n.Name, err)
	}
}

// treeKeys handles the tree's shortcuts. They are active while the mouse is
// over the tree or the last click was in it, and never while a text field (the
// inspector, the rename, VCode) or the Vimg panel has the keyboard, a drag or
// a menu is going on.
func (s *Studio) treeKeys(rows []treeRow) {
	u, t := s.ui, &s.tree
	if !(t.focus || u.Hover(t.rect)) || u.Focused() || s.vimg.focus || s.code.focus || s.modalOpen() ||
		t.drag != nil || t.press != nil || t.renaming != nil || s.sel == nil {
		return
	}
	ctrl, alt, shift := ebiten.IsKeyPressed(ebiten.KeyControl), ebiten.IsKeyPressed(ebiten.KeyAlt), ebiten.IsKeyPressed(ebiten.KeyShift)
	// Alt+arrows are taken by window managers (i3's mod key is often Alt), so
	// the order of siblings is Ctrl+Shift+Up/Down.
	switch {
	case inpututil.IsKeyJustPressed(ebiten.KeyDelete):
		s.treeDelete(rows)
	case ctrl && inpututil.IsKeyJustPressed(ebiten.KeyD):
		s.duplicateSelected()
	case ctrl && shift && ui.KeyRepeat(ebiten.KeyArrowUp):
		s.moveSelected(-1)
	case ctrl && shift && ui.KeyRepeat(ebiten.KeyArrowDown):
		s.moveSelected(1)
	case inpututil.IsKeyJustPressed(ebiten.KeyF2):
		s.startRename(s.sel)
	case !ctrl && !alt && !shift && (ui.KeyRepeat(ebiten.KeyArrowUp) || ui.KeyRepeat(ebiten.KeyArrowDown)):
		step := 1
		if ui.KeyRepeat(ebiten.KeyArrowUp) {
			step = -1
		}
		for i, r := range rows {
			if r.n == s.sel && i+step >= 0 && i+step < len(rows) {
				s.sel = rows[i+step].n
				s.treeReveal(s.sel)
				break
			}
		}
	}
}

// treeDelete is the Delete key. It acts only on a node that can be seen in the
// tree: otherwise (selected in the viewport, hidden in a collapsed branch,
// scrolled away) it scrolls to the node and does nothing, so that the user
// sees what a second press would delete. A subtree with more than treeBigDelete
// nodes or with an object instance in it asks to press Delete again.
func (s *Studio) treeDelete(rows []treeRow) {
	t := &s.tree
	n := s.sel
	seen := false
	for _, r := range rows {
		if r.n == n && r.rect.Min.Y >= t.rect.Min.Y && r.rect.Max.Y <= t.rect.Max.Y {
			seen = true
		}
	}
	if !seen {
		s.treeReveal(n)
		s.Logf("%s is not visible in the tree: showing it. Press Delete again to delete it.", n.Name)
		return
	}
	if n.Parent == nil {
		s.deleteSelected() // says why not
		return
	}
	count, inst := 0, false
	n.Walk(func(c *scene.Node, _ int) {
		count++
		inst = inst || c.Kind == scene.KindInstance
	})
	if (count > treeBigDelete || inst) && !(t.confirm == n && t.now().Sub(t.confirmAt) < treeConfirmDel) {
		t.confirm, t.confirmAt = n, t.now()
		s.Logf("Delete %s (%d node(s)%s)? Press Delete again within %d s.", n.Name, count, map[bool]string{true: ", with object instances", false: ""}[inst], int(treeConfirmDel/time.Second))
		return
	}
	t.confirm = nil
	s.deleteSelected()
}

// ---- context menu ----

func (s *Studio) treeContextMenu() {
	u, t := s.ui, &s.tree
	n := t.ctx.n
	if !s.inTree(n) {
		t.ctx = treeCtx{}
		return
	}
	notRoot := n.Parent != nil
	type entry struct {
		label   string
		enabled bool
		sep     bool
		act     func()
	}
	entries := []entry{
		{"Add child…", true, false, func() {
			s.sel = n
			a := image.Rect(t.ctx.at.X, t.ctx.at.Y, t.ctx.at.X+1, t.ctx.at.Y+1)
			s.menu = objMenu{open: true, fresh: true, anchor: a}
		}},
		{"Duplicate  Ctrl+D", notRoot && n.Kind != scene.KindChunk, true, func() { s.sel = n; s.duplicateSelected() }},
		{"Delete  Del", notRoot, false, func() { s.sel = n; s.deleteSelected() }},
		{"Rename  F2", true, false, func() { s.startRename(n) }},
		{"Move up  Ctrl+Shift+↑", notRoot && n.Index() > 0, true, func() { s.sel = n; s.moveSelected(-1) }},
		{"Move down  Ctrl+Shift+↓", notRoot && n.Index() < len(n.Parent.Children)-1, false, func() { s.sel = n; s.moveSelected(1) }},
	}
	const w = 190
	h := len(entries)*menuRowH + 8
	box := image.Rect(t.ctx.at.X, t.ctx.at.Y, t.ctx.at.X+w, t.ctx.at.Y+h)
	if box.Max.X > s.w-4 {
		box = box.Add(image.Pt(s.w-4-box.Max.X, 0))
	}
	if box.Max.Y > s.h-4 {
		box = box.Add(image.Pt(0, s.h-4-box.Max.Y))
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) || ((u.Pressed || u.RightPressed) && !t.ctx.fresh && !u.Hover(box)) {
		t.ctx = treeCtx{}
		return
	}
	u.Emit(func(d *ebiten.Image) {
		ui.FillRect(d, box, color.RGBA{0x2e, 0x32, 0x3c, 0xff})
		ui.StrokeRect(d, box, u.Theme.Accent)
	})
	y := box.Min.Y + 4
	for _, e := range entries {
		r := image.Rect(box.Min.X+2, y, box.Max.X-2, y+menuRowH)
		y += menuRowH
		hover := e.enabled && u.Hover(r)
		if hover {
			u.Fill(r, u.Theme.ButtonHover)
		}
		if e.sep {
			u.Fill(image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+1), u.Theme.Border)
		}
		col := u.Theme.Text
		if !e.enabled {
			col = u.Theme.TextDim
		}
		u.Text(image.Rect(r.Min.X+8, r.Min.Y, r.Max.X-4, r.Max.Y), u.FitText(e.label, float64(r.Dx()-16)), col)
		if hover && u.Pressed && !t.ctx.fresh {
			t.ctx = treeCtx{}
			e.act()
			return
		}
	}
}

// oneLine shortens text to one line of at most max characters.
func oneLine(text string, max int) string {
	r := []rune(text)
	for i, c := range r {
		if c == '\n' || c == '\r' || c == '\t' {
			r[i] = ' '
		}
	}
	if len(r) > max {
		return string(r[:max]) + "…"
	}
	return string(r)
}
