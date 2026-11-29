package scene

import "testing"

func TestUIParenting(t *testing.T) {
	s := New("S")
	cv := s.Add(nil, KindCanvas, "UI")
	if cv.UI == nil {
		t.Fatal("canvas without ui props")
	}
	box := s.Add(cv, KindVBox, "Box")
	if !CanParent(box, KindLabel) || !CanParent(cv, KindPopup) || CanParent(box, KindPopup) {
		t.Fatal("parent rules: popups only directly in a canvas")
	}
	if CanParent(s.Root, KindLabel) || CanParent(cv, KindSprite) || CanParent(s.Root, KindCanvas) == false {
		t.Fatal("kinds do not mix: a UI node needs a UI parent, a canvas needs a plain node")
	}
	lbl := s.Add(box, KindLabel, "L")
	if CanParent(lbl, KindLabel) {
		t.Fatal("a label holds no children")
	}
	m := s.Add(cv, KindMargin, "M")
	if !CanParent(m, KindLabel) {
		t.Fatal("empty margin takes a child")
	}
	s.Add(m, KindLabel, "in")
	if CanParent(m, KindLabel) {
		t.Fatal("margin takes one child only")
	}
	body := s.Add(s.Root, KindBody, "b")
	if CanParent(body, KindCanvas) {
		t.Fatal("canvas under a body")
	}
	if s.Reparent(lbl, s.Root) {
		t.Fatal("reparented a label out of the UI")
	}
	if err := CheckUI(s.Root); err != nil {
		t.Fatal(err)
	}
	if !s.HasUI() {
		t.Fatal("HasUI")
	}
	if New("x").HasUI() {
		t.Fatal("HasUI of an empty scene")
	}
}

func TestCheckUIViolations(t *testing.T) {
	s := New("S")
	cv := s.Add(nil, KindCanvas, "UI")
	l := s.Add(cv, KindLabel, "L")
	l.Template = true
	if CheckUI(s.Root) == nil {
		t.Fatal("template UI node accepted")
	}
	l.Template = false
	l.UI = nil
	if CheckUI(s.Root) == nil {
		t.Fatal("UI node without props accepted")
	}
	// depth
	s2 := New("S")
	p := s2.Add(nil, KindCanvas, "UI")
	for i := 0; i < 40; i++ {
		p = s2.Add(p, KindVBox, "v")
	}
	if CheckUI(s2.Root) == nil {
		t.Fatal("deep UI accepted")
	}
	// UI node outside any canvas
	s3 := New("S")
	n := s3.Add(nil, KindNode, "n")
	bad := s3.newNode(KindLabel, "x")
	bad.Parent = n
	bad.UI = nil
	n.Children = append(n.Children, bad)
	if CheckUI(s3.Root) == nil {
		t.Fatal("label outside a canvas accepted")
	}
}

func TestFindUI(t *testing.T) {
	s := New("S")
	cv := s.Add(nil, KindCanvas, "UI")
	b := s.Add(s.Add(cv, KindHBox, "h"), KindButton, "target")
	if cv.FindUI("target") != b || cv.FindUI("nope") != nil {
		t.Fatal("FindUI")
	}
}

func TestFloatingKindsNeedACanvasParent(t *testing.T) {
	s := New("S")
	cv := s.Add(nil, KindCanvas, "UI")
	p := s.Add(cv, KindPanel, "p")
	for _, k := range []Kind{KindPopup, KindDialog, KindMenu} {
		if !CanParent(cv, k) || CanParent(p, k) {
			t.Errorf("%s: only a Canvas may hold it", k)
		}
	}
	d := s.Add(cv, KindDialog, "d")
	if !CanParent(d, KindLabel) {
		t.Fatal("a dialog takes content")
	}
	s.Add(d, KindLabel, "l")
	if CanParent(d, KindLabel) {
		t.Fatal("a dialog takes one content node")
	}
	sp := s.Add(cv, KindHSplit, "sp")
	s.Add(sp, KindPanel, "a")
	s.Add(sp, KindPanel, "b")
	if CanParent(sp, KindPanel) {
		t.Fatal("a split holds two")
	}
	m := s.Add(cv, KindMenu, "m")
	if CanParent(m, KindLabel) {
		t.Fatal("a menu holds no nodes: its entries are items")
	}
	if UIVersion(s.Root) != 8 {
		t.Fatal("version")
	}
	if err := CheckUI(s.Root); err != nil {
		t.Fatal(err)
	}
}
