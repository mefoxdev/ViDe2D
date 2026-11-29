package scene

import "testing"

func TestInsertDetachIndex(t *testing.T) {
	s := New("R")
	a, b, c := s.Add(nil, KindNode, "A"), s.Add(nil, KindNode, "B"), s.Add(nil, KindNode, "C")
	p, i := s.Detach(b)
	if p != s.Root || i != 1 || b.Parent != nil || len(s.Root.Children) != 2 {
		t.Fatalf("detach: %v %d", p, i)
	}
	if _, err := s.Insert(s.Root, 0, b); err != nil {
		t.Fatal(err)
	}
	if s.Root.Children[0] != b || a.Index() != 1 || c.Index() != 2 || b.Index() != 0 {
		t.Fatal("insert at 0")
	}
	s.Detach(c)
	s.Insert(s.Root, 99, c) //nolint // clamped
	if c.Index() != 2 {
		t.Fatalf("clamp: %d", c.Index())
	}
	if p, _ := s.Detach(s.Root); p != nil {
		t.Fatal("root detached")
	}
}

func TestInsertRenamesOnClash(t *testing.T) {
	s := New("R")
	g := s.Add(nil, KindNode, "G")
	s.Add(g, KindNode, "X")
	x := s.Add(nil, KindNode, "X")
	s.Detach(x)
	if r, err := s.Insert(g, 0, x); err != nil || !r || x.Name != "X2" {
		t.Fatalf("name %q", x.Name)
	}
}

func TestCopyNameAndClone(t *testing.T) {
	s := New("R")
	h := s.Add(nil, KindBody, "Hero")
	col := s.Add(h, KindCollider, "Box")
	h.Body.Collide = []string{"a"}
	if got := CopyName(s.Root, "Hero"); got != "Hero2" {
		t.Fatal(got)
	}
	s.Add(nil, KindNode, "Hero2")
	if got := CopyName(s.Root, "Hero2"); got != "Hero3" {
		t.Fatal(got)
	}
	cl := s.Clone(h)
	if cl.ID == h.ID || cl.Parent != nil || len(cl.Children) != 1 || cl.Children[0].Parent != cl || cl.Children[0].ID == col.ID {
		t.Fatal("clone structure")
	}
	cl.Body.Collide[0] = "z"
	cl.Children[0].Shape.W = 99
	if h.Body.Collide[0] != "a" || col.Shape.W == 99 {
		t.Fatal("clone shares data")
	}
}

func TestParentErrorMatchesCanParent(t *testing.T) {
	s := New("R")
	kinds := []Kind{KindNode, KindSprite, KindText, KindInstance, KindChunk, KindBody, KindCollider, KindCanvas, KindPanel, KindPopup, KindLabel, KindMargin}
	var parents []*Node
	for _, k := range kinds {
		parents = append(parents, s.Add(nil, k, string(k)))
	}
	for _, p := range parents {
		for _, k := range kinds {
			if (ParentError(p, k) == nil) != CanParent(p, k) {
				t.Errorf("%s in %s: ParentError=%v CanParent=%v", k, p.Kind, ParentError(p, k), CanParent(p, k))
			}
			if !CanParent(p, k) && ParentError(p, k).Error() == "" {
				t.Errorf("empty reason %s in %s", k, p.Kind)
			}
		}
	}
	if ParentError(nil, KindNode) == nil {
		t.Fatal("nil parent")
	}
}

func TestDepthHelpers(t *testing.T) {
	s := New("R")
	n := s.Add(nil, KindNode, "N")
	c := s.Add(n, KindCanvas, "C")
	p := s.Add(c, KindPanel, "P")
	l := s.Add(p, KindLabel, "L")
	if l.Depth() != 4 || s.Root.Height() != 4 || n.Contains(l) != true || l.Contains(n) {
		t.Fatal("depth/height/contains")
	}
	if c.UIDepth() != 0 || p.UIDepth() != 1 || l.UIDepth() != 2 {
		t.Fatalf("ui depth %d %d %d", c.UIDepth(), p.UIDepth(), l.UIDepth())
	}
	if UIDepthAfter(c, p) != 2 || UIDepthAfter(p, l) != 2 || UIDepthAfter(s.Root, n) != 0 {
		t.Fatalf("after %d %d", UIDepthAfter(c, p), UIDepthAfter(p, l))
	}
}

func TestInsertRefusesAttachedAndCycles(t *testing.T) {
	s := New("R")
	a := s.Add(nil, KindNode, "A")
	b := s.Add(a, KindNode, "B")
	g := s.Add(nil, KindNode, "G")
	if _, err := s.Insert(g, 0, a); err == nil || a.Parent != s.Root || len(g.Children) != 0 {
		t.Fatalf("attached node accepted: %v", err)
	}
	s.Detach(a)
	if _, err := s.Insert(b, 0, a); err == nil {
		t.Fatal("node put into its own subtree")
	}
}

func TestReinsertKeepsDuplicateNames(t *testing.T) {
	s := New("R")
	a, b := s.Add(nil, KindNode, "X"), s.Add(nil, KindNode, "Y")
	b.Name = "X" // a pre-existing clash
	s.Detach(a)
	if err := s.Reinsert(s.Root, 1, a); err != nil || a.Name != "X" || s.Root.Children[1] != a {
		t.Fatalf("%v %q", err, a.Name)
	}
}
