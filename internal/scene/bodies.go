package scene

import (
	"fmt"

	"github.com/mefoxdev/vide-formats/phys"
)

// CanParent reports whether a node of the given kind may be a child of parent.
// A Collider belongs only directly under a Body, and neither a Collider nor an
// Instance holds children (docs/physics.md).
func CanParent(parent *Node, kind Kind) bool {
	if parent == nil {
		return false
	}
	if IsUIKind(kind) {
		return canParentUI(parent, kind)
	}
	if IsUIKind(parent.Kind) {
		return false
	}
	if kind == KindCollider {
		return parent.Kind == KindBody
	}
	return parent.Kind.CanHaveChildren()
}

// CheckBodies verifies everything the format requires of Body and Collider
// nodes and returns a description of the first violation. It is the one place
// where these rules live: project.Unmarshal calls it after reading a file, and
// editors call it before writing one, so a tree it accepts always loads again.
// The rules: the root is not a Collider; a Collider is a direct child of a Body, has no children, no
// script, tag or template flag, and a valid shape (a mask is decoded and baked);
// a Body (also the root of an object, see CheckStructure) has at most phys.MaxColliders colliders and phys.MaxBodyPrims baked
// rectangles in all of them, and a valid collide list; body data only on Body
// nodes and shapes only on Collider nodes.
func CheckBodies(root *Node) error {
	var err error
	root.Walk(func(n *Node, depth int) {
		if err != nil {
			return
		}
		switch {
		case n.Kind == KindCollider && (n.Parent == nil || n.Parent.Kind != KindBody):
			err = fmt.Errorf("collider %q must be a direct child of a Body", n.Name)
		case n.Kind == KindCollider && len(n.Children) > 0:
			err = fmt.Errorf("collider %q cannot have children", n.Name)
		case n.Kind == KindCollider && (n.Script != "" || n.Tag != "" || n.Template):
			err = fmt.Errorf("collider %q cannot have a script, a tag or the template flag", n.Name)
		case n.Kind == KindCollider && n.Shape == nil:
			err = fmt.Errorf("collider %q has no shape", n.Name)
		case n.Kind != KindCollider && n.Shape != nil:
			err = fmt.Errorf("%q is not a Collider but has a shape", n.Name)
		case n.Kind == KindBody && n.Body == nil:
			err = fmt.Errorf("body %q has no body data", n.Name)
		case n.Kind != KindBody && n.Body != nil:
			err = fmt.Errorf("%q is not a Body but has body data", n.Name)
		case depth == 0 && n.Kind == KindCollider:
			err = fmt.Errorf("the root cannot be a %s", n.Kind)
		case n.Kind == KindInstance && len(n.Children) > 0:
			err = fmt.Errorf("instance %q cannot have children", n.Name)
		case n.Kind == KindBody:
			err = checkBody(n)
		}
	})
	return err
}

func checkBody(n *Node) error {
	if e := n.Body.Validate(); e != nil {
		return fmt.Errorf("body %q: %w", n.Name, e)
	}
	cols := n.Colliders()
	if len(cols) > phys.MaxColliders {
		return fmt.Errorf("body %q has %d colliders, at most %d", n.Name, len(cols), phys.MaxColliders)
	}
	total := 0
	for _, c := range cols {
		if c.Shape == nil {
			continue // reported for the collider itself
		}
		prims, e := c.Shape.Prims() // decodes and bakes a mask
		if e != nil {
			return fmt.Errorf("collider %q: %w", c.Name, e)
		}
		total += len(prims)
	}
	if total > phys.MaxBodyPrims {
		return fmt.Errorf("body %q has more than %d collision rectangles in all its colliders", n.Name, phys.MaxBodyPrims)
	}
	return nil
}

// HasBodies reports whether the tree has a Body or Collider node, that is,
// whether the document needs project format version 6.
func HasBodies(root *Node) bool {
	found := false
	root.Walk(func(n *Node, _ int) {
		if n.Kind == KindBody || n.Kind == KindCollider {
			found = true
		}
	})
	return found
}

// ShapeBounds returns the box of a Collider relative to the Collider's own X, Y:
// a rect or mask starts at (0, 0), a circle is centred on it.
func ShapeBounds(s *phys.Shape) (x, y, w, h int) {
	switch s.Kind {
	case phys.ShapeCircle:
		return -s.R, -s.R, 2 * s.R, 2 * s.R
	default:
		return 0, 0, s.W, s.H
	}
}

// ObjectRootKinds are the kinds the root node of an object document may have.
// A scene or a map has a plain Node root. An Instance cannot be a root (its
// content would come from another object: an object "based on" another object
// is not supported), nor a Chunk or a Collider.
var ObjectRootKinds = []Kind{KindNode, KindSprite, KindText, KindBody}

// CheckStructure is CheckBodies plus the rules about the root that depend on the
// document type: only an object may have a root other than a plain Node, and
// then one of ObjectRootKinds.
func (s *Scene) CheckStructure() error {
	k := s.Root.Kind
	if k != KindNode {
		if s.Type != DocObject {
			return fmt.Errorf("the root of a %s must be a plain Node, not a %s", s.Type, k)
		}
		ok := false
		for _, a := range ObjectRootKinds {
			ok = ok || a == k
		}
		if !ok {
			return fmt.Errorf("an object cannot be based on a %s", k)
		}
	}
	if err := CheckUI(s.Root); err != nil {
		return err
	}
	return CheckBodies(s.Root)
}
