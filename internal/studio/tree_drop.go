package studio

import (
	"errors"
	"image"

	"github.com/mefoxdev/vide-formats/scene"
)

// The geometry of dropping onto the scene tree, as pure functions (no input,
// no drawing) so that it can be tested without a window.

// treeRow is one visible row of the scene tree.
type treeRow struct {
	n     *scene.Node
	depth int
	rect  image.Rectangle // the whole row, full width, may be partly scrolled out
	open  bool            // expanded with children: the rows below are its children
	idx   int             // index among all visible rows of the tree
	last  bool            // the last row of the whole tree
}

// treeRows lists all visible rows of the tree under root, top to bottom,
// skipping the children of collapsed nodes. Rows are rowH tall, start at
// y0 and span x0..x1.
func treeRows(root *scene.Node, collapsed map[*scene.Node]bool, x0, x1, y0 int) []treeRow {
	rows, _ := treeRowsWindow(root, collapsed, x0, x1, y0, 0, 1<<30)
	return rows
}

// treeRowsWindow is treeRows for the rows with index from <= i < to only (the
// ones on screen), so a frame allocates for what it shows and not for the
// whole tree; it also returns the number of visible rows in all. Row i is at
// y0 + i*rowH. The walk itself is a plain pointer walk of the visible part.
func treeRowsWindow(root *scene.Node, collapsed map[*scene.Node]bool, x0, x1, y0, from, to int) ([]treeRow, int) {
	rows := make([]treeRow, 0, max(0, min(to-from, 256)))
	idx := 0
	var walk func(n *scene.Node, depth int)
	walk = func(n *scene.Node, depth int) {
		open := len(n.Children) > 0 && !collapsed[n]
		if idx >= from && idx < to {
			rows = append(rows, treeRow{n: n, depth: depth, rect: image.Rect(x0, y0+idx*rowH, x1, y0+(idx+1)*rowH), open: open, idx: idx})
		}
		idx++
		if open {
			for _, c := range n.Children {
				walk(c, depth+1)
			}
		}
	}
	walk(root, 0)
	if k := len(rows); k > 0 && rows[k-1].idx == idx-1 {
		rows[k-1].last = true
	}
	return rows, idx
}

// dropKind says how a drop target is shown and where the dragged thing goes.
type dropKind int

const (
	// dropNone: the mouse is not over the tree.
	dropNone dropKind = iota
	// dropBefore: a line above the row; becomes the previous sibling of the row's node.
	dropBefore
	// dropAfter: a line below the row; becomes the next sibling of the row's node.
	dropAfter
	// dropFirst: a line below an expanded row; becomes the first child of the row's node.
	dropFirst
	// dropInto: the row is highlighted; becomes the last child of the row's node.
	// For "onto" drops (a script, a map) it means the row's node itself.
	dropInto
)

// dropTarget is where a drop at some mouse position lands.
type dropTarget struct {
	Kind   dropKind
	Row    int         // index into the rows
	Parent *scene.Node // the new parent
	Index  int         // insertion index among Parent's children before the move
	Err    error       // not nil: the drop is refused for this reason
	Noop   bool        // the drop would not change anything
}

// Valid reports whether dropping here does something.
func (t dropTarget) Valid() bool { return t.Kind != dropNone && t.Err == nil && !t.Noop }

// computeDrop turns a mouse position over the tree into a drop target.
//
// The rule, by the height of the row under the mouse: the upper quarter drops
// before the row's node (a line above it), the lower quarter after it (a line
// below it, or the first child when the node is expanded, because that is
// where the line visually is), the middle half into it (it becomes the last
// child; the row is highlighted). The root has no siblings: its whole row is
// "into". A node that cannot have children (Collider, Instance) has no "into":
// its middle falls to before (upper half) or after (lower half). Below the
// last row or above the first the target is the root. With onto set (for
// scripts and maps, which go onto a node, not into the tree) the whole row is
// "into" and Index is meaningless.
//
// dragged is the node being moved (nil for a file): dropping into itself or
// its own subtree is refused, and a drop that leaves it where it is is a
// Noop. check, if not nil, is asked about every candidate (parent, index and
// whether the drop is "into") and may refuse it with a reason.
func computeDrop(rows []treeRow, p image.Point, dragged *scene.Node, onto bool, check func(parent *scene.Node, index int, into bool) error) dropTarget {
	if len(rows) == 0 {
		return dropTarget{}
	}
	row := -1
	first, last := rows[0], rows[len(rows)-1]
	switch {
	case p.Y < first.rect.Min.Y || p.Y >= last.rect.Max.Y:
		// above or below the rows: the empty space of the panel means the root
		// (if the root's row is on screen; otherwise the nearest row)
		switch {
		case p.Y < first.rect.Min.Y && first.idx > 0:
			row = 0
		case p.Y >= last.rect.Max.Y && !last.last:
			row = len(rows) - 1
		default:
			root := first.n
			for root.Parent != nil {
				root = root.Parent
			}
			t := dropTarget{Kind: dropInto, Row: -1, Parent: root, Index: len(root.Children)}
			if first.idx == 0 {
				t.Row = 0
			}
			return finishDrop(t, dragged, check)
		}
	default:
		for i, r := range rows {
			if p.Y >= r.rect.Min.Y && p.Y < r.rect.Max.Y {
				row = i
				break
			}
		}
	}
	if row < 0 {
		return dropTarget{}
	}
	r := rows[row]
	n := r.n
	rel, h := p.Y-r.rect.Min.Y, r.rect.Dy()
	t := dropTarget{Row: row, Kind: dropInto}
	if n.Parent != nil && !onto {
		switch {
		case rel < h/4:
			t.Kind = dropBefore
		case rel >= h-h/4:
			t.Kind = dropAfter
		}
		if t.Kind == dropInto && !n.Kind.CanHaveChildren() {
			t.Kind = dropBefore
			if rel >= h/2 {
				t.Kind = dropAfter
			}
		}
		if t.Kind == dropAfter && r.open {
			t.Kind = dropFirst
		}
	}
	switch t.Kind {
	case dropBefore:
		t.Parent, t.Index = n.Parent, n.Index()
	case dropAfter:
		t.Parent, t.Index = n.Parent, n.Index()+1
	case dropFirst:
		t.Parent, t.Index = n, 0
	default:
		t.Parent, t.Index = n, len(n.Children)
	}
	return finishDrop(t, dragged, check)
}

// finishDrop refuses cycles, finds no-op drops and asks check.
func finishDrop(t dropTarget, dragged *scene.Node, check func(parent *scene.Node, index int, into bool) error) dropTarget {
	if dragged != nil {
		if dragged.Contains(t.Parent) {
			t.Err = errors.New("a node cannot be put into itself or its own subtree")
		}
		if t.Err == nil && dragged.Parent != nil && t.Parent == dragged.Parent &&
			dropIndex(dragged.Parent, dragged.Index(), t.Parent, t.Index) == dragged.Index() {
			t.Noop = true
		}
	}
	if t.Err == nil && !t.Noop && check != nil {
		t.Err = check(t.Parent, t.Index, t.Kind == dropInto)
	}
	return t
}

// treeRowIndex returns the index of n among the visible rows, or -1 if it is
// hidden in a collapsed branch. It does not allocate.
func treeRowIndex(root *scene.Node, collapsed map[*scene.Node]bool, target *scene.Node) int {
	idx, found := 0, -1
	var walk func(n *scene.Node)
	walk = func(n *scene.Node) {
		if found >= 0 {
			return
		}
		if n == target {
			found = idx
			return
		}
		idx++
		if len(n.Children) > 0 && !collapsed[n] {
			for _, c := range n.Children {
				walk(c)
			}
		}
	}
	walk(root)
	return found
}
