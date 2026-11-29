package studio

import (
	"fmt"
	"image"
	"strings"
	"testing"
	"time"

	"github.com/mefoxdev/vide-formats/phys"
	"github.com/mefoxdev/vide-formats/projfs"
	"github.com/mefoxdev/vide-formats/scene"
)

// ---- a problem the document already had must neither mask a new one nor block an edit ----

func TestPreexistingProblemDoesNotMaskNewOne(t *testing.T) {
	s := newTestStudio(t)
	b1 := s.scene.Add(nil, scene.KindBody, "B1")
	col := s.scene.Add(b1, scene.KindCollider, "C")
	b2 := s.scene.Add(nil, scene.KindBody, "B2")
	for i := 0; i < phys.MaxColliders-1; i++ {
		s.scene.Add(b2, scene.KindCollider, fmt.Sprint("c", i))
	}
	bad := s.scene.Add(b2, scene.KindCollider, "Bad")
	bad.Script = "x.tdsl" // an existing violation inside B2
	if scopeProblem(b2) == nil {
		t.Fatal("fixture is not broken")
	}
	if err := s.moveNode(col, b2, 0); err == nil || !strings.Contains(err.Error(), "at most") || col.Parent != b1 {
		t.Fatalf("collider limit hidden behind an old problem: %v", err)
	}
}

func TestPreexistingProblemDoesNotBlockEdits(t *testing.T) {
	s := newTestStudio(t)
	g := s.scene.Add(nil, scene.KindBody, "G")
	bad := s.scene.Add(g, scene.KindCollider, "Bad")
	bad.Tag = "t" // violation: a collider cannot have a tag
	a := s.scene.Add(nil, scene.KindSprite, "A")
	if err := s.moveNode(a, g, 0); err != nil {
		t.Fatalf("unrelated move blocked: %v", err)
	}
	// reordering inside a broken parent changes which violation is found first: it must still work
	bad2 := s.scene.Add(g, scene.KindCollider, "Bad2")
	bad2.Script = "y.tdsl"
	if err := s.moveNode(bad2, g, 0); err != nil || g.Children[0] != bad2 {
		t.Fatalf("reorder in a broken parent: %v", err)
	}
	if _, err := s.duplicateNode(a); err != nil {
		t.Fatalf("duplicate in a broken parent: %v", err)
	}
}

func TestOverflowOfMovedNodeNotHiddenByOldOverflow(t *testing.T) {
	s, c0, c1 := optimizedMap(t)
	size := s.scene.ChunkSize()
	old := s.scene.Add(c0, scene.KindSprite, "Old")
	old.W, old.H = size+50, 4 // sticks out: an existing problem of the chunk
	g := s.scene.Add(c0, scene.KindNode, "G")
	g.X = size - 8
	sp := s.scene.Add(c1, scene.KindSprite, "S")
	sp.W, sp.H = 16, 16
	if err := s.moveNode(sp, g, 0); err == nil || !strings.Contains(err.Error(), `"S" sticks out`) || sp.Parent != c1 {
		t.Fatalf("new overflow hidden: %v", err)
	}
}

func TestReorderKeepsSharedNames(t *testing.T) {
	s := newTestStudio(t)
	a, b := s.scene.Add(nil, scene.KindNode, "X"), s.scene.Add(nil, scene.KindNode, "Y")
	b.Name = "X"
	if err := s.moveNode(a, s.scene.Root, 2); err != nil || a.Name != "X" || b.Name != "X" || s.scene.Root.Children[1] != a {
		t.Fatalf("%v %q %q", err, a.Name, b.Name)
	}
}

// ---- depth limits for every way of adding ----

func deepChain(s *Studio, levels int) *scene.Node {
	n := s.scene.Root
	for i := 0; i < levels; i++ {
		n = s.scene.Add(n, scene.KindNode, "d")
	}
	return n
}

func TestDepthLimitAddDuplicateInstantiate(t *testing.T) {
	s := newTestStudio(t)
	if err := s.newDocFile(scene.DocObject, "Coin"); err != nil {
		t.Fatal(err)
	}
	s.activate(0)
	ref := "game/objects/Coin.vide.json"
	p62 := deepChain(s, maxTreeDepth-1) // depth 62: its children are at 63, the last level
	leaf, err := s.instantiate(ref, p62, 0, 0, 0)
	if err != nil || leaf.Depth() != maxTreeDepth {
		t.Fatalf("instance at the last level: %v", err)
	}
	if _, err := s.duplicateNode(leaf); err != nil {
		t.Fatalf("duplicate at the last level: %v", err)
	}
	p63 := s.scene.Add(p62, scene.KindNode, "last") // a node at the last level cannot get children
	for name, add := range map[string]func() error{
		"instance": func() error { _, err := s.instantiate(ref, p63, 0, 0, 0); return err },
		"node":     func() error { _, err := s.addNewChild(p63, 0, scene.KindNode, "n", nil); return err },
		"body":     func() error { _, err := s.addNewChild(p63, 0, scene.KindBody, "b", nil); return err },
	} {
		if err := add(); err == nil || !strings.Contains(err.Error(), "deeper") {
			t.Errorf("%s below the last level: %v", name, err)
		}
	}
	// the menu paths go through the same check
	s.sel = p63
	before := len(s.scene.Root.Children)
	s.addNode(scene.KindNode, "Node")
	s.addBody("Static")
	s.addInstance(ref)
	if len(p63.Children) != 0 || len(s.scene.Root.Children) != before {
		t.Fatal("menu paths bypass the depth limit")
	}
}

func TestMenuAddsRespectKindRules(t *testing.T) {
	s := newTestStudio(t)
	canvas := s.scene.Add(nil, scene.KindCanvas, "UI")
	s.sel = canvas
	s.addNode(scene.KindSprite, "Sprite") // a Sprite cannot be inside a Canvas
	s.addBody("Static")
	if len(canvas.Children) != 0 {
		t.Fatal("kind rules bypassed")
	}
	body := s.scene.Add(nil, scene.KindBody, "B")
	s.sel = body
	for i := 0; i < phys.MaxColliders+3; i++ {
		s.addCollider(phys.ShapeRect)
	}
	if len(body.Colliders()) != phys.MaxColliders {
		t.Fatalf("colliders: %d", len(body.Colliders()))
	}
	if err := s.docProblem(); err != nil {
		t.Fatal(err)
	}
}

// ---- object cycles ----

func TestReachesDiamondsLongChainsAndCycles(t *testing.T) {
	s := newTestStudio(t)
	s.refCache = map[string]*scene.Scene{}
	mk := func(rel string, refs ...string) {
		sc := scene.New(rel)
		sc.Type = scene.DocObject
		for _, r := range refs {
			sc.Add(nil, scene.KindInstance, "i").Ref = r
		}
		s.refCache[rel] = sc
	}
	// 40 diamonds in a row: 2^40 paths without a visited set
	for i := 0; i < 40; i++ {
		mk(fmt.Sprintf("L%da", i), fmt.Sprintf("L%da", i+1), fmt.Sprintf("L%db", i+1))
		mk(fmt.Sprintf("L%db", i), fmt.Sprintf("L%da", i+1), fmt.Sprintf("L%db", i+1))
	}
	mk("L40a")
	mk("L40b")
	start := time.Now()
	if s.reaches("L0a", "nothing", 0) {
		t.Fatal("reached a missing target")
	}
	if !s.reaches("L0a", "L40b", 0) {
		t.Fatal("did not reach the end")
	}
	if time.Since(start) > 2*time.Second {
		t.Fatal("diamonds are exponential")
	}
	// a chain far deeper than the old cap of 16 is legitimate
	for i := 0; i < 100; i++ {
		mk(fmt.Sprint("C", i), fmt.Sprint("C", i+1))
	}
	mk("C100")
	if s.reaches("C0", "other", 0) || !s.reaches("C0", "C100", 0) {
		t.Fatal("deep chain mishandled")
	}
	// a cycle that does not involve the target terminates
	mk("X", "Y")
	mk("Y", "X")
	if s.reaches("X", "Z", 0) || !s.reaches("X", "X", 0) {
		t.Fatal("cycle mishandled")
	}
}

// ---- lifecycle ----

func TestCancelClearsTransientStateButKeepsCollapse(t *testing.T) {
	s := newTestStudio(t)
	g := s.scene.Add(nil, scene.KindNode, "G")
	s.scene.Add(g, scene.KindNode, "K")
	tr := &s.tree
	tr.collapsed = map[*scene.Node]bool{g: true}
	tr.press, tr.drag, tr.renaming, tr.lastClickN, tr.focus, tr.confirm = g, g, g, g, true, g
	tr.target = dropTarget{Kind: dropInto}
	tr.ctx = treeCtx{open: true, n: g}
	tr.cancel()
	if tr.press != nil || tr.drag != nil || tr.renaming != nil || tr.lastClickN != nil || tr.focus || tr.confirm != nil || tr.target.Kind != dropNone || tr.ctx.open {
		t.Fatalf("not cleared: %+v", tr)
	}
	if !tr.collapsed[g] {
		t.Fatal("collapse state wiped")
	}
}

func TestBeginFrameCancelsOnFocusLossAndHiddenPanel(t *testing.T) {
	s := newTestStudio(t)
	g := s.scene.Add(nil, scene.KindNode, "G")
	tr := &s.tree
	tr.drawn = true
	tr.drag, tr.ctx = g, treeCtx{open: true}
	tr.beginFrame(true) // drawn last frame, focused: kept
	if tr.drag == nil || !tr.ctx.open {
		t.Fatal("cancelled without reason")
	}
	tr.beginFrame(true) // the panel was not drawn in the frame before
	if tr.drag != nil || tr.ctx.open {
		t.Fatal("hidden panel kept its drag")
	}
	tr.drawn, tr.drag, tr.renaming = true, g, g
	tr.beginFrame(false) // window lost the focus
	if tr.drag != nil || tr.renaming != nil {
		t.Fatal("focus loss kept the drag")
	}
}

func TestDocumentSwitchAndRevert(t *testing.T) {
	s := newTestStudio(t)
	g := s.scene.Add(nil, scene.KindNode, "G")
	s.scene.Add(g, scene.KindNode, "K")
	s.save()
	s.tree.collapsed = map[*scene.Node]bool{g: true}
	s.tree.drag, s.tree.press = g, g
	if err := s.newDocFile(scene.DocObject, "Obj"); err != nil { // switches to the new tab
		t.Fatal(err)
	}
	if s.tree.drag != nil || s.tree.press != nil {
		t.Fatal("drag survived a document switch")
	}
	if len(s.tree.collapsed) != 0 {
		t.Fatal("the other document's collapse state leaked")
	}
	other := s.scene.Add(nil, scene.KindNode, "O")
	s.scene.Add(other, scene.KindNode, "P")
	s.tree.collapsed = map[*scene.Node]bool{other: true}
	s.activate(0)
	if !s.tree.collapsed[g] || s.tree.collapsed[other] {
		t.Fatal("collapse state is not per document")
	}
	s.activate(1)
	if !s.tree.collapsed[other] {
		t.Fatal("collapse state lost on the way back")
	}
	s.activate(0)
	s.tree.drag, s.tree.press, s.tree.renaming, s.tree.ctx = g, g, g, treeCtx{open: true, n: g}
	s.revert()
	if s.tree.drag != nil || s.tree.press != nil || s.tree.renaming != nil || s.tree.ctx.open {
		t.Fatal("revert kept transient state")
	}
	if s.sel != s.scene.Root || len(s.tree.collapsed) != 0 {
		t.Fatal("revert kept stale nodes")
	}
}

func TestStaleStateAfterDelete(t *testing.T) {
	s := newTestStudio(t)
	g := s.scene.Add(nil, scene.KindNode, "G")
	k := s.scene.Add(g, scene.KindNode, "K")
	s.tree.renaming, s.dragging = k, k
	if err := s.deleteNode(g); err != nil {
		t.Fatal(err)
	}
	if s.tree.renaming != nil || s.dragging != nil {
		t.Fatal("stale pointers kept")
	}
}

// ---- Delete key ----

func rowsOn(s *Studio, h int) {
	s.tree.rect = image.Rect(0, 0, 300, h)
	s.tree.collapsed = map[*scene.Node]bool{}
	s.tree.rows, s.tree.total = treeRowsWindow(s.scene.Root, s.tree.collapsed, 0, 300, 4-s.treeScroll, 0, 1000)
}

func TestDeleteKeyNeedsVisibleSelectionAndConfirmsBigDeletes(t *testing.T) {
	s := newTestStudio(t)
	now := time.Unix(1000, 0)
	s.tree.clock = func() time.Time { return now }
	g := s.scene.Add(nil, scene.KindNode, "G")
	k := s.scene.Add(g, scene.KindNode, "K")
	other := s.scene.Add(nil, scene.KindNode, "O")
	rowsOn(s, 400)
	s.tree.collapsed[g] = true // K is hidden in a collapsed branch
	s.tree.rows, s.tree.total = treeRowsWindow(s.scene.Root, s.tree.collapsed, 0, 300, 4, 0, 1000)
	s.sel = k
	s.treeDelete(s.tree.rows)
	if !s.inTree(k) {
		t.Fatal("deleted a node that was not visible")
	}
	if s.tree.collapsed[g] {
		t.Fatal("the hidden node was not revealed")
	}
	rowsOn(s, 400)
	s.sel = other
	s.treeDelete(s.tree.rows)
	if s.inTree(other) {
		t.Fatal("visible selection not deleted")
	}
	// scrolled out of the window
	rowsOn(s, rowH+2)
	s.sel = k
	s.treeDelete(s.tree.rows)
	if !s.inTree(k) {
		t.Fatal("deleted a node scrolled out of view")
	}
	// a big subtree needs a second press within the time limit
	rowsOn(s, 400)
	big := s.scene.Add(nil, scene.KindNode, "Big")
	for i := 0; i < treeBigDelete+1; i++ {
		s.scene.Add(big, scene.KindNode, fmt.Sprint("n", i))
	}
	rowsOn(s, 4000)
	s.sel = big
	s.treeDelete(s.tree.rows)
	if !s.inTree(big) {
		t.Fatal("big delete without confirmation")
	}
	now = now.Add(treeConfirmDel + time.Second)
	s.treeDelete(s.tree.rows)
	if !s.inTree(big) {
		t.Fatal("an old confirmation counted")
	}
	now = now.Add(time.Second)
	s.treeDelete(s.tree.rows)
	if s.inTree(big) {
		t.Fatal("confirmed delete did not happen")
	}
	// instances ask too
	inst := s.scene.Add(nil, scene.KindInstance, "I")
	inst.Ref = "game/objects/x.vide.json"
	rowsOn(s, 4000)
	s.sel = inst
	s.treeDelete(s.tree.rows)
	if !s.inTree(inst) {
		t.Fatal("instance deleted without asking")
	}
	s.treeDelete(s.tree.rows)
	if s.inTree(inst) {
		t.Fatal("instance not deleted after confirming")
	}
}

// ---- time based behaviour ----

func TestHoverExpandIsTimeBased(t *testing.T) {
	s := newTestStudio(t)
	g := s.scene.Add(nil, scene.KindNode, "G")
	s.scene.Add(g, scene.KindNode, "K")
	now := time.Unix(1000, 0)
	s.tree.clock = func() time.Time { return now }
	s.tree.collapsed = map[*scene.Node]bool{g: true}
	s.tree.rect = image.Rect(0, 0, 300, 400)
	s.tree.rows, _ = treeRowsWindow(s.scene.Root, s.tree.collapsed, 0, 300, 4, 0, 100)
	tg := computeDrop(s.tree.rows, at(s.tree.rows, g, 0.5), nil, false, nil)
	// many frames in a short time: still collapsed
	for i := 0; i < 100; i++ {
		now = now.Add(2 * time.Millisecond) // 200 ms in all
		s.treeDragFeedback(tg, image.Pt(100, 200))
	}
	if !s.tree.collapsed[g] {
		t.Fatal("expanded after 200 ms")
	}
	// few frames over a long time: expanded
	now = now.Add(500 * time.Millisecond)
	s.treeDragFeedback(tg, image.Pt(100, 200))
	now = now.Add(650 * time.Millisecond)
	s.treeDragFeedback(tg, image.Pt(100, 200))
	if s.tree.collapsed[g] {
		t.Fatal("not expanded after the time passed")
	}
}

func TestEdgeScrollSpeedIndependentOfFrameRate(t *testing.T) {
	run := func(fps int) int {
		s := newTestStudio(t)
		now := time.Unix(1000, 0)
		s.tree.clock = func() time.Time { return now }
		s.tree.rect = image.Rect(0, 0, 300, 400)
		s.treeScroll = 0
		for i := 0; i < fps; i++ { // one second at the bottom edge
			now = now.Add(time.Second / time.Duration(fps))
			s.treeDragFeedback(dropTarget{}, image.Pt(100, 395))
		}
		return s.treeScroll
	}
	a, b := run(30), run(144)
	if a < 200 || abs(a-b) > 25 {
		t.Fatalf("scroll in a second: %d at 30 fps, %d at 144 fps", a, b)
	}
}

func TestDoubleClickWindowIsTime(t *testing.T) {
	tr := &treeState{}
	now := time.Unix(1000, 0)
	tr.clock = func() time.Time { return now }
	if tr.now() != now {
		t.Fatal("clock not used")
	}
}

// ---- file drop modifiers ----

func TestImageOnSpriteRowReplacesOrAddsChild(t *testing.T) {
	sp := scene.New("R")
	spr := sp.Add(nil, scene.KindSprite, "S")
	tg := dropTarget{Kind: dropInto, Parent: spr, Index: 0}
	s := &Studio{}
	if f := s.dropOnTree("a.png", projfs.KindImage, tg, false); f.onto != spr {
		t.Fatal("default must replace the texture")
	}
	if f := s.dropOnTree("a.png", projfs.KindImage, tg, true); f.onto != nil || f.parent != spr {
		t.Fatal("Alt must add a child")
	}
	// the lower/upper part adds a sibling
	tg = dropTarget{Kind: dropAfter, Parent: sp.Root, Index: 1}
	if f := s.dropOnTree("a.png", projfs.KindImage, tg, false); f.onto != nil || f.parent != sp.Root {
		t.Fatal("sibling drop")
	}
	// scripts always act on the node
	if f := s.dropOnTree("a.tdsl", projfs.KindCode, dropTarget{Kind: dropInto, Parent: spr}, true); f.onto != spr {
		t.Fatal("script onto")
	}
}

// ---- windowed rows ----

func bigTree(n int) *scene.Scene {
	sc := scene.New("R")
	var groups []*scene.Node
	for i := 0; i < 100; i++ {
		groups = append(groups, sc.Add(nil, scene.KindNode, fmt.Sprint("g", i)))
	}
	for i := 0; i < n; i++ {
		sc.Add(groups[i%100], scene.KindNode, "n")
	}
	return sc
}

func TestRowsWindowMatchesFullList(t *testing.T) {
	sc, _, _, _, _ := treeFixture()
	all := treeRows(sc.Root, nil, 0, 200, 4)
	win, total := treeRowsWindow(sc.Root, nil, 0, 200, 4, 2, 4)
	if total != len(all) || len(win) != 2 || win[0].n != all[2].n || win[0].rect != all[2].rect || win[1].idx != 3 {
		t.Fatalf("window: %d %+v", total, win)
	}
	if win[1].last || !all[len(all)-1].last {
		t.Fatal("last flag")
	}
	// the empty space below the last visible row is the root only if the last row is the end of the tree
	tg := computeDrop(win, image.Pt(5, 10000), nil, false, nil)
	if tg.Parent == sc.Root && tg.Kind == dropInto && tg.Row == -1 {
		t.Fatal("window end taken for the tree end")
	}
	tail, _ := treeRowsWindow(sc.Root, nil, 0, 200, 4, 4, 100)
	tg = computeDrop(tail, image.Pt(5, 10000), nil, false, nil)
	if tg.Parent != sc.Root || tg.Kind != dropInto || tg.Row != -1 {
		t.Fatalf("below the tree: %+v", tg)
	}
	if treeRowIndex(sc.Root, nil, all[3].n) != 3 || treeRowIndex(sc.Root, map[*scene.Node]bool{all[1].n: true}, all[2].n) != -1 {
		t.Fatal("treeRowIndex")
	}
}

func BenchmarkTreeRowsWindow100k(b *testing.B) {
	sc := bigTree(100_000)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rows, _ := treeRowsWindow(sc.Root, nil, 0, 300, 4-5000*rowH, 5000, 5040)
		computeDrop(rows, image.Pt(10, 100), nil, false, nil)
	}
}

func BenchmarkTreeRowsFull100k(b *testing.B) {
	sc := bigTree(100_000)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		treeRows(sc.Root, nil, 0, 300, 4)
	}
}
