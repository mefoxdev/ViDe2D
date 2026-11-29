package studio

import (
	"errors"
	"fmt"
	"path"
	"strings"
	"unicode"

	"github.com/mefoxdev/vide-formats/phys"
	"github.com/mefoxdev/vide-formats/project"
	"github.com/mefoxdev/vide-formats/scene"
	"github.com/mefoxdev/vide-formats/uispec"
)

// Scene tree operations. Each one works on the document model only (no input,
// no drawing), returns an error that says why it was refused, and leaves the
// document unchanged when it fails. The selection stays valid and the dirty
// flag is set. That keeps every edit in one place, so that an undo
// layer can wrap these functions later (the studio has no undo for node
// edits yet, see .техдолг).

// maxTreeDepth is the deepest node level the project loader accepts (the root
// is level 0; the loader's limit of 64 also counts the empty child list of
// the deepest node, so the last level is 63).
const maxTreeDepth = 63

// maxNodeName is the longest node name the studio accepts when renaming.
const maxNodeName = 64

// maxDocNodes is the most nodes the project loader accepts in a document.
const maxDocNodes = 100_000

// docProblem returns what would make the whole current document unsaveable or
// unloadable: the rules saveDoc applies plus a round trip through the loader
// (depth, node count, names). It is expensive (the document is serialized
// and parsed), so edits do not call it: they check what they touch
// (editProblem) and saveDoc does this full check, which is what guarantees
// that a file the studio writes can be loaded again.
func (s *Studio) docProblem() error {
	if msg := mapProblem(s.scene); msg != "" {
		return errors.New(msg)
	}
	if err := s.scene.CheckStructure(); err != nil {
		return err
	}
	data, err := project.Marshal(s.scene)
	if err != nil {
		return err
	}
	if _, err := project.Unmarshal(data); err != nil {
		return errors.New(strings.TrimPrefix(err.Error(), "invalid project file: "))
	}
	return nil
}

// scopeProblem checks the subtree of p (the node an edit put something
// into) against the rules of Body, Collider and UI nodes. It reports the
// first violation only, which is why tryEdit does not rely on it alone.
func scopeProblem(p *scene.Node) error {
	if err := scene.CheckBodies(p); err != nil {
		return err
	}
	return scene.CheckUI(p)
}

// nodeCount returns the number of nodes of the document.
func (s *Studio) nodeCount() int {
	n := 0
	s.scene.Root.Walk(func(*scene.Node, int) { n++ })
	return n
}

// overflowBelow describes the first object in the subtree of n (attached
// somewhere inside chunk c) that sticks out of the chunk, or "". Unlike
// scene.ChunkOverflow it looks only at n, so an object that already stuck out
// elsewhere in the chunk does not hide a new one.
func overflowBelow(n, c *scene.Node, size int) string {
	ox, oy := 0, 0
	for p := n.Parent; p != nil && p != c; p = p.Parent {
		ox, oy = ox+p.X, oy+p.Y
	}
	var walk func(n *scene.Node, ox, oy int) string
	walk = func(n *scene.Node, ox, oy int) string {
		x, y := ox+n.X, oy+n.Y
		if n.HasBox() && (x < 0 || y < 0 || x+n.W > size || y+n.H > size) {
			return "\"" + n.Name + "\" sticks out of chunk " + c.Name
		}
		for _, ch := range n.Children {
			if m := walk(ch, x, y); m != "" {
				return m
			}
		}
		return ""
	}
	return walk(n, ox, oy)
}

// tryEdit applies an edit that puts moved (a node, after apply attached to
// parent) into parent and keeps it if what it touches stays valid; otherwise it
// calls undo and returns the reason. It checks, without serializing the
// document:
//   - the subtree of parent against CheckBodies and CheckUI. If that subtree
//     was valid before, any violation is the edit's; if it was already
//     broken, only a different first violation counts (a tree that is already
//     broken is still editable, and the precise rules of checkPlace and the
//     checks below do not depend on this first-violation comparison);
//   - for a map chunk, that the moved subtree stays inside the chunk;
//   - the node count.
//
// A plain reorder cannot break any of this and does not come here.
func (s *Studio) tryEdit(parent, moved *scene.Node, apply, undo func()) error {
	before := scopeProblem(parent)
	apply()
	err := scopeProblem(parent)
	if err != nil && before != nil && err.Error() == before.Error() {
		err = nil
	}
	if err == nil && s.scene.Type == scene.DocMap && s.scene.Optimization {
		if c := chunkAt(moved); c != nil {
			if msg := overflowBelow(moved, c, s.scene.ChunkSize()); msg != "" {
				err = errors.New(msg)
			}
		}
	}
	if err == nil && s.nodeCount() > maxDocNodes {
		err = fmt.Errorf("a document can have at most %d nodes", maxDocNodes)
	}
	if err != nil {
		undo()
		return err
	}
	s.editDone()
	return nil
}

// editDone is what every successful tree edit ends with. The document is
// marked changed at once (a periodic comparison with the saved copy corrects
// the flag within a third of a second if the edit was undone by another one),
// so no edit serializes the document.
func (s *Studio) editDone() {
	s.touchShapes()
	s.fixSelection()
	s.dirty = true
}

// fixSelection makes the selection point at a node that is in the tree
// (the root if it was removed with its parent) and drops other state that
// refers to nodes.
func (s *Studio) fixSelection() {
	if !s.inTree(s.sel) {
		s.sel = s.scene.Root
	}
	if s.dragging != nil && !s.inTree(s.dragging) {
		s.dragging = nil
	}
	if s.tree.renaming != nil && !s.inTree(s.tree.renaming) {
		s.tree.renaming = nil
	}
	for n := range s.tree.collapsed {
		if !s.inTree(n) {
			delete(s.tree.collapsed, n)
		}
	}
}

func (s *Studio) inTree(n *scene.Node) bool {
	return n != nil && s.scene.Root.Contains(n)
}

// chunkAt returns the map chunk n is in (or is), or nil.
func chunkAt(n *scene.Node) *scene.Node {
	for p := n; p != nil; p = p.Parent {
		if p.Kind == scene.KindChunk {
			return p
		}
	}
	return nil
}

// checkPlace reports why a node of the given kind cannot be put directly
// under parent. sub is the existing node being moved (nil for a new one); it
// gives the height of the subtree for the depth limits. It does not look at
// where the node comes from: the cycle and root rules are in checkMove.
func (s *Studio) checkPlace(parent *scene.Node, kind scene.Kind, sub *scene.Node) error {
	if parent == nil {
		return errors.New("there is no node to put it into")
	}
	if err := scene.ParentError(parent, kind); err != nil {
		return err
	}
	root := s.scene.Root
	if kind == scene.KindChunk && (parent != root || s.scene.Type != scene.DocMap) {
		return errors.New("a Chunk can only be placed directly in a map")
	}
	if s.scene.Type == scene.DocMap && s.scene.Optimization && parent == root && kind != scene.KindChunk {
		return errors.New("in an optimized map objects live inside chunks: put it into a chunk")
	}
	if kind == scene.KindCollider && parent.Kind == scene.KindBody && (sub == nil || sub.Parent != parent) && len(parent.Colliders()) >= phys.MaxColliders {
		return fmt.Errorf("a body can have at most %d colliders", phys.MaxColliders)
	}
	h := 0
	if sub != nil {
		h = s.subtreeHeight(sub)
	}
	if parent.Depth()+1+h > maxTreeDepth {
		return fmt.Errorf("the tree would be nested deeper than %d levels", maxTreeDepth)
	}
	if scene.IsUIKind(kind) {
		d := 0
		if kind != scene.KindCanvas {
			d = parent.UIDepth() + 1
		}
		if sub != nil {
			d = scene.UIDepthAfter(parent, sub)
		}
		if d > uispec.MaxDepth {
			return fmt.Errorf("UI nodes would be nested deeper than %d levels", uispec.MaxDepth)
		}
	}
	return nil
}

// checkMove reports why n cannot be moved under parent (a quick check that
// does not change anything; moveNode also validates the whole document).
func (s *Studio) checkMove(n, parent *scene.Node) error {
	switch {
	case n == nil || !s.inTree(n):
		return errors.New("there is nothing to move")
	case n == s.scene.Root:
		return errors.New("the root cannot be moved")
	case parent == nil:
		return errors.New("there is no node to put it into")
	case n.Contains(parent):
		if n == parent {
			return errors.New("a node cannot be put into itself")
		}
		return errors.New("a node cannot be put into its own subtree")
	case parent == n.Parent:
		return nil // only the order changes: the kind already fits
	}
	return s.checkPlace(parent, n.Kind, n)
}

// dropIndex converts an insertion index (a position among the children of the
// target parent as they are before the move, as a drop indicator shows it)
// into the index n gets after it is taken out of its old place.
func dropIndex(oldParent *scene.Node, oldIdx int, parent *scene.Node, idx int) int {
	idx = min(max(idx, 0), len(parent.Children))
	if parent == oldParent && oldIdx < idx {
		idx--
	}
	return idx
}

// moveOffset says how n's own X, Y change when it goes from oldP to newP.
// The node stays where it is in scene coordinates (the offset is the
// difference of the two parents' scene positions), except that
//   - UI nodes keep their anchors and offsets untouched (they are laid out by
//     their parent, not placed by X, Y);
//   - going into a map chunk other than the one it was in, the node keeps its
//     position relative to the chunk (a world position is meaningless there:
//     the chunk is a different part of the map).
func moveOffset(n, oldP, newP *scene.Node) (dx, dy int) {
	if scene.IsUIKind(n.Kind) || oldP == newP {
		return 0, 0
	}
	if c := chunkAt(newP); c != nil && c != chunkAt(oldP) {
		return 0, 0
	}
	ox, oy := oldP.WorldPos()
	nx, ny := newP.WorldPos()
	return ox - nx, oy - ny
}

// moveNode moves n (with its subtree) under parent so that it becomes child
// number index of parent (an insertion index counted before the move, see
// dropIndex). Reordering inside the same parent is a move with parent ==
// n.Parent. A name that clashes with a sibling is made unique. The node and
// its selection are preserved. On error nothing is changed.
func (s *Studio) moveNode(n, parent *scene.Node, index int) error {
	if err := s.checkMove(n, parent); err != nil {
		return err
	}
	oldP, oldIdx := n.Parent, n.Index()
	idx := dropIndex(oldP, oldIdx, parent, index)
	if parent == oldP && idx == oldIdx {
		return nil // nothing changes
	}
	if parent == oldP { // a plain reorder: nothing can become invalid, and the name stays
		s.scene.Detach(n)
		_ = s.scene.Reinsert(parent, idx, n)
		s.editDone()
		return nil
	}
	oldX, oldY, oldName := n.X, n.Y, n.Name
	dx, dy := moveOffset(n, oldP, parent)
	return s.tryEdit(parent, n, func() {
		s.scene.Detach(n)
		n.X, n.Y = n.X+dx, n.Y+dy
		_, _ = s.scene.Insert(parent, idx, n)
	}, func() {
		s.scene.Detach(n)
		n.X, n.Y, n.Name = oldX, oldY, oldName
		_ = s.scene.Reinsert(oldP, oldIdx, n)
	})
}

// reorderNode moves n by delta places among its siblings (-1 up, +1 down).
func (s *Studio) reorderNode(n *scene.Node, delta int) error {
	if n == nil || n.Parent == nil {
		return errors.New("the root has no siblings")
	}
	to := n.Index() + delta
	if to < 0 || to >= len(n.Parent.Children) {
		return errors.New("already at the " + map[bool]string{true: "top", false: "bottom"}[delta < 0])
	}
	if delta > 0 {
		to++ // an insertion index counts positions before the move
	}
	return s.moveNode(n, n.Parent, to)
}

// duplicateNode inserts a copy of n (the whole subtree; a Body brings its
// Colliders) right after it, under a unique name, at the same position, and
// returns it. The root and map chunks (their coordinates are unique) cannot be
// duplicated.
func (s *Studio) duplicateNode(n *scene.Node) (*scene.Node, error) {
	switch {
	case n == nil || !s.inTree(n):
		return nil, errors.New("there is nothing to duplicate")
	case n.Parent == nil:
		return nil, errors.New("the root cannot be duplicated")
	case n.Kind == scene.KindChunk:
		return nil, errors.New("a chunk cannot be duplicated: every chunk has its own place (add one with + Chunk)")
	}
	parent := n.Parent
	if err := s.checkPlace(parent, n.Kind, n); err != nil {
		return nil, err
	}
	if cnt := s.nodeCount(); cnt+countNodes(n) > maxDocNodes {
		return nil, fmt.Errorf("a document can have at most %d nodes", maxDocNodes)
	}
	c := s.scene.Clone(n)
	c.Name = scene.CopyName(parent, n.Name)
	err := s.tryEdit(parent, c, func() { _ = s.scene.Reinsert(parent, n.Index()+1, c) }, func() { s.scene.Detach(c) })
	if err != nil {
		return nil, err
	}
	return c, nil
}

// deleteNode removes n and its subtree. The root cannot be removed. The
// selection moves to the parent if it was inside the removed part.
func (s *Studio) deleteNode(n *scene.Node) error {
	if n == nil || !s.inTree(n) {
		return errors.New("there is nothing to delete")
	}
	if n.Parent == nil {
		return errors.New("the root cannot be deleted")
	}
	p := n.Parent
	selIn := n.Contains(s.sel)
	s.scene.Remove(n)
	if selIn {
		s.sel = p
	}
	s.editDone()
	return nil
}

// validNodeName trims a node name and checks it the way the studio accepts
// names: not empty, at most maxNodeName characters, no control characters.
func validNodeName(name string) (string, error) {
	name = strings.TrimSpace(name)
	switch {
	case name == "":
		return "", errors.New("a name cannot be empty")
	case len([]rune(name)) > maxNodeName:
		return "", fmt.Errorf("a name can have at most %d characters", maxNodeName)
	case strings.ContainsFunc(name, unicode.IsControl):
		return "", errors.New("a name cannot have control characters")
	}
	return name, nil
}

// renameNode renames n; a name that a sibling already has gets a number
// (see scene.Rename). It returns the name n ended up with.
func (s *Studio) renameNode(n *scene.Node, name string) (string, error) {
	name, err := validNodeName(name)
	if err != nil {
		return "", err
	}
	if n == nil || !s.inTree(n) {
		return "", errors.New("there is nothing to rename")
	}
	if name == n.Name {
		return n.Name, nil
	}
	s.scene.Rename(n, name)
	s.dirty = true
	return n.Name, nil
}

// addNewChild creates a node of the given kind as child number index of
// parent, runs init on it and keeps it if the document stays valid.
func (s *Studio) addNewChild(parent *scene.Node, index int, kind scene.Kind, name string, init func(n *scene.Node)) (*scene.Node, error) {
	if err := s.checkPlace(parent, kind, nil); err != nil {
		return nil, err
	}
	var n *scene.Node
	// the node is built detached (scene.Add appends, so it is detached again
	// before tryEdit places it at its index)
	build := func() *scene.Node {
		n = s.scene.Add(parent, kind, name)
		if init != nil {
			init(n)
		}
		s.scene.Detach(n)
		return n
	}
	n = build()
	err := s.tryEdit(parent, n, func() { _, _ = s.scene.Insert(parent, index, n) }, func() { s.scene.Detach(n) })
	if err != nil {
		return nil, err
	}
	return n, nil
}

// countNodes returns the number of nodes in the subtree of n.
func countNodes(n *scene.Node) int {
	c := 0
	n.Walk(func(*scene.Node, int) { c++ })
	return c
}

// subtreeHeight is n.Height(), remembered while n is being dragged (a drag
// asks every frame).
func (s *Studio) subtreeHeight(n *scene.Node) int {
	t := &s.tree
	if t.drag != n {
		return n.Height()
	}
	if t.dragH == nil || t.dragHFor != n {
		h := n.Height()
		t.dragH, t.dragHFor = &h, n
	}
	return *t.dragH
}

// instantiate adds an Instance of the object document ref as child number
// index of parent, at the position x, y (relative to the parent).
func (s *Studio) instantiate(ref string, parent *scene.Node, index, x, y int) (*scene.Node, error) {
	if !s.canInstance(ref) {
		return nil, fmt.Errorf("%s cannot be added here: an object cannot contain itself", objectLabel(ref))
	}
	if s.refScene(ref) == nil {
		return nil, fmt.Errorf("%s is missing or cannot be loaded", ref)
	}
	return s.addNewChild(parent, index, scene.KindInstance, baseNoExt(ref), func(n *scene.Node) {
		n.Ref, n.X, n.Y = ref, x, y
	})
}

// addSprite adds a Sprite showing the image rel (sized to the image) as child
// number index of parent, at x, y relative to the parent.
func (s *Studio) addSprite(rel string, parent *scene.Node, index, x, y int) (*scene.Node, error) {
	img := s.tex.get(rel)
	if img == nil {
		return nil, fmt.Errorf("%s cannot be used: %v", rel, s.tex.failed[rel])
	}
	b := img.Bounds()
	name := strings.TrimSuffix(path.Base(rel), path.Ext(rel))
	return s.addNewChild(parent, index, scene.KindSprite, name, func(n *scene.Node) {
		n.Texture, n.W, n.H, n.X, n.Y = rel, b.Dx(), b.Dy(), x, y
	})
}

// textureError explains why the image rel cannot become n's texture, or nil.
func (s *Studio) textureError(n *scene.Node, rel string) error {
	if n == nil || n.Kind != scene.KindSprite {
		return errors.New("only a Sprite has a texture")
	}
	if s.tex.get(rel) == nil {
		return fmt.Errorf("%s cannot be used: %v", rel, s.tex.failed[rel])
	}
	return nil
}

// scriptError explains why the script rel cannot be assigned to n, or nil.
func (s *Studio) scriptError(n *scene.Node, rel string) error {
	switch {
	case n == nil:
		return errors.New("there is no node to give the script to")
	case n.Kind == scene.KindCollider:
		return errors.New("a Collider has no script: it is data of its Body")
	case !s.scriptExists(rel):
		return fmt.Errorf("script %s does not exist", rel)
	}
	return nil
}
