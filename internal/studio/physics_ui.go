package studio

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"sort"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/mefoxdev/vide-formats/phys"
	"github.com/mefoxdev/vide-formats/scene"
	"github.com/vide2d/vide-studio/internal/tdsl"
	"github.com/vide2d/vide-studio/internal/ui"
)

// Body and Collider nodes in the studio: adding, the inspector, the rule
// editor and the "Show collisions" overlay. The data model and the rules of the
// format are in internal/phys and docs/physics.md.

// ---- kinds of bodies, colors, labels ----

type bodyClass int

const (
	classStatic bodyClass = iota
	classKinematic
	classPhysics
	classCharacter
	classTrigger
)

var classColors = [...]color.RGBA{
	classStatic:    {0x4f, 0x9d, 0xff, 0xff},
	classKinematic: {0xf2, 0xa5, 0x3c, 0xff},
	classPhysics:   {0x9b, 0x6b, 0xff, 0xff},
	classCharacter: {0x5c, 0xc9, 0x6b, 0xff},
	classTrigger:   {0xf0, 0xdc, 0x4a, 0xff},
}

// bodyClassOf picks the color class of a body from its flags.
func bodyClassOf(b *phys.Body) bodyClass {
	switch {
	case b == nil:
		return classStatic
	case b.Trigger:
		return classTrigger
	case b.Script && b.Physics:
		return classCharacter
	case b.Script:
		return classKinematic
	case b.Physics:
		return classPhysics
	}
	return classStatic
}

// presetLabel is the name of the preset a body's flags make, as the studio
// shows it ("Area" of the format is "Trigger" here), or "Custom".
func presetLabel(b *phys.Body) string {
	if b == nil {
		return "Static"
	}
	switch name := b.PresetName(); name {
	case "":
		return "Custom"
	case "Area":
		return "Trigger"
	default:
		return name
	}
}

// presetNames lists the presets in the order of the add menu.
var presetNames = []string{"Static", "Kinematic", "PhysicsBody", "Character", "Trigger"}

// presetBody returns a Body with the flags of the preset label.
func presetBody(label string) *phys.Body {
	b := &phys.Body{}
	b.ApplyPreset(formatPreset(label))
	return b
}

func formatPreset(label string) string {
	if label == "Trigger" {
		return "Area"
	}
	return label
}

// nodeColor is the color of a Body or Collider in the tree and the viewport.
func nodeColor(n *scene.Node) color.RGBA {
	switch n.Kind {
	case scene.KindBody:
		return classColors[bodyClassOf(n.Body)]
	case scene.KindCollider:
		if n.Parent != nil && n.Parent.Kind == scene.KindBody {
			return classColors[bodyClassOf(n.Parent.Body)]
		}
	}
	return color.RGBA{0xe2, 0xe5, 0xec, 0xff}
}

// nodeIcon is the tree icon of a Body or Collider (WGL4 glyphs the font has).
func nodeIcon(n *scene.Node) string {
	if n.Kind == scene.KindBody {
		return "◘"
	}
	if n.Shape != nil {
		switch n.Shape.Kind {
		case phys.ShapeCircle:
			return "○"
		case phys.ShapeMask:
			return "▪"
		}
	}
	return "▫"
}

// ---- adding ----

// addBody adds a Body with the preset (a name from presetNames) under the
// selected node.
func (s *Studio) addBody(preset string) {
	p, ok := s.addParent()
	if !ok {
		return
	}
	n, err := s.addNewChild(p, len(p.Children), scene.KindBody, "Body", func(n *scene.Node) {
		n.X, n.Y = 16, 16
		n.Body.ApplyPreset(formatPreset(preset))
	})
	if err != nil {
		s.Logf("Cannot add a Body here: %v", err)
		return
	}
	s.sel = n
	s.expandTo(n)
	s.Logf("Added %s (%s)", n.Name, preset)
}

// colliderParent returns the Body a new collider goes to: the selected Body, or
// the Body of the selected Collider.
func (s *Studio) colliderParent() *scene.Node {
	n := s.sel
	if n == nil {
		return nil
	}
	if n.Kind == scene.KindCollider {
		n = n.Parent
	}
	if n != nil && n.Kind == scene.KindBody {
		return n
	}
	return nil
}

// addCollider adds a Rect or Circle collider to the selected Body. It starts
// out covering the first sprite of the body, or 16×16 pixels.
func (s *Studio) addCollider(kind phys.ShapeKind) {
	body := s.colliderParent()
	if body == nil {
		s.Logf("A collider belongs to a Body: select a Body first (+ Object → Body).")
		return
	}
	if len(body.Colliders()) >= phys.MaxColliders {
		s.Logf("A body can have at most %d colliders.", phys.MaxColliders)
		return
	}
	x, y, w, h := 0, 0, 16, 16
	for _, c := range body.Children {
		if c.HasBox() && c.Kind == scene.KindSprite {
			x, y, w, h = c.X, c.Y, c.W, c.H
			break
		}
	}
	n, err := s.addNewChild(body, len(body.Children), scene.KindCollider, "Collider", func(n *scene.Node) {
		switch kind {
		case phys.ShapeCircle:
			n.Shape = phys.NewCircle(max(1, min(w, h)/2))
			n.X, n.Y = x+w/2, y+h/2
		default:
			n.Shape = phys.NewRect(w, h)
			n.X, n.Y = x, y
		}
	})
	if err != nil {
		s.Logf("Cannot add a collider here: %v", err)
		return
	}
	s.sel = n
	s.expandTo(n)
	s.Logf("Added %s to %s", n.Name, body.Name)
}

// setShapeKind converts a collider between rect and circle keeping its
// center. A mask is made by the autocollider stage and is not editable here.
func setShapeKind(n *scene.Node, kind phys.ShapeKind) {
	sh := n.Shape
	if sh == nil || sh.Kind == kind || sh.Kind == phys.ShapeMask {
		return
	}
	switch kind {
	case phys.ShapeCircle:
		r := max(1, min(sh.W, sh.H)/2)
		n.X, n.Y = n.X+sh.W/2, n.Y+sh.H/2
		n.Shape = phys.NewCircle(r)
	case phys.ShapeRect:
		n.X, n.Y = n.X-sh.R, n.Y-sh.R
		n.Shape = phys.NewRect(2*sh.R, 2*sh.R)
	}
}

// ---- rule editor logic (no window needed) ----

// splitRule separates the "-" of a rule from the rest.
func splitRule(r string) (not bool, text string) {
	if strings.HasPrefix(r, "-") {
		return true, r[1:]
	}
	return false, r
}

// validateRuleText checks a rule as the editor shows it: the text without the
// "-" plus the toggle.
func validateRuleText(not bool, text string) error {
	if not {
		text = "-" + text
	}
	_, err := phys.ParseRule(text)
	return err
}

// setRule replaces rule i of the body with the toggle and text, refusing a
// rule that does not parse (the old one stays).
func setRule(b *phys.Body, i int, not bool, text string) error {
	if i < 0 || i >= len(b.Collide) {
		return fmt.Errorf("no rule %d", i)
	}
	if err := validateRuleText(not, text); err != nil {
		return err
	}
	if not {
		text = "-" + text
	}
	b.Collide[i] = text
	return nil
}

// addRule appends a rule if there is room.
func addRule(b *phys.Body, rule string) error {
	if len(b.Collide) >= phys.MaxCollide {
		return fmt.Errorf("a body has at most %d collision rules", phys.MaxCollide)
	}
	if _, err := phys.ParseRule(rule); err != nil {
		return err
	}
	b.Collide = append(b.Collide, rule)
	return nil
}

// ruleSuggestions returns up to limit rules that start with what was typed
// (the text without the "-"); an empty text offers the first ones.
func ruleSuggestions(typed string, objects, tags []string, limit int) []string {
	var out []string
	for _, r := range phys.Suggest(objects, tags, false, 400) {
		if r == typed || !strings.HasPrefix(r, typed) {
			continue
		}
		out = append(out, r)
		if len(out) == limit {
			break
		}
	}
	return out
}

// projTagCache remembers the tags and object names of the project for a while:
// scanning every document each frame would be wasteful.
type projTagCache struct {
	tick    int
	scene   *scene.Scene // the document the vocabulary was made for
	ok      bool
	tags    []string
	objects []string
}

// ruleVocabulary returns the object document names and the tags used in the
// project (the open document and every object document and the map).
func (s *Studio) ruleVocabulary() (objects, tags []string) {
	c := &s.projTags
	if c.ok && c.scene == s.scene && s.tick-c.tick < 30 && s.tick >= c.tick {
		return c.objects, c.tags
	}
	set := map[string]bool{}
	collect := func(sc *scene.Scene) {
		if sc == nil {
			return
		}
		sc.Root.Walk(func(n *scene.Node, _ int) {
			if n.Tag != "" {
				set[n.Tag] = true
			}
		})
	}
	collect(s.scene)
	objSet := map[string]bool{}
	for i, ref := range s.listObjects() {
		objSet[phys.ObjectName(ref)] = true
		if i < 200 {
			collect(s.refScene(ref))
		}
	}
	if s.scene.Type == scene.DocScene && s.scene.Map != "" {
		collect(s.refScene(s.scene.Map))
	}
	for t := range set {
		tags = append(tags, t)
	}
	for o := range objSet {
		objects = append(objects, o)
	}
	sort.Strings(tags)
	sort.Strings(objects)
	*c = projTagCache{tick: s.tick, scene: s.scene, ok: true, tags: tags, objects: objects}
	return objects, tags
}

// ---- inspector ----

// ruleEditorState is what the rule editor remembers between frames. Rows have
// stable keys (not indexes), so that removing one row cannot redirect an edit
// in progress in another, and field ids carry the document identity so that a
// tab switch cannot commit into another document.
type ruleEditorState struct {
	presetOpen int                      // id of the Body whose preset list is open, 0 if none
	keys       map[*scene.Node][]int    // row keys of each Body's rules, in order
	next       int                      // the next key
	errs       map[int]string           // why the last edit of a row was refused, by key
	was        map[int]bool             // the row's field had the focus in the last frame
	pending    map[*scene.Node]*newRule // "+ Rule" rows that are not part of the list yet
}

// newRule is a row added with "+ Rule" that becomes a rule when a valid text is
// committed and disappears on Escape.
type newRule struct {
	key  int
	seen bool // its field has had the focus
	err  string
}

func (r *ruleEditorState) newKey() int { r.next++; return r.next }

// rowKeys returns the keys of the rules of n, adding keys if rules appeared.
func (r *ruleEditorState) rowKeys(n *scene.Node) []int {
	if r.keys == nil {
		r.keys = map[*scene.Node][]int{}
	}
	k := r.keys[n]
	for len(k) < len(n.Body.Collide) {
		k = append(k, r.newKey())
	}
	k = k[:len(n.Body.Collide)]
	r.keys[n] = k
	return k
}

// indexOf finds the current index of the rule with the key, or -1.
func (r *ruleEditorState) indexOf(n *scene.Node, key int) int {
	for i, k := range r.rowKeys(n) {
		if k == key {
			return i
		}
	}
	return -1
}

// removeRule deletes rule i and its key together.
func (r *ruleEditorState) removeRule(n *scene.Node, i int) {
	keys := r.rowKeys(n)
	if i < 0 || i >= len(keys) {
		return
	}
	delete(r.errs, keys[i])
	delete(r.was, keys[i])
	n.Body.Collide = append(n.Body.Collide[:i], n.Body.Collide[i+1:]...)
	r.keys[n] = append(keys[:i], keys[i+1:]...)
}

// commit applies the text and the "-" toggle to the rule with the key. A refused
// edit leaves the rule as it was and remembers why (shown under the row until the
// next edit or Escape); an accepted one clears the error.
func (r *ruleEditorState) commit(n *scene.Node, key int, not bool, text string) bool {
	i := r.indexOf(n, key)
	if i < 0 {
		return false
	}
	if r.errs == nil {
		r.errs = map[int]string{}
	}
	if err := setRule(n.Body, i, not, text); err != nil {
		r.errs[key] = err.Error()
		return false
	}
	delete(r.errs, key)
	return true
}

var errRed = color.RGBA{0xff, 0x6b, 0x6b, 0xff}

// bodySection draws the preset, the flags and the rule editor of a Body.
func (s *Studio) bodySection(n *scene.Node, line func() image.Rectangle) {
	u := s.ui
	if n.Body == nil {
		n.Body = &phys.Body{}
	}
	b := n.Body
	label := func(r image.Rectangle, text string, w int) {
		u.Text(image.Rect(r.Min.X, r.Min.Y, r.Min.X+w, r.Max.Y), text, u.Theme.TextDim)
	}
	r := line()
	label(r, "Preset", 60)
	if u.Button(image.Rect(r.Min.X+62, r.Min.Y, r.Max.X, r.Max.Y), presetLabel(b)+"  ▾", true) {
		if s.ruleUI.presetOpen == n.ID {
			s.ruleUI.presetOpen = 0
		} else {
			s.ruleUI.presetOpen = n.ID
		}
	}
	if s.ruleUI.presetOpen == n.ID {
		for _, name := range presetNames {
			pr := line()
			pr = image.Rect(pr.Min.X+62, pr.Min.Y, pr.Max.X, pr.Max.Y)
			if u.Toggle(pr, name, presetLabel(b) == name) {
				b.ApplyPreset(formatPreset(name))
				s.ruleUI.presetOpen = 0
			}
		}
	}
	flag := func(text string, v *bool, hint string) {
		fr := line()
		tw := fr.Dx() - 60
		label(fr, u.FitText(text, float64(tw)), tw)
		lbl := "no"
		if *v {
			lbl = "yes"
		}
		if u.Toggle(image.Rect(fr.Max.X-56, fr.Min.Y, fr.Max.X, fr.Max.Y), lbl, *v) {
			*v = !*v
		}
	}
	flag("Script (moved by its script)", &b.Script, "")
	flag("Physics (reserved, not simulated yet)", &b.Physics, "")
	flag("Trigger (reports overlap, blocks nothing)", &b.Trigger, "")
	for _, l := range wrapText(u, bodyHint(b), float64(r.Dx())) {
		u.Text(line(), l, u.Theme.TextDim)
	}
	s.ruleEditor(n, line)
}

func bodyHint(b *phys.Body) string {
	switch bodyClassOf(b) {
	case classTrigger:
		return "Trigger: nothing is blocked; \"when touch\" in its script reports bodies that overlap it."
	case classKinematic:
		return "Kinematic: scripts move it with move / move and slide and solid bodies stop it."
	case classCharacter:
		return "Character: like Kinematic, plus physics (reserved)."
	case classPhysics:
		return "PhysicsBody: solid, affected by physics (reserved: acts like Static for now)."
	}
	return "Static: solid, does not move."
}

// ruleFieldID is the id of the text field of a rule row.
func (s *Studio) ruleFieldID(n *scene.Node, key int) string {
	return fmt.Sprintf("rule:%p:%d:%d", s.scene, n.ID, key)
}

// ruleEditor draws the collide list: one row per rule with a "-" toggle, a text
// field with suggestions below it, and a remove button. A refused edit shows
// its error under the row until the next edit or Escape.
func (s *Studio) ruleEditor(n *scene.Node, line func() image.Rectangle) {
	u := s.ui
	b := n.Body
	st := &s.ruleUI
	if st.errs == nil {
		st.errs, st.was, st.pending = map[int]string{}, map[int]bool{}, map[*scene.Node]*newRule{}
	}
	objects, tags := s.ruleVocabulary()
	hr := line()
	u.Text(image.Rect(hr.Min.X, hr.Min.Y, hr.Max.X-70, hr.Max.Y), "Collide with", u.Theme.TextDim)
	if u.Button(image.Rect(hr.Max.X-66, hr.Min.Y, hr.Max.X, hr.Max.Y), "+ Rule", len(b.Collide) < phys.MaxCollide && st.pending[n] == nil) {
		p := &newRule{key: st.newKey()}
		st.pending[n] = p
		u.FocusField(s.ruleFieldID(n, p.key), "")
	}
	if len(b.Collide) == 0 && st.pending[n] == nil {
		u.Text(line(), "no rules: collides with all", u.Theme.TextDim)
	}
	keys := append([]int(nil), st.rowKeys(n)...)
	for _, key := range keys {
		i := st.indexOf(n, key)
		if i < 0 {
			continue // removed earlier in this frame
		}
		id := s.ruleFieldID(n, key)
		not, text := splitRule(b.Collide[i])
		r := line()
		minus := image.Rect(r.Min.X, r.Min.Y, r.Min.X+26, r.Max.Y)
		del := image.Rect(r.Max.X-24, r.Min.Y, r.Max.X, r.Max.Y)
		field := image.Rect(minus.Max.X+4, r.Min.Y, del.Min.X-4, r.Max.Y)
		buf, focused := u.FieldBuffer(id)
		live := text
		if focused {
			live = buf
			if !st.was[key] { // the user is editing again
				delete(st.errs, key)
			}
		}
		if u.Toggle(minus, "-", not) {
			if st.commit(n, key, !not, text) {
				not = !not
			}
		}
		out, committed := u.Field(id, field, text, false)
		if committed {
			st.commit(n, key, not, out)
		} else if st.was[key] && !focused {
			delete(st.errs, key) // Escape: the edit was abandoned
		}
		st.was[key] = focused
		if u.Button(del, "×", true) {
			st.removeRule(n, i)
			continue
		}
		msg := ""
		if err := validateRuleText(not, live); err != nil && focused {
			msg = err.Error()
		} else if m := st.errs[key]; m != "" {
			msg = "not applied: " + m
		}
		if msg != "" {
			er := line()
			u.Text(image.Rect(er.Min.X+30, er.Min.Y, er.Max.X, er.Max.Y), u.FitText(msg, float64(er.Dx()-34)), errRed)
		}
		if focused {
			for _, sug := range ruleSuggestions(live, objects, tags, 5) {
				sr := line()
				if u.Button(image.Rect(sr.Min.X+30, sr.Min.Y, sr.Max.X, sr.Max.Y), sug, true) {
					if j := st.indexOf(n, key); j >= 0 && setRule(b, j, not, sug) == nil {
						delete(st.errs, key)
						u.FocusField(id, sug) // keep editing: "all." can get a tag
					}
				}
			}
		}
	}
	s.pendingRuleRow(n, line, objects, tags)
	for _, l := range wrapText(u, "Empty list = all. A rule with - forbids and always wins; if there is any allowing rule only those are allowed. Both bodies must allow each other to collide.", float64(hr.Dx())) {
		u.Text(line(), l, u.Theme.TextDim)
	}
}

// pendingRuleRow draws the row made by "+ Rule": it joins the list when a valid
// text is committed, and goes away on Escape or an empty commit.
func (s *Studio) pendingRuleRow(n *scene.Node, line func() image.Rectangle, objects, tags []string) {
	u, st := s.ui, &s.ruleUI
	p := st.pending[n]
	if p == nil {
		return
	}
	id := s.ruleFieldID(n, p.key)
	r := line()
	del := image.Rect(r.Max.X-24, r.Min.Y, r.Max.X, r.Max.Y)
	field := image.Rect(r.Min.X+30, r.Min.Y, del.Min.X-4, r.Max.Y)
	buf, focused := u.FieldBuffer(id)
	if focused {
		p.seen = true
	}
	out, committed := u.Field(id, field, "", false)
	switch {
	case committed && out == "":
		delete(st.pending, n)
		return
	case committed:
		not, text := splitRule(out)
		if err := validateRuleText(not, text); err != nil {
			p.err = err.Error()
		} else if err := addRule(n.Body, out); err != nil {
			p.err = err.Error()
		} else {
			delete(st.pending, n)
			return
		}
	case p.seen && !focused:
		delete(st.pending, n) // Escape
		return
	}
	if u.Button(del, "×", true) {
		delete(st.pending, n)
		return
	}
	msg := p.err
	if focused {
		if err := validateRuleText(splitRule(buf)); err != nil && buf != "" {
			msg = err.Error()
		} else {
			msg = ""
		}
	}
	if msg != "" {
		er := line()
		u.Text(image.Rect(er.Min.X+30, er.Min.Y, er.Max.X, er.Max.Y), u.FitText(msg, float64(er.Dx()-34)), errRed)
	}
	if focused {
		typed := buf
		if strings.HasPrefix(typed, "-") {
			typed = typed[1:]
		}
		for _, sug := range ruleSuggestions(typed, objects, tags, 5) {
			sr := line()
			if u.Button(image.Rect(sr.Min.X+30, sr.Min.Y, sr.Max.X, sr.Max.Y), sug, true) {
				if err := addRule(n.Body, sug); err == nil {
					delete(st.pending, n)
					return
				}
			}
		}
	}
}

// colliderSection draws the shape editor of a Collider.
func (s *Studio) colliderSection(n *scene.Node, line func() image.Rectangle, step int) {
	u := s.ui
	if n.Shape == nil {
		n.Shape = phys.NewRect(16, 16)
	}
	sh := n.Shape
	r := line()
	u.Text(image.Rect(r.Min.X, r.Min.Y, r.Min.X+60, r.Max.Y), "Shape", u.Theme.TextDim)
	x := r.Min.X + 62
	for _, k := range []struct {
		kind  phys.ShapeKind
		label string
		w     int
	}{{phys.ShapeRect, "Rect", 56}, {phys.ShapeCircle, "Circle", 64}, {phys.ShapeMask, "Mask", 56}} {
		b := image.Rect(x, r.Min.Y, x+k.w, r.Max.Y)
		x += k.w + 4
		if k.kind == phys.ShapeMask {
			u.Toggle(b, k.label, sh.Kind == phys.ShapeMask)
			continue // read-only: masks come from the autocollider stage
		}
		if sh.Kind == phys.ShapeMask {
			u.Button(b, k.label, false)
			continue
		}
		if u.Toggle(b, k.label, sh.Kind == k.kind) {
			setShapeKind(n, k.kind)
			s.touchShapes()
			sh = n.Shape
		}
	}
	switch sh.Kind {
	case phys.ShapeRect:
		s.stepper(n.ID, line(), "Width", &sh.W, step)
		s.stepper(n.ID, line(), "Height", &sh.H, step)
		sh.W, sh.H = min(max(sh.W, 1), phys.MaxRectSide), min(max(sh.H, 1), phys.MaxRectSide)
		u.Text(line(), "X, Y: top-left corner inside the body", u.Theme.TextDim)
	case phys.ShapeCircle:
		s.stepper(n.ID, line(), "Radius", &sh.R, step)
		sh.R = min(max(sh.R, 1), phys.MaxRadius)
		u.Text(line(), "X, Y: center of the circle", u.Theme.TextDim)
	case phys.ShapeMask:
		info := fmt.Sprintf("Mask %d×%d", sh.W, sh.H)
		if rects, err := phys.BakeMask(sh.Mask, sh.W, sh.H); err != nil {
			u.Text(line(), u.FitText("Bad mask: "+err.Error(), float64(r.Dx())), errRed)
		} else {
			info += fmt.Sprintf(", %d rectangles", len(rects))
		}
		u.Text(line(), info, u.Theme.Text)
		u.Text(line(), "Read-only: made by the autocollider.", u.Theme.TextDim)
	}
}

// ---- the "Show collisions" overlay ----

// colShape is the collision geometry of one Collider (or the box of a Body
// without colliders) in world coordinates.
type colShape struct {
	Body           *scene.Node
	Collider       *scene.Node     // nil for the sprite box of a body without colliders
	Prims          []phys.Prim     // world coordinates
	Box            image.Rectangle // the sprite box when there is no collider (Prims is empty)
	Class          bodyClass
	Selected       bool    // this collider (or the box of the selected body)
	BodySel        bool    // the body is selected or one of its colliders is
	Inside         bool    // part of an instance or of the map: read-only
	X0, Y0, X1, Y1 float64 // world bounds of all Prims (or of Box)
}

// shapeCache remembers the overlay shapes between frames. Computing them walks
// the whole document (and the instances and the map it shows), so they are only
// recomputed when something may have changed: input is going on, the selection,
// the document or the toggle changed, an editing function called touchShapes, or
// half a second has passed (which also catches changes made by other tabs).
type shapeCache struct {
	ok       bool
	scene    *scene.Scene
	sel      *scene.Node
	show     bool
	tick     int
	gen      int
	shapes   []colShape
	cut      bool // the walk gave up (too many objects): the overlay is incomplete
	overhang int  // colliders that stick out of their map chunk
}

const shapeCacheTicks = 30

// touchShapes tells the overlay that the document was edited.
func (s *Studio) touchShapes() { s.shapeGen++; s.uiVer++ }

// inputActive reports whether the user is doing something this frame (mouse or
// keys): edits can only happen then, apart from the explicit touchShapes calls.
func (s *Studio) inputActive() bool {
	u := s.ui
	if u == nil {
		return false
	}
	return u.Pressed || u.Down || u.Released || u.RightDown || u.MiddleDown || u.Wheel != 0 ||
		len(inpututil.AppendPressedKeys(nil)) > 0 || len(ebiten.AppendInputChars(nil)) > 0
}

// overlayShapes returns the shapes to draw this frame, from the cache when it
// is still good. With the toggle off and no Body or Collider selected it does
// nothing at all (no walk, no allocation).
func (s *Studio) overlayShapes() []colShape {
	c := &s.shapeC
	sel := s.sel
	selBody := sel != nil && (sel.Kind == scene.KindBody || sel.Kind == scene.KindCollider)
	if !s.prefs.ShowCollisions && !selBody {
		c.ok, c.shapes, c.cut, c.overhang = false, nil, false, 0
		return nil
	}
	if c.ok && c.scene == s.scene && c.sel == sel && c.show == s.prefs.ShowCollisions && c.gen == s.shapeGen &&
		s.tick >= c.tick && s.tick-c.tick < shapeCacheTicks && !s.inputActive() {
		return c.shapes
	}
	shapes := s.collisionShapes(!s.prefs.ShowCollisions)
	*c = shapeCache{ok: true, scene: s.scene, sel: sel, show: s.prefs.ShowCollisions, tick: s.tick, gen: s.shapeGen,
		shapes: shapes, cut: s.flatCut, overhang: s.overhangs}
	return shapes
}

// overlayNote is the line shown in the viewport when the overlay is incomplete
// or something in it needs attention, "" otherwise.
func (s *Studio) overlayNote() string {
	var parts []string
	if s.shapeC.cut {
		parts = append(parts, "collision overlay incomplete: too many objects")
	}
	if n := s.shapeC.overhang; n > 0 {
		parts = append(parts, fmt.Sprintf("%d collider(s) stick out of their chunk and vanish with it", n))
	}
	return strings.Join(parts, "; ")
}

// shapePrims returns the baked primitives of a shape, remembered per shape (a
// mask is not decoded or hashed again while it is unchanged).
func (s *Studio) shapePrims(sh *phys.Shape) ([]phys.Prim, error) {
	if e, ok := s.primCache[sh]; ok && e.sh == *sh {
		return e.prims, e.err
	}
	prims, err := sh.Prims()
	if s.primCache == nil || len(s.primCache) > 4096 {
		s.primCache = map[*phys.Shape]primEntry{}
	}
	s.primCache[sh] = primEntry{sh: *sh, prims: prims, err: err}
	return prims, err
}

type primEntry struct {
	sh    phys.Shape
	prims []phys.Prim
	err   error
}

// collisionShapes lists the shapes of every Body of the document (and of the
// instances and the map it shows), in draw order. With onlySelected only those
// of the selected body. It also records whether the walk was cut short and how
// many colliders overhang their map chunk (s.flatCut, s.overhangs).
func (s *Studio) collisionShapes(onlySelected bool) []colShape {
	var out []colShape
	selBody := s.sel
	if selBody != nil && selBody.Kind == scene.KindCollider {
		selBody = selBody.Parent
	}
	s.overhangs = 0
	chunkSize := s.scene.ChunkSize()
	flats := s.flatten(false)
	for _, f := range flats {
		n := f.n
		if n.Kind != scene.KindBody {
			continue
		}
		bodySel := !f.inside && n == selBody
		if onlySelected && !bodySel {
			continue
		}
		cls := bodyClassOf(n.Body)
		cols := n.Colliders()
		if len(cols) == 0 {
			if b, ok := s.bodyBox(n, f.x-n.X, f.y-n.Y, f.inside); ok {
				out = append(out, colShape{Body: n, Box: b, Class: cls, Selected: bodySel, BodySel: bodySel, Inside: f.inside,
					X0: float64(b.Min.X), Y0: float64(b.Min.Y), X1: float64(b.Max.X), Y1: float64(b.Max.Y)})
			}
			continue
		}
		for _, c := range cols {
			if c.Shape == nil {
				continue
			}
			prims, err := s.shapePrims(c.Shape)
			if err != nil {
				continue
			}
			w := make([]phys.Prim, len(prims))
			for i, p := range prims {
				w[i] = p.Shift(float64(f.x+c.X), float64(f.y+c.Y))
			}
			x0, y0, x1, y1 := primsBounds(w)
			cs := colShape{Body: n, Collider: c, Prims: w, Class: cls, Selected: !f.inside && c == s.sel,
				BodySel: bodySel, Inside: f.inside, X0: x0, Y0: y0, X1: x1, Y1: y1}
			out = append(out, cs)
			if f.chunk != nil && !f.inside && s.scene.Optimization {
				// a collider belongs to the chunk of its body's origin (docs/physics.md)
				cx0, cy0 := float64(f.chunk.X), float64(f.chunk.Y)
				if x0 < cx0 || y0 < cy0 || x1 > cx0+float64(chunkSize) || y1 > cy0+float64(chunkSize) {
					s.overhangs++
				}
			}
		}
	}
	return out
}

// bodyBox is the box a body without colliders has: the union of the boxes of
// what it holds (the runtime uses the same rule), in world coordinates.
// (ox, oy) is the world position of the body's parent.
func (s *Studio) bodyBox(n *scene.Node, ox, oy int, inside bool) (image.Rectangle, bool) {
	w := &walker{s: s, budget: 2000}
	w.node(n, ox, oy, nil, inside, nil, 0, nil)
	var u image.Rectangle
	found := false
	for _, f := range w.out {
		if f.n == n || f.w <= 0 || f.h <= 0 || f.n.Kind == scene.KindCollider || f.n.Kind == scene.KindChunk {
			continue
		}
		r := image.Rect(f.x, f.y, f.x+f.w, f.y+f.h)
		if !found {
			u, found = r, true
		} else {
			u = u.Union(r)
		}
	}
	return u, found
}

func withAlpha(c color.RGBA, a uint8) color.RGBA {
	return color.RGBA{uint8(int(c.R) * int(a) / 255), uint8(int(c.G) * int(a) / 255), uint8(int(c.B) * int(a) / 255), a}
}

// drawCollisionShapes draws the shapes: translucent fill, outline, the selected
// ones brighter, the sprite box of a body without colliders dashed.
func drawCollisionShapes(d *ebiten.Image, view image.Rectangle, ox, oy, z int, shapes []colShape) {
	sx := func(v float64) float32 { return float32(float64(ox) + v*float64(z)) }
	sy := func(v float64) float32 { return float32(float64(oy) + v*float64(z)) }
	for _, sh := range shapes {
		sb := image.Rect(int(float64(ox)+sh.X0*float64(z))-2, int(float64(oy)+sh.Y0*float64(z))-2, int(float64(ox)+sh.X1*float64(z))+2, int(float64(oy)+sh.Y1*float64(z))+2)
		if !sb.Overlaps(view) {
			continue // off screen
		}
		col := classColors[sh.Class]
		fill, line := withAlpha(col, 0x48), col
		if sh.Inside {
			fill, line = withAlpha(col, 0x28), withAlpha(col, 0xa0)
		}
		if sh.BodySel {
			fill = withAlpha(col, 0x66)
		}
		if sh.Selected {
			fill, line = withAlpha(col, 0x8c), color.RGBA{0xff, 0xff, 0xff, 0xff}
		}
		if len(sh.Prims) == 0 {
			dashedRect(d, sh.Box.Min.X*z+ox, sh.Box.Min.Y*z+oy, sh.Box.Max.X*z+ox, sh.Box.Max.Y*z+oy, line)
			continue
		}
		for _, p := range sh.Prims {
			if p.Kind == phys.PrimCircle {
				vector.FillCircle(d, sx(p.CX), sy(p.CY), float32(p.R*float64(z)), fill, true)
				vector.StrokeCircle(d, sx(p.CX), sy(p.CY), float32(p.R*float64(z)), 1.5, line, true)
				continue
			}
			x0, y0, x1, y1 := sx(p.X0), sy(p.Y0), sx(p.X1), sy(p.Y1)
			if int(x1) < view.Min.X || int(x0) > view.Max.X || int(y1) < view.Min.Y || int(y0) > view.Max.Y {
				continue
			}
			vector.FillRect(d, x0, y0, x1-x0, y1-y0, fill, false)
		}
		// outline of the whole collider (a mask is many rectangles: only its bounds)
		if len(sh.Prims) == 1 && sh.Prims[0].Kind == phys.PrimRect || len(sh.Prims) > 1 {
			bx0, by0, bx1, by1 := primsBounds(sh.Prims)
			vector.StrokeRect(d, sx(bx0)+.5, sy(by0)+.5, sx(bx1)-sx(bx0)-1, sy(by1)-sy(by0)-1, 1.5, line, false)
		}
	}
}

func primsBounds(ps []phys.Prim) (x0, y0, x1, y1 float64) {
	x0, y0, x1, y1 = math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, p := range ps {
		a, b, c, e := p.Bounds()
		x0, y0, x1, y1 = math.Min(x0, a), math.Min(y0, b), math.Max(x1, c), math.Max(y1, e)
	}
	return
}

// dashedRect draws a 1px dashed rectangle outline (screen coordinates).
func dashedRect(d *ebiten.Image, x0, y0, x1, y1 int, col color.RGBA) {
	const dash, gap = 5, 3
	for x := x0; x < x1; x += dash + gap {
		e := min(x+dash, x1)
		ui.FillRect(d, image.Rect(x, y0, e, y0+1), col)
		ui.FillRect(d, image.Rect(x, y1-1, e, y1), col)
	}
	for y := y0; y < y1; y += dash + gap {
		e := min(y+dash, y1)
		ui.FillRect(d, image.Rect(x0, y, x0+1, e), col)
		ui.FillRect(d, image.Rect(x1-1, y, x1, e), col)
	}
}

// colliderPickable reports whether a click in the viewport may select the
// collider: when collisions are shown, or when its body (or it) is selected.
func (s *Studio) colliderPickable(c *scene.Node) bool {
	if s.prefs.ShowCollisions {
		return true
	}
	return s.sel != nil && (s.sel == c || s.sel == c.Parent)
}

type colliderHitKind int

const (
	hitNone colliderHitKind = iota
	hitInside
	hitOutline
)

// colliderHit tests a world point (px, py) against the real shape of the
// collider drawn as f: a circle is a circle, a mask its rectangles, and the
// outline is the band of width tol around the shape's edge. For anything but a
// circle the outline is the edge of the bounding box.
func colliderHit(f flat, px, py, tol float64) colliderHitKind {
	sh := f.n.Shape
	if sh == nil {
		return hitNone
	}
	if sh.Kind == phys.ShapeCircle {
		cx, cy := float64(f.x)+float64(f.w)/2, float64(f.y)+float64(f.h)/2
		d := math.Hypot(px-cx, py-cy)
		r := float64(sh.R)
		switch {
		case math.Abs(d-r) <= tol:
			return hitOutline
		case d < r:
			return hitInside
		}
		return hitNone
	}
	x0, y0, x1, y1 := float64(f.x), float64(f.y), float64(f.x+f.w), float64(f.y+f.h)
	if px < x0-tol || px > x1+tol || py < y0-tol || py > y1+tol {
		return hitNone
	}
	nearEdge := px < x0+tol || px > x1-tol || py < y0+tol || py > y1-tol
	if nearEdge && x1-x0 > 2*tol && y1-y0 > 2*tol { // a tiny box is all edge: it counts as inside
		return hitOutline
	}
	if px < x0 || px >= x1 || py < y0 || py >= y1 {
		return hitNone
	}
	if sh.Kind == phys.ShapeMask { // inside only where the mask is solid
		prims, err := sh.Prims()
		if err != nil {
			return hitNone
		}
		ox, oy := px-x0, py-y0
		for _, p := range prims {
			if ox >= p.X0 && ox < p.X1 && oy >= p.Y0 && oy < p.Y1 {
				return hitInside
			}
		}
		return hitNone
	}
	return hitInside
}

var (
	warnYellow     = color.RGBA{0xf0, 0xdc, 0x4a, 0xff}
	warnYellowSoft = color.RGBA{0xe6, 0xd6, 0x7a, 0xff}
)

// diagColor is the squiggle color of a diagnostic: red for an error, yellow
// for a warning (the script still runs).
func diagColor(e *tdsl.Error) color.RGBA {
	if e.Warning {
		return warnYellow
	}
	return color.RGBA{0xff, 0x6b, 0x6b, 0xff}
}

func diagCounts(diag []*tdsl.Error) (errs, warns int) {
	for _, e := range diag {
		if e.Warning {
			warns++
		} else {
			errs++
		}
	}
	return
}

// triggerOnlyScript reports whether every node of the open document and of
// the object documents and the map that uses script rel is a trigger Body: only
// then is the text of "when touch" in it a collision rule (tdsl.Env.TouchIsRule;
// the runtime computes it the same way).
func (s *Studio) triggerOnlyScript(rel string) bool {
	used, other := false, false
	scan := func(sc *scene.Scene) {
		if sc == nil {
			return
		}
		sc.Root.Walk(func(n *scene.Node, _ int) {
			if n.Script != rel || rel == "" {
				return
			}
			if n.Kind == scene.KindBody && n.Body != nil && n.Body.Trigger {
				used = true
			} else {
				other = true
			}
		})
	}
	scan(s.scene)
	for i, ref := range s.listObjects() {
		if i >= 200 {
			break
		}
		if sc := s.refScene(ref); sc != s.scene {
			scan(sc)
		}
	}
	if s.scene.Type == scene.DocScene && s.scene.Map != "" {
		scan(s.refScene(s.scene.Map))
	}
	return used && !other
}

// envSignature is a cheap fingerprint of what the checker and the completer
// learn from the scene tree: names, tags, scripts, templates, and which bodies
// are triggers. When it changes the script environment is rebuilt.
func (s *Studio) envSignature() uint64 {
	h := uint64(14695981039346656037)
	mix := func(str string) {
		for i := 0; i < len(str); i++ {
			h = (h ^ uint64(str[i])) * 1099511628211
		}
		h = (h ^ 0xff) * 1099511628211
	}
	s.scene.Root.Walk(func(n *scene.Node, _ int) {
		mix(n.Name)
		mix(n.Tag)
		mix(n.Script)
		mix(string(n.Kind))
		if n.Template {
			mix("T")
		}
		if n.Body != nil && n.Body.Trigger {
			mix("trigger")
		}
	})
	return h
}

// ---- objects based on any node ----

// objectBases are the choices of "Based on" when a new object is made: what the
// root node of the object is. "Node" is the plain group; the Body presets make
// the root a Body, and every instance of the object then is that body.
//
// The UI bases keep a plain Node root and add a Canvas (and a Panel) to it: the
// format does not allow a UI node as the root of a document (CheckUI wants a
// Canvas under a plain Node), so an object "based on UI" is a Node whose first
// child is the Canvas.
var objectBases = []string{"Node", "Sprite", "Text", "Static", "Kinematic", "PhysicsBody", "Character", "Trigger", baseUIScreen, baseUIWindow}

// The UI bases of a new object.
const (
	baseUIScreen = "UIScreen" // Node + Canvas
	baseUIWindow = "UIWindow" // Node + Canvas + Panel (a window in the middle)
)

// objectBaseLabel is how a base is shown.
func objectBaseLabel(base string) string {
	switch base {
	case "Node":
		return "Node (plain)"
	case "Sprite", "Text":
		return base
	case baseUIScreen:
		return "UI · Screen (Canvas)"
	case baseUIWindow:
		return "UI · Window (Canvas + Panel)"
	}
	return "Body · " + base
}

// applyObjectBase makes the root of the new object document the base node. A
// Body base gets a rect collider so that it works at once; a Sprite gets a
// color and a 16×16 box; a Text a short label.
func applyObjectBase(sc *scene.Scene, base string) error {
	r := sc.Root
	switch base {
	case "", "Node":
		return nil
	case baseUIScreen, baseUIWindow:
		c := sc.Add(nil, scene.KindCanvas, "UI")
		if base == baseUIWindow {
			p := sc.Add(c, scene.KindPanel, "Window")
			p.UI.Anchors = [4]float64{0.5, 0.5, 0.5, 0.5}
			p.UI.Offsets = [4]float64{-160, -100, 160, 100}
		}
		return nil
	case "Sprite":
		r.Kind, r.W, r.H = scene.KindSprite, 16, 16
		r.Color = palette[4]
	case "Text":
		r.Kind, r.W, r.H, r.Text, r.FontSize = scene.KindText, 100, 14, "Text", 10
		r.Color = color.RGBA{0xe2, 0xe5, 0xec, 0xff}
	default:
		found := false
		for _, name := range presetNames {
			found = found || name == base
		}
		if !found {
			return fmt.Errorf("unknown base %q", base)
		}
		r.Kind = scene.KindBody
		r.Body = presetBody(base)
		c := sc.Add(r, scene.KindCollider, "Collider")
		c.Shape = phys.NewRect(16, 16)
	}
	return nil
}
