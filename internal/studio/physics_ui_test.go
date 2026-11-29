package studio

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mefoxdev/vide-formats/phys"
	"github.com/mefoxdev/vide-formats/project"
	"github.com/mefoxdev/vide-formats/projfs"
	"github.com/mefoxdev/vide-formats/scene"
	"github.com/vide2d/vide-studio/internal/tdsl"
)

func TestAddBodyAndColliderKeepTheInvariant(t *testing.T) {
	s := newTestStudio(t)
	s.addCollider(phys.ShapeRect) // nothing selected but the root: refused
	if len(s.scene.Root.Children) != 0 {
		t.Fatal("a collider was added outside a Body")
	}
	s.addBody("Character")
	b := s.sel
	if b.Kind != scene.KindBody || !b.Body.Script || !b.Body.Physics || b.Body.Trigger {
		t.Fatalf("Character preset: %+v", b.Body)
	}
	s.addNode(scene.KindSprite, "Look") // a sprite goes into the selected Body
	if s.sel.Parent != b {
		t.Fatal("a sprite added with a Body selected must go into the Body")
	}
	s.sel = b
	s.addCollider(phys.ShapeRect)
	c := s.sel
	if c.Kind != scene.KindCollider || c.Parent != b || c.Shape.Kind != phys.ShapeRect || c.Shape.W != 16 {
		t.Fatalf("collider: %+v", c)
	}
	// with a collider selected: another collider goes next to it, a sprite into the Body
	s.addCollider(phys.ShapeCircle)
	if s.sel.Parent != b || s.sel.Shape.Kind != phys.ShapeCircle {
		t.Fatal("second collider")
	}
	s.addNode(scene.KindNode, "Group")
	if s.sel.Parent != b {
		t.Fatal("nothing may be added inside a collider")
	}
	if err := scene.CheckBodies(s.scene.Root); err != nil {
		t.Fatal(err)
	}
	// a Trigger preset is named Area in the format
	s.sel = s.scene.Root
	s.addBody("Trigger")
	if !s.sel.Body.Trigger || presetLabel(s.sel.Body) != "Trigger" {
		t.Fatal("trigger preset")
	}
	// the data survives a save and a load
	data, err := project.Marshal(s.scene)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := project.Unmarshal(data); err != nil {
		t.Fatal(err)
	}
}

func TestBodyStructureCannotBeBroken(t *testing.T) {
	sc := scene.New("M")
	b1 := sc.Add(nil, scene.KindBody, "B1")
	b2 := sc.Add(nil, scene.KindBody, "B2")
	c := sc.Add(b1, scene.KindCollider, "C")
	n := sc.Add(nil, scene.KindNode, "N")
	sp := sc.Add(nil, scene.KindSprite, "S")
	if sc.Reparent(c, n) || sc.Reparent(c, sc.Root) {
		t.Fatal("a collider moved out of a Body")
	}
	if sc.Reparent(sp, c) || sc.Reparent(n, c) {
		t.Fatal("something moved into a collider")
	}
	if !sc.Reparent(c, b2) || c.Parent != b2 {
		t.Fatal("a collider may move to another Body")
	}
	if err := scene.CheckBodies(sc.Root); err != nil {
		t.Fatal(err)
	}
	// deleting keeps it valid
	sc.Remove(c)
	sc.Remove(b1)
	if err := scene.CheckBodies(sc.Root); err != nil {
		t.Fatal(err)
	}
	// what the checker catches
	bad := sc.Add(n, scene.KindCollider, "Bad")
	if scene.CheckBodies(sc.Root) == nil {
		t.Fatal("a collider in a Node was not noticed")
	}
	sc.Remove(bad)
	g := sc.Add(b2, scene.KindCollider, "G")
	sc.Add(g, scene.KindNode, "child")
	if scene.CheckBodies(sc.Root) == nil {
		t.Fatal("a collider with a child was not noticed")
	}
}

func TestSaveRefusesABrokenBodyTree(t *testing.T) {
	s := newTestStudio(t)
	n := s.scene.Add(nil, scene.KindNode, "N")
	s.scene.Add(n, scene.KindCollider, "Bad")
	s.stash()
	if err := s.saveDoc(s.docs[s.cur]); err == nil {
		t.Fatal("a file that cannot be loaded again was written")
	}
}

func TestShapeKindConversionKeepsTheCenter(t *testing.T) {
	sc := scene.New("M")
	b := sc.Add(nil, scene.KindBody, "B")
	c := sc.Add(b, scene.KindCollider, "C")
	c.X, c.Y, c.Shape = 10, 20, phys.NewRect(8, 6)
	setShapeKind(c, phys.ShapeCircle)
	if c.Shape.Kind != phys.ShapeCircle || c.Shape.R != 3 || c.X != 14 || c.Y != 23 {
		t.Fatalf("%+v at %d,%d", c.Shape, c.X, c.Y)
	}
	setShapeKind(c, phys.ShapeRect)
	if c.Shape.Kind != phys.ShapeRect || c.Shape.W != 6 || c.X != 11 || c.Y != 20 {
		t.Fatalf("%+v at %d,%d", c.Shape, c.X, c.Y)
	}
	m, _ := phys.NewMask([]byte{1, 1, 1, 1}, 2, 2)
	c.Shape = m
	setShapeKind(c, phys.ShapeCircle)
	if c.Shape.Kind != phys.ShapeMask {
		t.Fatal("a mask must stay read-only")
	}
}

func TestRuleEditorLogic(t *testing.T) {
	b := &phys.Body{}
	if err := addRule(b, "all"); err != nil || len(b.Collide) != 1 {
		t.Fatal(err)
	}
	if err := addRule(b, "bad."); err == nil {
		t.Fatal("a bad rule was added")
	}
	if err := setRule(b, 0, true, "coin"); err != nil || b.Collide[0] != "-coin" {
		t.Fatalf("%v %v", err, b.Collide)
	}
	for _, bad := range []string{"", "a.b.c", " x", "x."} {
		if err := setRule(b, 0, false, bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if b.Collide[0] != "-coin" {
		t.Fatal("a refused edit changed the rule")
	}
	if not, text := splitRule(b.Collide[0]); !not || text != "coin" {
		t.Fatal("splitRule")
	}
	if setRule(b, 5, false, "x") == nil {
		t.Fatal("rule out of range")
	}
	if err := validateRuleText(true, "all.enemy"); err != nil {
		t.Fatal(err)
	}
	for len(b.Collide) < phys.MaxCollide {
		b.Collide = append(b.Collide, "all")
	}
	if addRule(b, "all") == nil {
		t.Fatal("over the limit")
	}
	if err := b.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestRuleSuggestions(t *testing.T) {
	objs, tags := []string{"coin", "hero"}, []string{"enemy"}
	all := ruleSuggestions("", objs, tags, 20)
	for _, w := range []string{"all", "all.enemy", "coin", "hero", "coin.enemy"} {
		found := false
		for _, g := range all {
			found = found || g == w
		}
		if !found {
			t.Errorf("no %q in %v", w, all)
		}
	}
	if got := ruleSuggestions("all.", objs, tags, 5); len(got) != 1 || got[0] != "all.enemy" {
		t.Fatalf("%v", got)
	}
	if got := ruleSuggestions("c", objs, tags, 1); len(got) != 1 {
		t.Fatalf("limit: %v", got)
	}
	if got := ruleSuggestions("hero", objs, tags, 5); strings.Join(got, ",") != "hero.enemy" {
		t.Fatalf("%v", got)
	}
	for _, g := range ruleSuggestions("", objs, tags, 50) {
		if _, err := phys.ParseRule(g); err != nil {
			t.Errorf("suggested an invalid rule %q", g)
		}
	}
}

func TestCollisionShapesGeometry(t *testing.T) {
	s := newTestStudio(t)
	b := s.scene.Add(nil, scene.KindBody, "B")
	b.X, b.Y = 100, 50
	b.Body.ApplyPreset("Kinematic")
	r := s.scene.Add(b, scene.KindCollider, "R")
	r.X, r.Y, r.Shape = 4, 6, phys.NewRect(10, 12)
	c := s.scene.Add(b, scene.KindCollider, "C")
	c.X, c.Y, c.Shape = 20, 20, phys.NewCircle(5)
	// a body without colliders: the box of its sprite, dashed
	b2 := s.scene.Add(nil, scene.KindBody, "B2")
	b2.X, b2.Y = 200, 10
	sp := s.scene.Add(b2, scene.KindSprite, "Look")
	sp.X, sp.Y, sp.W, sp.H = 3, 4, 8, 9
	s.sel = c

	shapes := s.collisionShapes(false)
	if len(shapes) != 3 {
		t.Fatalf("%d shapes", len(shapes))
	}
	rect := shapes[0].Prims[0]
	if rect.Kind != phys.PrimRect || rect.X0 != 104 || rect.Y0 != 56 || rect.X1 != 114 || rect.Y1 != 68 {
		t.Fatalf("rect: %+v", rect)
	}
	circ := shapes[1].Prims[0]
	if circ.Kind != phys.PrimCircle || circ.CX != 120 || circ.CY != 70 || circ.R != 5 {
		t.Fatalf("circle: %+v", circ)
	}
	if shapes[0].Selected || !shapes[1].Selected || !shapes[0].BodySel || shapes[0].Class != classKinematic {
		t.Fatalf("selection or class: %+v %+v", shapes[0], shapes[1])
	}
	box := shapes[2]
	if len(box.Prims) != 0 || box.Box.Min.X != 203 || box.Box.Min.Y != 14 || box.Box.Dx() != 8 || box.Box.Dy() != 9 {
		t.Fatalf("box: %+v", box)
	}
	// only the selected body's shapes when the toggle is off
	if got := s.collisionShapes(true); len(got) != 2 {
		t.Fatalf("selected only: %d", len(got))
	}
	// moving the body moves the shapes
	b.X = 0
	if got := s.collisionShapes(false); got[0].Prims[0].X0 != 4 {
		t.Fatal("shapes do not follow the body")
	}
	// a mask is baked into rectangles in world coordinates
	m, _ := phys.NewMask([]byte{1, 0, 1, 1}, 2, 2)
	r.Shape = m
	got := s.collisionShapes(false)[0]
	if len(got.Prims) < 2 {
		t.Fatalf("mask prims: %d", len(got.Prims))
	}
	// colliders can be picked only when they are shown or their body is selected
	if !s.colliderPickable(c) {
		t.Fatal("the selected collider must be pickable")
	}
	s.sel = sp
	if s.colliderPickable(c) {
		t.Fatal("an unrelated collider must not steal clicks")
	}
	s.prefs.ShowCollisions = true
	if !s.colliderPickable(c) {
		t.Fatal("with collisions shown every collider is pickable")
	}
}

func TestCollidersAreLowestPriorityForClicks(t *testing.T) {
	s := newTestStudio(t)
	s.zoom = 4 // outline tolerance is 3 screen pixels = 0.75 world pixels
	b := s.scene.Add(nil, scene.KindBody, "B")
	b.X, b.Y = 40, 40
	c := s.scene.Add(b, scene.KindCollider, "C")
	c.Shape = phys.NewCircle(8) // center at the body's origin
	s.sel = b
	if got := s.hit(40, 40); got != c {
		t.Fatalf("nothing else there: the collider is picked, got %v", got)
	}
	// a circle is a circle: the corner of its bounding square is not it
	if got := s.hit(40+7, 40+7); got != nil {
		t.Fatalf("outside the circle: %v", got)
	}
	// a sprite in the body wins over the inside of the collider ...
	sp := s.scene.Add(b, scene.KindSprite, "Look")
	sp.X, sp.Y, sp.W, sp.H = -8, -8, 16, 16
	if got := s.hit(40, 40); got != sp {
		t.Fatalf("the sprite must win inside: %v", got)
	}
	// ... but the outline of the collider wins over the sprite
	if got := s.hit(40+8, 40); got != c {
		t.Fatalf("the outline must be pickable over the sprite: %v", got)
	}
	// and a click on the sprite's corner (outside the circle) still gets the sprite
	if got := s.hit(40-7, 40-7); got != sp {
		t.Fatalf("sprite corner: %v", got)
	}
	// with collisions off and another body selected colliders are not clickable at all
	s.sel = sp
	other := s.scene.Add(nil, scene.KindBody, "Other")
	s.sel = other
	if got := s.hit(40+7, 40); got != sp {
		t.Fatalf("an unrelated collider must not steal clicks: %v", got)
	}
	s.prefs.ShowCollisions = true
	if got := s.hit(40+8, 40); got != c {
		t.Fatalf("with collisions shown the outline is pickable: %v", got)
	}
}

func TestMaskHitUsesTheSolidPixels(t *testing.T) {
	m, _ := phys.NewMask([]byte{1, 1, 0, 0, 0, 0, 0, 0, 0, 1, 1, 1, 1, 1, 1, 1}, 4, 4)
	n := &scene.Node{Kind: scene.KindCollider, Shape: m}
	f := flat{n: n, x: 100, y: 100, w: 4, h: 4}
	if colliderHit(f, 100.5, 100.5, 0.1) != hitInside {
		t.Fatal("solid pixel")
	}
	if colliderHit(f, 102.5, 101.5, 0.1) != hitNone {
		t.Fatal("an empty pixel of the mask is not a hit")
	}
}

func TestDroppedScriptNeverReachesACollider(t *testing.T) {
	s := newTestStudio(t)
	if err := projfs.WriteFile(s.proj.dir, "scripts/a.tdsl", []byte("when start\n\tprint 1\n")); err != nil {
		t.Fatal(err)
	}
	b := s.scene.Add(nil, scene.KindBody, "B")
	c := s.scene.Add(b, scene.KindCollider, "C")
	if s.setScript(c, "scripts/a.tdsl") || c.Script != "" {
		t.Fatal("a collider got a script")
	}
	if !s.setScript(b, "scripts/a.tdsl") || b.Script == "" {
		t.Fatal("a body must accept a script")
	}
	// and the save check would have refused it anyway
	c.Script = "scripts/a.tdsl"
	if err := scene.CheckBodies(s.scene.Root); err == nil {
		t.Fatal("CheckBodies accepted a collider with a script")
	}
	c.Script, c.Tag = "", "x"
	if scene.CheckBodies(s.scene.Root) == nil {
		t.Fatal("a tag on a collider was accepted")
	}
}

func TestRuleRowsKeepTheirIdentityWhenAnotherIsDeleted(t *testing.T) {
	n := &scene.Node{Kind: scene.KindBody, Body: &phys.Body{Collide: []string{"a", "b", "c"}}}
	var st ruleEditorState
	keys := append([]int(nil), st.rowKeys(n)...)
	kb, kc := keys[1], keys[2]
	// b is being edited when row a is removed: b is still found, at its new index
	st.removeRule(n, 0)
	if i := st.indexOf(n, kb); i != 0 || n.Body.Collide[i] != "b" {
		t.Fatalf("b moved to %d: %v", i, n.Body.Collide)
	}
	if err := setRule(n.Body, st.indexOf(n, kb), false, "b2"); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(n.Body.Collide, ","); got != "b2,c" {
		t.Fatalf("the edit of b landed on another rule: %s", got)
	}
	if st.indexOf(n, kc) != 1 {
		t.Fatal("c lost its key")
	}
	if st.indexOf(n, keys[0]) != -1 {
		t.Fatal("the deleted row still has an index")
	}
	// rules added from outside get new keys; the list and the keys stay equal in length
	n.Body.Collide = append(n.Body.Collide, "d")
	if len(st.rowKeys(n)) != 3 {
		t.Fatal("keys not extended")
	}
	st.removeRule(n, 9) // out of range: nothing happens
	if len(n.Body.Collide) != 3 {
		t.Fatal("out of range delete")
	}
}

func TestRuleFieldIDsCarryTheDocument(t *testing.T) {
	s := newTestStudio(t)
	n := s.scene.Add(nil, scene.KindBody, "B")
	id1 := s.ruleFieldID(n, 1)
	other := newTestStudio(t)
	m := other.scene.Add(nil, scene.KindBody, "B")
	if m.ID == n.ID && other.ruleFieldID(m, 1) == id1 {
		t.Fatal("two documents share field ids: a tab switch could commit into the wrong one")
	}
}

func TestOverlayCache(t *testing.T) {
	s := newTestStudio(t)
	b := s.scene.Add(nil, scene.KindBody, "B")
	c := s.scene.Add(b, scene.KindCollider, "C")
	c.Shape = phys.NewRect(8, 8)
	sp := s.scene.Add(nil, scene.KindSprite, "S")
	// collisions off and no body selected: nothing is computed
	s.sel = sp
	if got := s.overlayShapes(); got != nil || s.shapeC.ok {
		t.Fatal("work was done for nothing")
	}
	if n := testing.AllocsPerRun(20, func() { s.overlayShapes() }); n != 0 {
		t.Fatalf("%v allocations per frame with the overlay off", n)
	}
	// a body selected: computed once, then served from the cache
	s.sel = b
	first := s.overlayShapes()
	if len(first) != 1 || !s.shapeC.ok {
		t.Fatal("no shapes")
	}
	if again := s.overlayShapes(); &again[0] != &first[0] {
		t.Fatal("recomputed although nothing changed")
	}
	c.X = 50 // an edit the cache cannot see ...
	if got := s.overlayShapes(); got[0].Prims[0].X0 != 0 {
		t.Fatal("expected the cached shapes")
	}
	s.touchShapes() // ... until it is told
	if got := s.overlayShapes(); got[0].Prims[0].X0 != 50 {
		t.Fatal("not refreshed after touchShapes")
	}
	c.X = 60
	s.tick += shapeCacheTicks // or half a second passes
	if got := s.overlayShapes(); got[0].Prims[0].X0 != 60 {
		t.Fatal("not refreshed after the timeout")
	}
	s.sel = nil
	s.prefs.ShowCollisions = true
	if got := s.overlayShapes(); len(got) != 1 {
		t.Fatal("all shapes with the toggle on")
	}
}

func TestOverlayNotesTruncationAndOverhang(t *testing.T) {
	s := newTestStudio(t)
	old := maxFlatItems
	defer func() { maxFlatItems = old }()
	maxFlatItems = 5
	for i := 0; i < 20; i++ {
		b := s.scene.Add(nil, scene.KindBody, "B")
		s.scene.Add(b, scene.KindCollider, "C").Shape = phys.NewRect(4, 4)
	}
	s.prefs.ShowCollisions = true
	s.overlayShapes()
	if !strings.Contains(s.overlayNote(), "incomplete") {
		t.Fatalf("no notice for a cut overlay: %q", s.overlayNote())
	}
	maxFlatItems = old
	// a map: a long collider that leaves its chunk
	m := newTestStudio(t)
	m.scene.Type, m.scene.Optimization = scene.DocMap, true
	ch := m.scene.Add(nil, scene.KindChunk, "Chunk 0,0")
	ch.X, ch.Y = m.scene.ChunkOrigin(ch)
	b := m.scene.Add(ch, scene.KindBody, "Wall")
	m.scene.Add(b, scene.KindCollider, "Long").Shape = phys.NewRect(m.scene.ChunkSize()+50, 4)
	m.prefs.ShowCollisions = true
	m.overlayShapes()
	if !strings.Contains(m.overlayNote(), "stick out of their chunk") {
		t.Fatalf("no overhang notice: %q", m.overlayNote())
	}
}

func TestInstanceBoundsOfABodyWithOnlyColliders(t *testing.T) {
	s := newTestStudio(t)
	obj := scene.New("wall")
	obj.Type = scene.DocObject
	b := obj.Add(nil, scene.KindBody, "B")
	b.X, b.Y = 4, 6
	obj.Add(b, scene.KindCollider, "C").Shape = phys.NewRect(30, 10)
	data, _ := project.Marshal(obj)
	if err := projfs.WriteFile(s.proj.dir, "game/objects/wall.vide.json", data); err != nil {
		t.Fatal(err)
	}
	x, y, w, h := s.instanceBounds("game/objects/wall.vide.json", 0, nil)
	if x != 4 || y != 6 || w != 30 || h != 10 {
		t.Fatalf("bounds %d,%d %dx%d", x, y, w, h)
	}
}

func TestEnvSignatureFollowsTriggersAndTags(t *testing.T) {
	s := newTestStudio(t)
	b := s.scene.Add(nil, scene.KindBody, "B")
	sig := s.envSignature()
	if s.envSignature() != sig {
		t.Fatal("not stable")
	}
	b.Body.Trigger = true
	if s.envSignature() == sig {
		t.Fatal("a trigger flag does not change the signature")
	}
	sig = s.envSignature()
	b.Tag = "x"
	if s.envSignature() == sig {
		t.Fatal("a tag does not change the signature")
	}
}

func TestPrefsReadIsLimited(t *testing.T) {
	path := filepath.Join(t.TempDir(), "studio.json")
	big := `{"show_collisions":true,"pad":"` + strings.Repeat("x", 10000) + `"}`
	if err := os.WriteFile(path, []byte(big), 0o644); err != nil {
		t.Fatal(err)
	}
	if loadStudioPrefs(path).ShowCollisions {
		t.Fatal("an oversized file must be ignored")
	}
}

func TestEnvIsFilledForVCode(t *testing.T) {
	s := newTestStudio(t)
	obj := scene.New("coin")
	obj.Type = scene.DocObject
	obj.Add(nil, scene.KindSprite, "S").Tag = "pickup"
	data, _ := project.Marshal(obj)
	if err := projfs.WriteFile(s.proj.dir, "game/objects/coin.vide.json", data); err != nil {
		t.Fatal(err)
	}
	zone := s.scene.Add(nil, scene.KindBody, "Zone")
	zone.Body.Trigger = true
	zone.Script = "scripts/zone.tdsl"
	solid := s.scene.Add(nil, scene.KindBody, "Wall")
	solid.Script = "scripts/shared.tdsl"
	zone2 := s.scene.Add(nil, scene.KindBody, "Zone2")
	zone2.Body.Trigger = true
	zone2.Script = "scripts/shared.tdsl"
	s.scene.Add(solid, scene.KindCollider, "ColliderName")
	s.scene.Add(nil, scene.KindSprite, "Hero").Tag = "player"
	for _, n := range []string{"zone", "shared"} {
		if err := projfs.WriteFile(s.proj.dir, "scripts/"+n+".tdsl", []byte("when start\n\tprint 1\n")); err != nil {
			t.Fatal(err)
		}
	}
	s.code.rel = "scripts/zone.tdsl"
	s.refreshCodeEnv()
	env := s.code.env
	if len(env.ObjectDocs) != 1 || env.ObjectDocs[0] != "coin" || s.code.cenv.ObjectDocs[0] != "coin" {
		t.Fatalf("ObjectDocs %v", env.ObjectDocs)
	}
	has := func(list []string, w string) bool {
		for _, x := range list {
			if x == w {
				return true
			}
		}
		return false
	}
	if !has(env.Tags, "player") || !has(env.Tags, "pickup") {
		t.Fatalf("Tags %v", env.Tags)
	}
	if has(env.Objects, "ColliderName") {
		t.Fatal("a collider is not an object of the scene")
	}
	if !env.TouchIsRule {
		t.Fatal("a script used only by trigger bodies reads touch as a rule")
	}
	s.code.rel = "scripts/shared.tdsl" // used by a solid body too
	s.refreshCodeEnv()
	if s.code.env.TouchIsRule {
		t.Fatal("a script shared with a solid body is not a trigger script")
	}
	s.code.rel = "scripts/none.tdsl"
	s.refreshCodeEnv()
	if s.code.env.TouchIsRule {
		t.Fatal("an unused script is not a trigger script")
	}
	// the checker uses it: a warning, not an error
	s.code.rel = "scripts/zone.tdsl"
	s.refreshCodeEnv()
	sc, perr := tdsl.Parse("when collide \"ghost\"\n\tprint 1\n")
	if len(perr) != 0 {
		t.Fatal(perr)
	}
	errs := tdsl.Check(sc, s.code.env)
	if len(errs) != 1 || !errs[0].Warning || diagColor(errs[0]) != warnYellow {
		t.Fatalf("%v", errs)
	}
	if e, w := diagCounts(errs); e != 0 || w != 1 {
		t.Fatal(e, w)
	}
	if e, w := diagCounts([]*tdsl.Error{{Code: "TD005"}}); e != 1 || w != 0 {
		t.Fatal("error counts")
	}
}

func TestVersionNotesAreAccurate(t *testing.T) {
	s := newTestStudio(t)
	logs := func() string { return strings.Join(s.log, "\n") }
	// v5 without bodies: saving keeps v5, nothing to say
	old := `{"version":5,"type":"object","scene":{"name":"Old","kind":"Node","children":[{"name":"S","kind":"Sprite","w":4,"h":4}]}}`
	if err := projfs.WriteFile(s.proj.dir, "game/objects/old.vide.json", []byte(old)); err != nil {
		t.Fatal(err)
	}
	s.openDoc("game/objects/old.vide.json")
	if strings.Contains(logs(), "format v") {
		t.Fatalf("noise for a document that is saved unchanged:\n%s", logs())
	}
	if err := s.saveDoc(s.docs[s.cur]); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(s.proj.dir, "game", "objects", "old.vide.json"))
	if project.FileVersion(data) != 5 {
		t.Fatalf("saved as v%d: older studios would reject it", project.FileVersion(data))
	}
	// a Body added: now the document needs v6, and the log says so on save
	s.addBody("Static")
	s.noteVersion("game/objects/old.vide.json", 5, s.scene)
	if !strings.Contains(logs(), "is format v5: saving it writes v6") {
		t.Fatalf("no note:\n%s", logs())
	}
	if err := s.saveDoc(s.docs[s.cur]); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(filepath.Join(s.proj.dir, "game", "objects", "old.vide.json"))
	if project.FileVersion(data) != 6 || !strings.Contains(logs(), "as format v6") {
		t.Fatalf("saved as v%d\n%s", project.FileVersion(data), logs())
	}
	// an older file (v4) is upgraded to v5 only, and a document loaded as an
	// instance's object says so too
	v4 := `{"version":4,"type":"object","scene":{"name":"V4","kind":"Node"}}`
	if err := projfs.WriteFile(s.proj.dir, "game/objects/v4.vide.json", []byte(v4)); err != nil {
		t.Fatal(err)
	}
	s.log = nil
	if s.refScene("game/objects/v4.vide.json") == nil {
		t.Fatal("not loaded")
	}
	if !strings.Contains(logs(), "is format v4: saving it writes v5") {
		t.Fatalf("no note for a document loaded as a reference:\n%s", logs())
	}
	s.log = nil
	s.noteVersion("x", project.Version, scene.New("x"))
	if len(s.log) != 0 {
		t.Fatal("noise for a current file")
	}
}

func TestStudioPrefsRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vide-studio", "studio.json")
	if p := loadStudioPrefs(path); p.ShowCollisions {
		t.Fatal("default must be off")
	}
	if err := saveStudioPrefsTo(path, studioPrefs{ShowCollisions: true}); err != nil {
		t.Fatal(err)
	}
	if !loadStudioPrefs(path).ShowCollisions {
		t.Fatal("not saved")
	}
	if err := os.WriteFile(path, []byte("{broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	if loadStudioPrefs(path).ShowCollisions {
		t.Fatal("a broken file means the defaults")
	}
	(&Studio{}).saveStudioPrefs() // without a window nothing is written
}

func TestBodyTreeLooks(t *testing.T) {
	b := &scene.Node{Kind: scene.KindBody, Body: &phys.Body{Script: true}}
	if nodeColor(b) != classColors[classKinematic] || nodeIcon(b) != "◘" {
		t.Fatal("body look")
	}
	c := &scene.Node{Kind: scene.KindCollider, Parent: b, Shape: phys.NewCircle(2)}
	if nodeColor(c) != nodeColor(b) || nodeIcon(c) != "○" {
		t.Fatal("collider look")
	}
	seen := map[[4]uint8]bool{}
	for _, cl := range classColors {
		seen[[4]uint8{cl.R, cl.G, cl.B, cl.A}] = true
	}
	if len(seen) != 5 {
		t.Fatal("the classes must have different colors")
	}
	for _, name := range presetNames {
		if presetLabel(presetBody(name)) != name {
			t.Errorf("preset %s", name)
		}
	}
}

func TestRefusedRuleEditsAreRememberedWithTheirReason(t *testing.T) {
	n := &scene.Node{Kind: scene.KindBody, Body: &phys.Body{Collide: []string{"a", "b", "c"}}}
	var st ruleEditorState
	keys := append([]int(nil), st.rowKeys(n)...)
	// b is edited to something invalid: it keeps its old text and the reason is kept under its key
	if st.commit(n, keys[1], false, "a.b.c") {
		t.Fatal("a bad rule was applied")
	}
	if n.Body.Collide[1] != "b" || st.errs[keys[1]] == "" {
		t.Fatalf("%v %v", n.Body.Collide, st.errs)
	}
	// the reason follows the row when another row is removed (it is not index based)
	st.removeRule(n, 0)
	if st.errs[keys[1]] == "" || st.indexOf(n, keys[1]) != 0 {
		t.Fatal("the error lost its row")
	}
	// the "-" toggle on a rule goes through the same path
	if !st.commit(n, keys[1], true, "b") || n.Body.Collide[0] != "-b" || st.errs[keys[1]] != "" {
		t.Fatalf("%v %v", n.Body.Collide, st.errs)
	}
	// a key that does not exist (the row was removed in this very frame) is ignored
	if st.commit(n, keys[0], false, "zzz") {
		t.Fatal("committed into a removed row")
	}
	if strings.Join(n.Body.Collide, ",") != "-b,c" {
		t.Fatalf("%v", n.Body.Collide)
	}
}

func TestNewObjectBasedOnAnyNode(t *testing.T) {
	type want struct {
		kind    scene.Kind
		version int
		trigger bool
		script  bool
		physics bool
	}
	cases := map[string]want{
		"Node":        {scene.KindNode, 5, false, false, false},
		"Sprite":      {scene.KindSprite, 6, false, false, false},
		"Text":        {scene.KindText, 6, false, false, false},
		"Static":      {scene.KindBody, 6, false, false, false},
		"Kinematic":   {scene.KindBody, 6, false, true, false},
		"PhysicsBody": {scene.KindBody, 6, false, false, true},
		"Character":   {scene.KindBody, 6, false, true, true},
		"Trigger":     {scene.KindBody, 6, true, false, false},
		"UIScreen":    {scene.KindNode, 7, false, false, false}, // a Node with a Canvas in it
		"UIWindow":    {scene.KindNode, 7, false, false, false},
	}
	if len(cases) != len(objectBases) {
		t.Fatal("a base is not covered")
	}
	for base, w := range cases {
		s := newTestStudio(t)
		if err := s.newDocFileBase(scene.DocObject, "Thing "+base, base); err != nil {
			t.Fatalf("%s: %v", base, err)
		}
		r := s.scene.Root // the new object is open
		if r.Kind != w.kind || s.scene.Type != scene.DocObject {
			t.Fatalf("%s: root is %s", base, r.Kind)
		}
		if w.kind == scene.KindBody {
			if r.Body == nil || r.Body.Trigger != w.trigger || r.Body.Script != w.script || r.Body.Physics != w.physics {
				t.Fatalf("%s: flags %+v", base, r.Body)
			}
			if len(r.Colliders()) != 1 {
				t.Fatalf("%s: the new body has no collider", base)
			}
		}
		if err := s.scene.CheckStructure(); err != nil {
			t.Fatalf("%s: %v", base, err)
		}
		// on disk: the right version, and it loads again with the same root
		file := filepath.Join(s.proj.dir, "game", "objects", "Thing_"+base+".vide.json")
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if project.FileVersion(data) != w.version {
			t.Errorf("%s: written as v%d, want v%d", base, project.FileVersion(data), w.version)
		}
		back, err := project.Unmarshal(data)
		if err != nil || back.Root.Kind != w.kind {
			t.Fatalf("%s: reload: %v", base, err)
		}
		// editing it and saving keeps the base
		s.sel = s.scene.Root
		s.addNode(scene.KindSprite, "Extra")
		if err := s.saveDoc(s.docs[s.cur]); err != nil {
			t.Fatalf("%s: %v", base, err)
		}
		if again, err := s.loadDoc("game/objects/Thing_" + base + ".vide.json"); err != nil || again.Root.Kind != w.kind {
			t.Fatalf("%s: after save: %v", base, err)
		}
	}
	// scenes and maps ignore the base
	s := newTestStudio(t)
	if err := s.newDocFileBase(scene.DocScene, "Sc", "Character"); err != nil || s.scene.Root.Kind != scene.KindNode {
		t.Fatalf("a scene must keep a plain root: %v", err)
	}
	if err := s.newDocFileBase(scene.DocMap, "Mp", "Sprite"); err != nil || s.scene.Root.Kind != scene.KindNode {
		t.Fatalf("a map must keep a plain root: %v", err)
	}
	if err := s.newDocFileBase(scene.DocObject, "Bad", "Nonsense"); err == nil {
		t.Fatal("an unknown base was accepted")
	}
	if objectBaseLabel("Character") != "Body · Character" || objectBaseLabel("Node") != "Node (plain)" {
		t.Fatal("labels")
	}
}

func TestInstanceOfAnObjectBasedOnABodyOrSprite(t *testing.T) {
	s := newTestStudio(t)
	if err := s.newDocFileBase(scene.DocObject, "Guard", "Character"); err != nil {
		t.Fatal(err)
	}
	if err := s.newDocFileBase(scene.DocObject, "Gem", "Sprite"); err != nil {
		t.Fatal(err)
	}
	// back in a scene: instances of both
	if err := s.newDocFileBase(scene.DocScene, "Level", ""); err != nil {
		t.Fatal(err)
	}
	s.sel = s.scene.Root
	s.addInstance("game/objects/Guard.vide.json")
	g := s.sel
	g.X, g.Y = 100, 50
	s.sel = s.scene.Root
	s.addInstance("game/objects/Gem.vide.json")
	gem := s.sel
	gem.X, gem.Y = 10, 10
	// the instance has the size of its content: the collider (16×16) and the sprite
	if _, _, w, h := s.instanceBounds("game/objects/Gem.vide.json", 0, nil); w != 16 || h != 16 {
		t.Fatalf("gem bounds %dx%d", w, h)
	}
	if _, _, w, h := s.instanceBounds("game/objects/Guard.vide.json", 0, nil); w != 16 || h != 16 {
		t.Fatalf("guard bounds %dx%d (a body with only a collider has the collider's box)", w, h)
	}
	// the collision overlay shows the body that the instance is
	s.prefs.ShowCollisions = true
	shapes := s.collisionShapes(false)
	if len(shapes) != 1 || !shapes[0].Inside || shapes[0].Prims[0].X0 != 100 || shapes[0].Prims[0].Y0 != 50 {
		t.Fatalf("shapes %+v", shapes)
	}
	// clicking the sprite-based instance selects the instance
	if got := s.hit(12, 12); got != gem {
		t.Fatalf("hit %v", got)
	}
	// and the document saves and loads
	if err := s.saveDoc(s.docs[s.cur]); err != nil {
		t.Fatal(err)
	}
}

func TestAddingIntoAnySelectedNode(t *testing.T) {
	s := newTestStudio(t)
	s.addNode(scene.KindSprite, "Parent")
	p := s.sel
	s.addNode(scene.KindText, "Label")
	if s.sel.Parent != p {
		t.Fatal("a sprite can hold children")
	}
	s.sel = p
	s.addCollider(phys.ShapeRect) // no Body: still refused
	if s.sel.Kind == scene.KindCollider {
		t.Fatal("collider outside a Body")
	}
	// an instance is not a parent: the new node goes next to it
	s.addInstance("game/objects/none.vide.json")
	if err := scene.CheckBodies(s.scene.Root); err != nil {
		t.Fatal(err)
	}
	if scene.KindInstance.CanHaveChildren() || scene.KindCollider.CanHaveChildren() || !scene.KindSprite.CanHaveChildren() {
		t.Fatal("CanHaveChildren")
	}
}
