package studio

import (
	"image"
	"testing"

	"github.com/mefoxdev/vide-formats/scene"
)

func TestPreviewFrameMath(t *testing.T) {
	avail := image.Rect(100, 50, 1100, 650) // 1000×600
	fr, disp := previewFrame(avail, 800, 400, 16)
	if disp != 1 || fr != image.Rect(200, 150, 1000, 550) {
		t.Fatalf("fits: %v %v", fr, disp)
	}
	fr, disp = previewFrame(avail, 1920, 1080, 16)
	if disp >= 1 || fr.Dx() > avail.Dx()-32 || fr.Dy() > avail.Dy()-32 {
		t.Fatalf("shrinks: %v %v", fr, disp)
	}
	if c := fr.Min.X - avail.Min.X; c != avail.Max.X-fr.Max.X && abs(c-(avail.Max.X-fr.Max.X)) > 1 {
		t.Fatalf("not centered: %v", fr)
	}
	if ratio := float64(fr.Dx()) / float64(fr.Dy()); ratio < 1.77 || ratio > 1.78 {
		t.Fatalf("aspect: %v", ratio)
	}
	if _, d := previewFrame(image.Rect(0, 0, 20, 20), 100, 100, 16); d != 0 {
		t.Fatal("no room must give no frame")
	}
	if clampPreview(1) != uiMinPreview || clampPreview(99999) != uiMaxPreview || clampPreview(500) != 500 {
		t.Fatal("clampPreview")
	}
	p := uiPreview{size: len(uiSizes), cw: 5, ch: 100000}
	if w, h := p.windowSize(); w != uiMinPreview || h != uiMaxPreview {
		t.Fatalf("custom size %d×%d", w, h)
	}
	p.size = 3
	if w, h := p.windowSize(); w != 390 || h != 844 {
		t.Fatal("phone preset")
	}
}

// previewScene: Canvas > VBox > (Label, Button), plus a Popup with a Label.
func previewScene(t *testing.T) (*Studio, map[string]*scene.Node) {
	s := newTestStudio(t)
	n := map[string]*scene.Node{}
	add := func(name string, parent *scene.Node, k scene.Kind) *scene.Node {
		c, err := s.addNewChild(parent, len(parent.Children), k, name, nil)
		if err != nil {
			t.Fatal(name, err)
		}
		n[name] = c
		return c
	}
	canvas := add("UI", s.scene.Root, scene.KindCanvas)
	vbox := add("Box", canvas, scene.KindVBox)
	vbox.UI.Anchors = [4]float64{0, 0, 1, 0}
	add("Title", vbox, scene.KindLabel)
	add("Play", vbox, scene.KindButton)
	pop := add("Pop", canvas, scene.KindPopup)
	add("Inside", pop, scene.KindLabel)
	return s, n
}

func TestPreviewBuildsPicksAndNeverMutatesTheDocument(t *testing.T) {
	s, n := previewScene(t)
	before, err := projMarshal(s)
	if err != nil {
		t.Fatal(err)
	}
	p := &s.uiPrev
	s.sel = n["Box"]
	s.ensureUIPreview()
	if !p.built || p.rt == nil || len(p.toNode) < 4 {
		t.Fatalf("not built: %d nodes", len(p.toNode))
	}
	// the Button's center picks the Button; Ctrl picks its parent
	rect := p.toUI[n["Play"]].R
	if rect.Empty() {
		t.Fatal("the button has no rectangle")
	}
	cx, cy := float64(rect.X0+rect.X1)/2, float64(rect.Y0+rect.Y1)/2
	if got := p.pickUI(cx, cy, false); got != n["Play"] {
		t.Fatalf("picked %v", got)
	}
	if got := p.pickUI(cx, cy, true); got != n["Box"] {
		t.Fatalf("parent pick: %v", got)
	}
	// outside everything but the Canvas: the Canvas
	if got := p.pickUI(100, 300, false); got != n["UI"] {
		t.Fatalf("empty area picked %v", got)
	}
	// the preview did not touch the document, and it is cached until the document changes
	after, _ := projMarshal(s)
	if string(before) != string(after) {
		t.Fatal("the preview changed the document")
	}
	first := p.rt
	s.ensureUIPreview()
	if p.rt != first {
		t.Fatal("rebuilt without a change")
	}
	n["Play"].UI.Text = "Start"
	s.touchShapes()
	s.ensureUIPreview()
	if p.rt == first {
		t.Fatal("not rebuilt after a change")
	}
	// size and scale changes rebuild with the new window
	first = p.rt
	p.size, p.scale = 3, 2 // phone portrait at 2x
	s.ensureUIPreview()
	if p.rt == first {
		t.Fatal("size change ignored")
	}
	w, h, sc := p.rt.Tree.Window()
	if w != 390 || h != 844 || sc != 2 {
		t.Fatalf("window %d×%d @%v", w, h, sc)
	}
}

func TestPreviewShowsThePopupOfTheSelection(t *testing.T) {
	s, n := previewScene(t)
	p := &s.uiPrev
	s.sel = n["Box"]
	s.ensureUIPreview()
	if !p.toUI[n["Pop"]].IsHidden() {
		t.Fatal("a popup is hidden by default")
	}
	s.sel = n["Inside"]
	s.ensureUIPreview()
	if p.toUI[n["Pop"]].IsHidden() {
		t.Fatal("the popup holding the selection must be shown")
	}
	if floatingOf(n["Inside"]) != n["Pop"] || floatingOf(n["Box"]) != nil {
		t.Fatal("floatingOf")
	}
	if !n["Pop"].UI.Hidden {
		t.Fatal("the document's popup was changed")
	}
}

func TestPreviewWithoutUICostsNothing(t *testing.T) {
	s := newTestStudio(t)
	if hasUINode(s.scene.Root) || s.uiPrev.built {
		t.Fatal("a scene without UI has a preview")
	}
	s.mode = ModeBlueprint
	if s.nextMode() != Mode2D {
		t.Fatal("Tab must skip the UI view without UI")
	}
	s.scene.Add(nil, scene.KindCanvas, "UI")
	s.touchShapes() // edits through the studio do this; the UI answer is cached by version
	if s.nextMode() != ModeUI {
		t.Fatal("Tab reaches the UI view with UI")
	}
}
