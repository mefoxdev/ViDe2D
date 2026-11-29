package scene

import (
	"fmt"
	"strings"

	"github.com/mefoxdev/vide-formats/uispec"
)

// Tree-editing helpers: the building blocks of the studio's scene tree
// operations (move, duplicate, instantiate). They change the tree only; the
// rules about what may go where are CanParent / ParentError and
// CheckStructure.

// Index returns the position of n among its parent's children, or -1 for a
// node without a parent.
func (n *Node) Index() int {
	if n == nil || n.Parent == nil {
		return -1
	}
	for i, c := range n.Parent.Children {
		if c == n {
			return i
		}
	}
	return -1
}

// Contains reports whether other is n itself or lies in the subtree of n.
func (n *Node) Contains(other *Node) bool {
	for p := other; p != nil; p = p.Parent {
		if p == n {
			return true
		}
	}
	return false
}

// Depth is the number of ancestors of n (the root has depth 0).
func (n *Node) Depth() int {
	d := 0
	for p := n.Parent; p != nil; p = p.Parent {
		d++
	}
	return d
}

// Height is the number of levels below n (a leaf has height 0).
func (n *Node) Height() int {
	h := 0
	for _, c := range n.Children {
		h = max(h, c.Height()+1)
	}
	return h
}

// UIDepth is the nesting of a UI node below its Canvas (the Canvas is 0), as
// CheckUI counts it; 0 for a node that is not inside a UI node.
func (n *Node) UIDepth() int {
	d := 0
	for p := n; p != nil && IsUIKind(p.Kind) && p.Kind != KindCanvas; p = p.Parent {
		d++
	}
	return d
}

// uiHeight is Height counting UI children only.
func (n *Node) uiHeight() int {
	h := 0
	for _, c := range n.Children {
		if IsUIKind(c.Kind) {
			h = max(h, c.uiHeight()+1)
		}
	}
	return h
}

// Detach takes n out of its parent and returns the parent and the position it
// had; the subtree stays intact. The root (no parent) is not touched.
func (s *Scene) Detach(n *Node) (parent *Node, index int) {
	if n == nil || n.Parent == nil {
		return nil, -1
	}
	parent, index = n.Parent, n.Index()
	if index >= 0 {
		parent.Children = append(parent.Children[:index], parent.Children[index+1:]...)
	}
	n.Parent = nil
	return parent, index
}

// Insert puts the detached node n into parent at index (clamped to the
// range). If a sibling already has n's name, n is renamed to a unique one
// (as Add does). It reports whether it renamed n. A node that already has a
// parent (it would be in two places) or that is an ancestor of parent is
// refused with an error. The caller checks CanParent.
func (s *Scene) Insert(parent *Node, index int, n *Node) (renamed bool, err error) {
	if err := s.insertable(parent, n); err != nil {
		return false, err
	}
	if name := uniqueName(parent, n.Name); name != n.Name {
		n.Name, renamed = name, true
	}
	s.place(parent, index, n)
	return renamed, nil
}

// Reinsert is Insert that keeps the name even if a sibling has it too: for a
// node put back where it was or reordered inside its parent.
func (s *Scene) Reinsert(parent *Node, index int, n *Node) error {
	if err := s.insertable(parent, n); err != nil {
		return err
	}
	s.place(parent, index, n)
	return nil
}

func (s *Scene) insertable(parent, n *Node) error {
	switch {
	case parent == nil || n == nil:
		return fmt.Errorf("nothing to insert")
	case n.Parent != nil:
		return fmt.Errorf("%q is already in the tree: detach it first", n.Name)
	case n.Contains(parent):
		return fmt.Errorf("%q cannot be put into itself", n.Name)
	}
	return nil
}

func (s *Scene) place(parent *Node, index int, n *Node) {
	index = min(max(index, 0), len(parent.Children))
	n.Parent = parent
	parent.Children = append(parent.Children, nil)
	copy(parent.Children[index+1:], parent.Children[index:])
	parent.Children[index] = n
}

// CopyName returns a name for a copy of a node called name that is unique
// among parent's children: "Hero" gives "Hero2", "Hero2" gives "Hero3"
// (trailing digits are replaced, not appended).
func CopyName(parent *Node, name string) string {
	base := strings.TrimRight(name, "0123456789")
	if base == "" {
		base = name
	}
	taken := map[string]bool{}
	for _, c := range parent.Children {
		taken[c.Name] = true
	}
	for i := 2; ; i++ {
		if n := fmt.Sprintf("%s%d", base, i); !taken[n] {
			return n
		}
	}
}

// Clone returns a deep copy of n and its subtree with new IDs, no parent and
// the same name. Bodies, shapes and UI properties are copied, not shared.
func (s *Scene) Clone(n *Node) *Node {
	c := *n
	s.nextID++
	c.ID = s.nextID
	c.Parent = nil
	c.Body = n.Body.Clone()
	c.Shape = n.Shape.Clone()
	if n.UI != nil {
		p := *n.UI
		p.Items = append([]string(nil), n.UI.Items...)
		if n.UI.Color != nil {
			col := *n.UI.Color
			p.Color = &col
		}
		if n.UI.Color2 != nil {
			col := *n.UI.Color2
			p.Color2 = &col
		}
		c.UI = &p
	}
	c.Children = make([]*Node, 0, len(n.Children))
	for _, ch := range n.Children {
		cc := s.Clone(ch)
		cc.Parent = &c
		c.Children = append(c.Children, cc)
	}
	return &c
}

// ParentError explains why a node of the given kind cannot be a child of
// parent, or returns nil when CanParent allows it. A full parent (UI nodes
// have child limits) is reported too.
func ParentError(parent *Node, kind Kind) error {
	if parent == nil {
		return fmt.Errorf("there is no node to put it into")
	}
	if CanParent(parent, kind) {
		return nil
	}
	switch {
	case IsUIKind(kind):
		switch {
		case kind == KindCanvas:
			return fmt.Errorf("a Canvas can only be placed under a plain Node, outside map chunks")
		case kind == KindPopup:
			return fmt.Errorf("a Popup can only be a direct child of a Canvas")
		case !IsUIKind(parent.Kind):
			return fmt.Errorf("a %s is a UI node: it can only be inside a Canvas or another UI node", kind)
		}
		pk := uispec.Kind(parent.Kind)
		if !pk.CanHaveChildren() {
			return fmt.Errorf("a %s cannot have children", parent.Kind)
		}
		return fmt.Errorf("%s %q is full (at most %d children)", parent.Kind, parent.Name, pk.MaxChildren())
	case IsUIKind(parent.Kind):
		return fmt.Errorf("a %s cannot be inside a UI node (%s %q): UI nodes only hold UI nodes", kind, parent.Kind, parent.Name)
	case kind == KindCollider:
		return fmt.Errorf("a Collider can only be a direct child of a Body")
	case parent.Kind == KindCollider:
		return fmt.Errorf("a Collider cannot have children")
	case parent.Kind == KindInstance:
		return fmt.Errorf("an Instance cannot have children: it shows the content of its object")
	}
	return fmt.Errorf("a %s cannot be inside a %s", kind, parent.Kind)
}

// UIDepthAfter is the UI nesting the deepest UI node of n's subtree would
// have if n were put under parent (see CheckUI and uispec.MaxDepth).
func UIDepthAfter(parent, n *Node) int {
	if !IsUIKind(n.Kind) {
		return 0
	}
	base := 0
	if n.Kind != KindCanvas {
		base = parent.UIDepth() + 1
	}
	return base + n.uiHeight()
}
