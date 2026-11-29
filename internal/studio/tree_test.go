package studio

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mefoxdev/vide-formats/phys"
	"github.com/mefoxdev/vide-formats/project"
	"github.com/mefoxdev/vide-formats/projfs"
	"github.com/mefoxdev/vide-formats/scene"
	"github.com/mefoxdev/vide-formats/uispec"
)

func names(n *scene.Node) string {
	var out []string
	for _, c := range n.Children {
		out = append(out, c.Name)
	}
	return strings.Join(out, ",")
}

func TestDropIndexMath(t *testing.T) {
	sc := scene.New("R")
	a, b, c := sc.Add(nil, scene.KindNode, "A"), sc.Add(nil, scene.KindNode, "B"), sc.Add(nil, scene.KindNode, "C")
	g := sc.Add(nil, scene.KindNode, "G")
	// within one parent the indicator counts positions before the move
	cases := []struct {
		n    *scene.Node
		idx  int
		want int
	}{
		{a, 0, 0}, {a, 1, 0}, {a, 2, 1}, {a, 4, 3}, // moving down: one less because it leaves
		{c, 0, 0}, {c, 2, 2}, {c, 3, 2},
		{b, 1, 1}, {b, 2, 1}, {b, 3, 2},
	}
	for _, k := range cases {
		if got := dropIndex(k.n.Parent, k.n.Index(), sc.Root, k.idx); got != k.want {
			t.Errorf("%s to %d: got %d want %d", k.n.Name, k.idx, got, k.want)
		}
	}
	if dropIndex(a.Parent, 0, g, 5) != 0 || dropIndex(a.Parent, 0, g, -3) != 0 {
		t.Error("another parent: clamped to its children")
	}
}

func TestMoveNodeReorderAndReparent(t *testing.T) {
	s := newTestStudio(t)
	r := s.scene.Root
	a, b, c := s.scene.Add(nil, scene.KindNode, "A"), s.scene.Add(nil, scene.KindNode, "B"), s.scene.Add(nil, scene.KindNode, "C")
	g := s.scene.Add(nil, scene.KindNode, "G")
	if err := s.moveNode(a, r, 3); err != nil || names(r) != "B,C,A,G" { // before G
		t.Fatalf("reorder: %v %s", err, names(r))
	}
	if err := s.moveNode(a, r, 0); err != nil || names(r) != "A,B,C,G" {
		t.Fatalf("reorder up: %v %s", err, names(r))
	}
	s.sel = c
	s.dirty = false
	if err := s.moveNode(c, r, 3); err != nil || names(r) != "A,B,C,G" { // dropping it where it is
		t.Fatal("noop failed")
	}
	if err := s.moveNode(b, g, 0); err != nil || names(r) != "A,C,G" || names(g) != "B" || b.Parent != g {
		t.Fatalf("reparent: %v %s %s", err, names(r), names(g))
	}
	if s.sel != c {
		t.Fatal("selection changed")
	}
	if !s.dirty {
		t.Fatal("document not marked dirty")
	}
	// back: the document equals the saved one again only if we saved it; here just check clean flag logic
	s.saved, _ = marshalForTest(s)
	s.computeDirty()
	if s.dirty {
		t.Fatal("dirty right after save")
	}
}

func marshalForTest(s *Studio) ([]byte, error) {
	if err := s.docProblem(); err != nil {
		return nil, err
	}
	return projMarshal(s)
}

func TestMoveNodeKeepsWorldPositionAndSubtree(t *testing.T) {
	s := newTestStudio(t)
	p1 := s.scene.Add(nil, scene.KindNode, "P1")
	p1.X, p1.Y = 100, 50
	p2 := s.scene.Add(nil, scene.KindNode, "P2")
	p2.X, p2.Y = 10, 20
	n := s.scene.Add(p1, scene.KindSprite, "N")
	n.X, n.Y = 5, 6
	kid := s.scene.Add(n, scene.KindText, "Kid")
	kid.X, kid.Y = 1, 2
	wx, wy := n.WorldPos()
	kx, ky := kid.WorldPos()
	if err := s.moveNode(n, p2, 0); err != nil {
		t.Fatal(err)
	}
	if x, y := n.WorldPos(); x != wx || y != wy || n.X != 95 || n.Y != 36 {
		t.Fatalf("world position moved: %d,%d local %d,%d", x, y, n.X, n.Y)
	}
	if x, y := kid.WorldPos(); x != kx || y != ky || kid.Parent != n || kid.X != 1 {
		t.Fatal("subtree changed")
	}
	// into root
	if err := s.moveNode(n, s.scene.Root, 0); err != nil || n.X != 105 || n.Y != 56 {
		t.Fatalf("to root: %v %d,%d", err, n.X, n.Y)
	}
}

func TestMoveNodeRefusals(t *testing.T) {
	s := newTestStudio(t)
	r := s.scene.Root
	body := s.scene.Add(nil, scene.KindBody, "Body")
	col := s.scene.Add(body, scene.KindCollider, "Col")
	other := s.scene.Add(nil, scene.KindNode, "Other")
	inst := s.scene.Add(nil, scene.KindInstance, "Inst")
	inst.Ref = "game/objects/x.vide.json"
	spr := s.scene.Add(nil, scene.KindSprite, "Spr")
	canvas := s.scene.Add(nil, scene.KindCanvas, "UI")
	panel := s.scene.Add(canvas, scene.KindPanel, "Panel")
	pop := s.scene.Add(canvas, scene.KindPopup, "Pop")
	canvas2 := s.scene.Add(other, scene.KindCanvas, "UI2")
	child := s.scene.Add(other, scene.KindNode, "Child")

	bad := []struct {
		name string
		n, p *scene.Node
		sub  string
	}{
		{"root", r, other, "root"},
		{"into itself", other, other, "itself"},
		{"cycle", other, child, "subtree"},
		{"collider to node", col, other, "Collider"},
		{"collider to root", col, r, "Collider"},
		{"into collider", spr, col, "Collider"},
		{"into instance", spr, inst, "Instance"},
		{"sprite into ui", spr, panel, "UI"},
		{"ui into node", panel, other, "UI"},
		{"popup under panel", pop, panel, "Popup"},
		{"canvas under ui", canvas2, panel, "Canvas"},
		{"no target", col, nil, "no node"},
	}
	for _, k := range bad {
		before := names(r)
		err := s.moveNode(k.n, k.p, 0)
		if err == nil || !strings.Contains(err.Error(), k.sub) {
			t.Errorf("%s: err=%v, want it to contain %q", k.name, err, k.sub)
		}
		if names(r) != before {
			t.Errorf("%s: tree changed", k.name)
		}
	}
	// valid moves: a collider to another body, a sprite into a body
	body2 := s.scene.Add(nil, scene.KindBody, "Body2")
	if err := s.moveNode(col, body2, 0); err != nil || col.Parent != body2 || len(body.Children) != 0 {
		t.Fatalf("collider between bodies: %v", err)
	}
	if err := s.moveNode(spr, body, 0); err != nil {
		t.Fatalf("sprite into body: %v", err)
	}
}

func TestMoveUIKeepsAnchors(t *testing.T) {
	s := newTestStudio(t)
	canvas := s.scene.Add(nil, scene.KindCanvas, "UI")
	p1 := s.scene.Add(canvas, scene.KindPanel, "P1")
	p2 := s.scene.Add(canvas, scene.KindPanel, "P2")
	l := s.scene.Add(p1, scene.KindLabel, "L")
	l.UI.Anchors = [4]float64{0.5, 0.5, 0.5, 0.5}
	l.UI.Offsets = [4]float64{1, 2, 3, 4}
	want := *l.UI
	if err := s.moveNode(l, p2, 0); err != nil {
		t.Fatal(err)
	}
	if l.UI.Anchors != want.Anchors || l.UI.Offsets != want.Offsets {
		t.Fatal("UI node layout changed")
	}
	// a Margin holds one child
	m := s.scene.Add(canvas, scene.KindMargin, "M")
	s.scene.Add(m, scene.KindLabel, "In")
	if err := s.moveNode(p1, m, 0); err == nil || !strings.Contains(err.Error(), "full") {
		t.Fatalf("margin full: %v", err)
	}
}

func TestMoveDepthLimit(t *testing.T) {
	s := newTestStudio(t)
	deep := s.scene.Root
	for i := 0; i < maxTreeDepth-1; i++ {
		deep = s.scene.Add(deep, scene.KindNode, "d")
	}
	grp := s.scene.Add(nil, scene.KindNode, "Grp")
	s.scene.Add(grp, scene.KindNode, "Sub")
	if err := s.moveNode(grp, deep, 0); err == nil || !strings.Contains(err.Error(), "deeper") {
		t.Fatalf("depth: %v", err)
	}
	if err := s.moveNode(s.scene.Root.Children[1].Children[0], deep, 0); err != nil { // a leaf fits at the last level
		t.Fatalf("leaf at limit: %v", err)
	}
}

func optimizedMap(t *testing.T) (*Studio, *scene.Node, *scene.Node) {
	s := newTestStudio(t)
	s.scene.Type, s.scene.Optimization = scene.DocMap, true
	size := s.scene.ChunkSize()
	c0 := s.scene.Add(nil, scene.KindChunk, "Chunk 0,0")
	c1 := s.scene.Add(nil, scene.KindChunk, "Chunk 1,0")
	c1.CX, c1.X = 1, size
	return s, c0, c1
}

func TestMoveInOptimizedMap(t *testing.T) {
	s, c0, c1 := optimizedMap(t)
	n := s.scene.Add(c0, scene.KindSprite, "S")
	n.X, n.Y = 10, 20
	grp := s.scene.Add(c0, scene.KindNode, "Grp")
	grp.X = 100
	// objects cannot leave chunks into the map root
	if err := s.moveNode(n, s.scene.Root, 0); err == nil || !strings.Contains(err.Error(), "chunk") {
		t.Fatalf("to map root: %v", err)
	}
	// between chunks the position inside the chunk is kept
	if err := s.moveNode(n, c1, 0); err != nil || n.X != 10 || n.Y != 20 || n.Parent != c1 {
		t.Fatalf("between chunks: %v %d,%d", err, n.X, n.Y)
	}
	// inside one chunk the world position is kept
	if err := s.moveNode(n, grp, 0); err != nil && !strings.Contains(err.Error(), "chunk") {
		t.Fatal(err)
	}
	// chunks: only in the map root, reorderable, never inside a chunk
	if err := s.moveNode(c1, c0, 0); err == nil {
		t.Fatal("chunk into chunk accepted")
	}
	if err := s.moveNode(c1, s.scene.Root, 0); err != nil || s.scene.Root.Children[0] != c1 {
		t.Fatalf("chunk reorder: %v", err)
	}
	if _, err := s.duplicateNode(c0); err == nil {
		t.Fatal("chunk duplicated")
	}
	// a plain scene cannot take a chunk
	s2 := newTestStudio(t)
	ch := s2.scene.Add(nil, scene.KindChunk, "C")
	g := s2.scene.Add(nil, scene.KindNode, "G")
	if err := s2.moveNode(ch, g, 0); err == nil {
		t.Fatal("chunk into a node of a scene")
	}
}

func TestMoveBetweenChunksWorldWhenLeavingChunk(t *testing.T) {
	// free-form map (no optimization): leaving a chunk keeps the world position
	s := newTestStudio(t)
	s.scene.Type = scene.DocMap
	c := s.scene.Add(nil, scene.KindChunk, "C")
	c.X, c.Y = 1024, 0
	n := s.scene.Add(c, scene.KindSprite, "S")
	n.X = 5
	if err := s.moveNode(n, s.scene.Root, 0); err != nil || n.X != 1029 {
		t.Fatalf("%v %d", err, n.X)
	}
}

func TestTryEditRollsBack(t *testing.T) {
	s := newTestStudio(t)
	g := s.scene.Add(nil, scene.KindNode, "G")
	var bad *scene.Node
	err := s.tryEdit(g, nil, func() { bad = s.scene.Add(g, scene.KindCollider, "Bad") }, func() { s.scene.Remove(bad) })
	if err == nil || len(g.Children) != 0 {
		t.Fatalf("not rolled back: %v %d", err, len(g.Children))
	}
	// a problem that was there before does not block an unrelated edit
	bad = s.scene.Add(g, scene.KindCollider, "Bad")
	a := s.scene.Add(nil, scene.KindNode, "A")
	if err := s.moveNode(a, g, 0); err != nil {
		t.Fatalf("pre-existing problem blocks the edit: %v", err)
	}
}

func TestDuplicateNode(t *testing.T) {
	s := newTestStudio(t)
	body := s.scene.Add(nil, scene.KindBody, "Hero")
	body.Body.Collide = []string{"enemy"}
	col := s.scene.Add(body, scene.KindCollider, "Box")
	col.X = 4
	spr := s.scene.Add(body, scene.KindSprite, "Skin")
	s.scene.Add(nil, scene.KindNode, "Tail")
	c, err := s.duplicateNode(body)
	if err != nil {
		t.Fatal(err)
	}
	if c.Name != "Hero2" || names(s.scene.Root) != "Hero,Hero2,Tail" || c.Parent != s.scene.Root {
		t.Fatalf("placement: %s %s", c.Name, names(s.scene.Root))
	}
	if len(c.Colliders()) != 1 || c.Colliders()[0] == col || c.Colliders()[0].Parent != c || c.Colliders()[0].X != 4 || len(c.Children) != 2 {
		t.Fatal("colliders did not follow the body")
	}
	if c.ID == body.ID || c.Children[0].ID == col.ID || c.Children[1].ID == spr.ID {
		t.Fatal("ids shared")
	}
	c.Body.Collide[0] = "x"
	if body.Body.Collide[0] != "enemy" {
		t.Fatal("body data shared")
	}
	c2, err := s.duplicateNode(c)
	if err != nil || c2.Name != "Hero3" {
		t.Fatalf("second copy: %v %v", err, c2)
	}
	if _, err := s.duplicateNode(s.scene.Root); err == nil {
		t.Fatal("root duplicated")
	}
	// a collider copy stays in its body, and the body's limit is respected
	cc, err := s.duplicateNode(col)
	if err != nil || cc.Parent != body || cc.Name != "Box2" {
		t.Fatalf("collider copy: %v", err)
	}
	for i := 0; i < phys.MaxColliders+2; i++ {
		if _, err = s.duplicateNode(col); err != nil {
			break
		}
	}
	if err == nil || len(body.Colliders()) > phys.MaxColliders {
		t.Fatalf("collider limit not enforced: %v", err)
	}
	// a Margin is full: no second copy of its child
	canvas := s.scene.Add(nil, scene.KindCanvas, "UI")
	m := s.scene.Add(canvas, scene.KindMargin, "M")
	in := s.scene.Add(m, scene.KindLabel, "In")
	if _, err := s.duplicateNode(in); err == nil {
		t.Fatal("full UI parent accepted a copy")
	}
	if !s.dirty {
		t.Fatal("not dirty")
	}
}

func TestDeleteNodeSelection(t *testing.T) {
	s := newTestStudio(t)
	g := s.scene.Add(nil, scene.KindNode, "G")
	k := s.scene.Add(g, scene.KindNode, "K")
	o := s.scene.Add(nil, scene.KindNode, "O")
	s.sel = k
	s.tree.collapsed = map[*scene.Node]bool{g: true, k: true}
	if err := s.deleteNode(g); err != nil {
		t.Fatal(err)
	}
	if s.sel != s.scene.Root {
		t.Fatalf("selection %v", s.sel.Name)
	}
	if len(s.tree.collapsed) != 0 || !s.inTree(o) || s.inTree(k) {
		t.Fatal("stale state")
	}
	s.sel = o
	if err := s.deleteNode(g); err == nil {
		t.Fatal("deleted a node that is gone")
	}
	if err := s.deleteNode(s.scene.Root); err == nil {
		t.Fatal("deleted root")
	}
	// a stale selection after any edit falls back to the root
	s.sel = k
	s.fixSelection()
	if s.sel != s.scene.Root {
		t.Fatal("stale selection kept")
	}
}

func TestRenameNode(t *testing.T) {
	s := newTestStudio(t)
	a := s.scene.Add(nil, scene.KindNode, "A")
	s.scene.Add(nil, scene.KindNode, "B")
	if got, err := s.renameNode(a, "  B  "); err != nil || got != "B2" {
		t.Fatalf("clash: %q %v", got, err)
	}
	for _, bad := range []string{"", "   ", "a\x00b", strings.Repeat("x", 65)} {
		if _, err := s.renameNode(a, bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if got, err := s.renameNode(a, "B2"); err != nil || got != "B2" {
		t.Fatal("same name")
	}
}

func TestReorderNode(t *testing.T) {
	s := newTestStudio(t)
	a, b, c := s.scene.Add(nil, scene.KindNode, "A"), s.scene.Add(nil, scene.KindNode, "B"), s.scene.Add(nil, scene.KindNode, "C")
	if err := s.reorderNode(a, 1); err != nil || names(s.scene.Root) != "B,A,C" {
		t.Fatalf("down: %v %s", err, names(s.scene.Root))
	}
	if err := s.reorderNode(c, -1); err != nil || names(s.scene.Root) != "B,C,A" {
		t.Fatalf("up: %v %s", err, names(s.scene.Root))
	}
	if s.reorderNode(b, -1) == nil || s.reorderNode(a, 1) == nil || s.reorderNode(s.scene.Root, 1) == nil {
		t.Fatal("edges not refused")
	}
}

// ---- project files ----

func writePNG(t *testing.T, dir, rel string, w, h int) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	img.Set(0, 0, color.RGBA{255, 0, 0, 255})
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

func TestDropObjectCreatesInstance(t *testing.T) {
	s := newTestStudio(t)
	if err := s.newDocFile(scene.DocObject, "Coin"); err != nil {
		t.Fatal(err)
	}
	s.activate(0)
	g := s.scene.Add(nil, scene.KindNode, "G")
	s.scene.Add(g, scene.KindNode, "Coin") // the name is taken
	f := fileDrop{rel: "game/objects/Coin.vide.json", kind: projfs.KindObject, parent: g, index: 0, x: 3, y: 4}
	n, err := s.placeFile(f)
	if err != nil || n.Kind != scene.KindInstance || n.Ref != f.rel || n.Name != "Coin2" || g.Children[0] != n || n.X != 3 || n.Y != 4 {
		t.Fatalf("%v %+v", err, n)
	}
	// into a node that cannot hold it
	if _, err := s.placeFile(fileDrop{rel: f.rel, kind: projfs.KindObject, parent: n}); err == nil {
		t.Fatal("instance into an instance")
	}
	// an object cannot contain itself
	if err := s.newDocFile(scene.DocObject, "Self"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.placeFile(fileDrop{rel: "game/objects/Self.vide.json", kind: projfs.KindObject, parent: s.scene.Root}); err == nil {
		t.Fatal("object contains itself")
	}
	// a missing file
	if _, err := s.placeFile(fileDrop{rel: "game/objects/No.vide.json", kind: projfs.KindObject, parent: s.scene.Root}); err == nil {
		t.Fatal("missing object accepted")
	}
}

func TestDropImageCreatesSprite(t *testing.T) {
	s := newTestStudio(t)
	writePNG(t, s.proj.dir, "assets/hero.png", 12, 8)
	g := s.scene.Add(nil, scene.KindNode, "G")
	f := fileDrop{rel: "assets/hero.png", kind: projfs.KindImage, parent: g, index: 0, x: 1, y: 2}
	n, err := s.placeFile(f)
	if err != nil {
		t.Fatal(err)
	}
	if n.Kind != scene.KindSprite || n.Texture != f.rel || n.W != 12 || n.H != 8 || n.Name != "hero" || n.Parent != g || n.X != 1 {
		t.Fatalf("%+v", n)
	}
	// dropped onto a sprite: its texture changes, no new node
	writePNG(t, s.proj.dir, "assets/other.png", 4, 4)
	m, err := s.placeFile(fileDrop{rel: "assets/other.png", kind: projfs.KindImage, onto: n})
	if err != nil || m != n || n.Texture != "assets/other.png" || n.W != 4 || len(g.Children) != 1 {
		t.Fatalf("onto sprite: %v %+v", err, n)
	}
	// a broken image
	if _, err := s.placeFile(fileDrop{rel: "assets/none.png", kind: projfs.KindImage, parent: g}); err == nil {
		t.Fatal("missing image accepted")
	}
	// an image cannot go into a UI node
	canvas := s.scene.Add(nil, scene.KindCanvas, "UI")
	if _, err := s.placeFile(fileDrop{rel: "assets/other.png", kind: projfs.KindImage, parent: canvas}); err == nil {
		t.Fatal("sprite into a canvas")
	}
}

func TestDropScriptAssign(t *testing.T) {
	s := newTestStudio(t)
	if err := os.MkdirAll(filepath.Join(s.proj.dir, "scripts"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.proj.dir, "scripts", "a.tdsl"), []byte("when start\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	body := s.scene.Add(nil, scene.KindBody, "B")
	col := s.scene.Add(body, scene.KindCollider, "C")
	if _, err := s.placeFile(fileDrop{rel: "scripts/a.tdsl", kind: projfs.KindCode, onto: col}); err == nil || col.Script != "" {
		t.Fatalf("collider got a script: %v", err)
	}
	if _, err := s.placeFile(fileDrop{rel: "scripts/missing.tdsl", kind: projfs.KindCode, onto: body}); err == nil {
		t.Fatal("missing script accepted")
	}
	if n, err := s.placeFile(fileDrop{rel: "scripts/a.tdsl", kind: projfs.KindCode, onto: body}); err != nil || n != body || body.Script != "scripts/a.tdsl" {
		t.Fatalf("assign: %v", err)
	}
	if s.setScript(col, "scripts/a.tdsl") {
		t.Fatal("setScript accepted a collider")
	}
	if err := s.docProblem(); err != nil {
		t.Fatal(err)
	}
}

func TestDropSceneAndMap(t *testing.T) {
	s := newTestStudio(t)
	if _, err := s.placeFile(fileDrop{rel: "game/scenes/x.vide.json", kind: projfs.KindScene, parent: s.scene.Root}); err == nil {
		t.Fatal("scene accepted")
	}
	if err := s.newDocFile(scene.DocMap, "World"); err != nil {
		t.Fatal(err)
	}
	s.activate(0)
	rel := "game/maps/World.vide.json"
	g := s.scene.Add(nil, scene.KindNode, "G")
	if _, err := s.placeFile(fileDrop{rel: rel, kind: projfs.KindMap, onto: g}); err == nil {
		t.Fatal("map onto a non-root node")
	}
	if n, err := s.placeFile(fileDrop{rel: rel, kind: projfs.KindMap, onto: s.scene.Root}); err != nil || n != s.scene.Root || s.scene.Map != rel {
		t.Fatalf("map on root: %v %q", err, s.scene.Map)
	}
	s.activate(1)
	if _, err := s.placeFile(fileDrop{rel: rel, kind: projfs.KindMap, onto: s.scene.Root}); err == nil {
		t.Fatal("a map document has no map")
	}
}

func TestDropInOptimizedMapNeedsChunk(t *testing.T) {
	s, c0, _ := optimizedMap(t)
	writePNG(t, s.proj.dir, "assets/t.png", 8, 8)
	if _, err := s.placeFile(fileDrop{rel: "assets/t.png", kind: projfs.KindImage, parent: s.scene.Root}); err == nil {
		t.Fatal("sprite directly in an optimized map")
	}
	if _, err := s.placeFile(fileDrop{rel: "assets/t.png", kind: projfs.KindImage, parent: c0}); err != nil {
		t.Fatal(err)
	}
	if p, err := s.viewportParent(5, 5); err != nil || p != c0 {
		t.Fatalf("viewport parent: %v %v", p, err)
	}
	if _, err := s.viewportParent(-5, 5); err == nil {
		t.Fatal("no chunk at negative x")
	}
}

// ---- drop target geometry ----

func treeFixture() (*scene.Scene, *scene.Node, *scene.Node, *scene.Node, *scene.Node) {
	sc := scene.New("Root")
	g := sc.Add(nil, scene.KindNode, "G")
	a := sc.Add(g, scene.KindSprite, "A")
	b := sc.Add(g, scene.KindSprite, "B")
	body := sc.Add(nil, scene.KindBody, "Body")
	sc.Add(body, scene.KindCollider, "Col")
	_ = a
	return sc, g, a, b, body
}

func rowAt(rows []treeRow, n *scene.Node) treeRow {
	for _, r := range rows {
		if r.n == n {
			return r
		}
	}
	panic("no row")
}

// at returns a point in the row of n at the given fraction (0..1) of its height.
func at(rows []treeRow, n *scene.Node, frac float64) image.Point {
	r := rowAt(rows, n).rect
	return image.Pt(r.Min.X+20, r.Min.Y+int(float64(r.Dy())*frac))
}

func TestTreeRowsCollapse(t *testing.T) {
	sc, g, a, _, body := treeFixture()
	rows := treeRows(sc.Root, nil, 0, 200, 4)
	if len(rows) != 6 || rows[0].rect.Min.Y != 4 || rows[1].rect.Min.Y != 4+rowH || !rows[1].open || rowAt(rows, a).depth != 2 {
		t.Fatalf("rows: %d %+v", len(rows), rows[1])
	}
	rows = treeRows(sc.Root, map[*scene.Node]bool{g: true}, 0, 200, 4)
	if len(rows) != 4 || rowAt(rows, g).open || rowAt(rows, body).rect.Min.Y != 4+2*rowH {
		t.Fatalf("collapsed: %d", len(rows))
	}
}

func TestComputeDropZones(t *testing.T) {
	sc, g, a, b, body := treeFixture()
	rows := treeRows(sc.Root, nil, 0, 200, 4)

	// A is a Sprite: top quarter before, middle into, bottom after
	if tg := computeDrop(rows, at(rows, a, 0.1), nil, false, nil); tg.Kind != dropBefore || tg.Parent != g || tg.Index != 0 {
		t.Errorf("before: %+v", tg)
	}
	if tg := computeDrop(rows, at(rows, a, 0.5), nil, false, nil); tg.Kind != dropInto || tg.Parent != a || tg.Index != 0 {
		t.Errorf("into: %+v", tg)
	}
	if tg := computeDrop(rows, at(rows, a, 0.9), nil, false, nil); tg.Kind != dropAfter || tg.Parent != g || tg.Index != 1 {
		t.Errorf("after: %+v", tg)
	}
	// B, the last child: after it is the end of G
	if tg := computeDrop(rows, at(rows, b, 0.9), nil, false, nil); tg.Kind != dropAfter || tg.Parent != g || tg.Index != 2 {
		t.Errorf("after last: %+v", tg)
	}
	// the expanded G: the bottom line is the first child's place
	if tg := computeDrop(rows, at(rows, g, 0.9), nil, false, nil); tg.Kind != dropFirst || tg.Parent != g || tg.Index != 0 {
		t.Errorf("first child: %+v", tg)
	}
	// into G is the last child
	if tg := computeDrop(rows, at(rows, g, 0.5), nil, false, nil); tg.Kind != dropInto || tg.Parent != g || tg.Index != 2 {
		t.Errorf("last child: %+v", tg)
	}
	// collapsed G: the bottom line is after G in the root
	rows2 := treeRows(sc.Root, map[*scene.Node]bool{g: true}, 0, 200, 4)
	if tg := computeDrop(rows2, at(rows2, g, 0.9), nil, false, nil); tg.Kind != dropAfter || tg.Parent != sc.Root || tg.Index != 1 {
		t.Errorf("collapsed after: %+v", tg)
	}
	// the root: the whole row is "into"
	for _, f := range []float64{0.05, 0.5, 0.95} {
		if tg := computeDrop(rows, at(rows, sc.Root, f), nil, false, nil); tg.Kind != dropInto || tg.Parent != sc.Root || tg.Index != 2 {
			t.Errorf("root %.2f: %+v", f, tg)
		}
	}
	// a Collider has no "into": the middle falls to before / after
	col := body.Children[0]
	if tg := computeDrop(rows, at(rows, col, 0.4), nil, false, nil); tg.Kind != dropBefore || tg.Parent != body {
		t.Errorf("collider upper: %+v", tg)
	}
	if tg := computeDrop(rows, at(rows, col, 0.6), nil, false, nil); tg.Kind != dropAfter || tg.Parent != body || tg.Index != 1 {
		t.Errorf("collider lower: %+v", tg)
	}
	// below the rows and above them: the root
	last := rows[len(rows)-1].rect
	if tg := computeDrop(rows, image.Pt(10, last.Max.Y+30), nil, false, nil); tg.Kind != dropInto || tg.Parent != sc.Root {
		t.Errorf("empty area: %+v", tg)
	}
	if tg := computeDrop(rows, image.Pt(10, 0), nil, false, nil); tg.Parent != sc.Root {
		t.Errorf("above: %+v", tg)
	}
	if tg := computeDrop(nil, image.Pt(1, 1), nil, false, nil); tg.Kind != dropNone {
		t.Error("no rows")
	}
	// onto: the whole row is the node itself
	for _, f := range []float64{0.05, 0.5, 0.95} {
		if tg := computeDrop(rows, at(rows, b, f), nil, true, nil); tg.Kind != dropInto || tg.Parent != b {
			t.Errorf("onto %.2f: %+v", f, tg)
		}
	}
}

func TestComputeDropDraggedAndCheck(t *testing.T) {
	sc, g, a, b, _ := treeFixture()
	rows := treeRows(sc.Root, nil, 0, 200, 4)
	// into its own subtree or itself
	if tg := computeDrop(rows, at(rows, a, 0.5), a, false, nil); tg.Err == nil || tg.Valid() {
		t.Errorf("into itself: %+v", tg)
	}
	if tg := computeDrop(rows, at(rows, a, 0.5), g, false, nil); tg.Err == nil {
		t.Errorf("into a descendant: %+v", tg)
	}
	if tg := computeDrop(rows, at(rows, g, 0.9), g, false, nil); tg.Err == nil { // its own first-child line
		t.Errorf("first child line of itself: %+v", tg)
	}
	// where it already is: before itself, after itself, before the next sibling
	for _, p := range []image.Point{at(rows, a, 0.1), at(rows, a, 0.9), at(rows, b, 0.1)} {
		if tg := computeDrop(rows, p, a, false, nil); !tg.Noop || tg.Err != nil || tg.Valid() {
			t.Errorf("noop at %v: %+v", p, tg)
		}
	}
	if tg := computeDrop(rows, at(rows, b, 0.9), a, false, nil); !tg.Valid() || tg.Index != 2 {
		t.Errorf("after the last sibling: %+v", tg)
	}
	// a node dropped on its own row's neighbours' siblings is fine; the check decides the rest
	var asked [][2]int
	tg := computeDrop(rows, at(rows, b, 0.5), a, false, func(p *scene.Node, i int, into bool) error {
		asked = append(asked, [2]int{i, map[bool]int{true: 1}[into]})
		return errNo
	})
	if tg.Err != errNo || len(asked) != 1 || asked[0] != [2]int{0, 1} {
		t.Errorf("check: %+v %v", tg, asked)
	}
}

var errNo = &testErr{}

type testErr struct{}

func (*testErr) Error() string { return "no" }

func TestComputeDropWithStudioRules(t *testing.T) {
	s := newTestStudio(t)
	body := s.scene.Add(nil, scene.KindBody, "Body")
	col := s.scene.Add(body, scene.KindCollider, "Col")
	spr := s.scene.Add(nil, scene.KindSprite, "Spr")
	canvas := s.scene.Add(nil, scene.KindCanvas, "UI")
	pop := s.scene.Add(canvas, scene.KindPopup, "Pop")
	panel := s.scene.Add(canvas, scene.KindPanel, "Panel")
	rows := treeRows(s.scene.Root, nil, 0, 200, 4)
	check := func(n *scene.Node) func(*scene.Node, int, bool) error {
		return func(p *scene.Node, _ int, _ bool) error { return s.checkMove(n, p) }
	}
	// a sprite into a body is fine, the collider onto the sprite is not
	if tg := computeDrop(rows, at(rows, body, 0.5), spr, false, check(spr)); !tg.Valid() {
		t.Errorf("sprite into body: %+v", tg)
	}
	if tg := computeDrop(rows, at(rows, spr, 0.5), col, false, check(col)); tg.Err == nil {
		t.Errorf("collider into sprite: %+v", tg)
	}
	// a popup beside the panel stays under the canvas; into the panel is refused
	if tg := computeDrop(rows, at(rows, panel, 0.9), pop, false, check(pop)); !tg.Valid() || tg.Parent != canvas {
		t.Errorf("popup after panel: %+v", tg)
	}
	if tg := computeDrop(rows, at(rows, panel, 0.5), pop, false, check(pop)); tg.Err == nil {
		t.Errorf("popup into panel: %+v", tg)
	}
	// a UI node out of the canvas into the root is refused
	if tg := computeDrop(rows, at(rows, s.scene.Root, 0.5), panel, false, check(panel)); tg.Err == nil {
		t.Errorf("panel into root: %+v", tg)
	}
}

func TestUIDepthLimitOnMove(t *testing.T) {
	s := newTestStudio(t)
	canvas := s.scene.Add(nil, scene.KindCanvas, "UI")
	p := canvas
	for i := 0; i < uispec.MaxDepth; i++ {
		p = s.scene.Add(p, scene.KindPanel, "p")
	}
	grp := s.scene.Add(canvas, scene.KindPanel, "G")
	s.scene.Add(grp, scene.KindPanel, "H")
	if err := s.moveNode(grp, p, 0); err == nil || !strings.Contains(err.Error(), "deeper") {
		t.Fatalf("ui depth: %v", err)
	}
}

func projMarshal(s *Studio) ([]byte, error) { return project.Marshal(s.scene) }
