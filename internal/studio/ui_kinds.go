package studio

import (
	"errors"
	"fmt"
	"image/color"

	"github.com/mefoxdev/vide-formats/scene"
)

// UI node kinds in the studio: grouping for the add menu, the tree icon and
// color of each group, and where a new UI node goes (docs/ui.md).

// uiGroup is a group of UI kinds in the add menu.
type uiGroup struct {
	Name  string
	Icon  string // tree icon (glyphs the UI font has)
	Color color.RGBA
	Kinds []scene.Kind
}

var uiGroups = []uiGroup{
	{"Containers", "▬", color.RGBA{0x6f, 0xb1, 0xff, 0xff}, []scene.Kind{
		scene.KindHBox, scene.KindVBox, scene.KindGrid, scene.KindFlowBox, scene.KindMargin, scene.KindCenter,
		scene.KindAspectRatio, scene.KindScroll, scene.KindHSplit, scene.KindVSplit, scene.KindTabContainer, scene.KindSpacer}},
	{"Controls", "►", color.RGBA{0x7d, 0xd9, 0x8a, 0xff}, []scene.Kind{
		scene.KindButton, scene.KindCheckBox, scene.KindRadioButton, scene.KindOptionButton, scene.KindSlider, scene.KindSpinBox,
		scene.KindTextInput, scene.KindTextArea, scene.KindItemList, scene.KindProgressBar, scene.KindSpinner}},
	{"Text & Images", "▲", color.RGBA{0xf2, 0xb0, 0x5c, 0xff}, []scene.Kind{
		scene.KindLabel, scene.KindImage, scene.KindColorRect, scene.KindSeparator}},
	{"Windows", "◙", color.RGBA{0xc5, 0x9b, 0xff, 0xff}, []scene.Kind{
		scene.KindPanel, scene.KindPopup, scene.KindDialog, scene.KindMenu}},
}

// uiRootGroup is the group of the root of a UI tree.
var uiRootGroup = uiGroup{"Root", "◙", color.RGBA{0x5c, 0xd6, 0xd6, 0xff}, []scene.Kind{scene.KindCanvas}}

// uiGroupOf returns the group a UI kind belongs to (the root group for the Canvas).
func uiGroupOf(k scene.Kind) *uiGroup {
	for i := range uiGroups {
		for _, c := range uiGroups[i].Kinds {
			if c == k {
				return &uiGroups[i]
			}
		}
	}
	if k == scene.KindCanvas {
		return &uiRootGroup
	}
	return nil
}

// uiIcon returns the tree icon and color of a UI node, or ok=false for other kinds.
func uiIcon(k scene.Kind) (icon string, col color.RGBA, ok bool) {
	if g := uiGroupOf(k); g != nil {
		return g.Icon, g.Color, true
	}
	return "", color.RGBA{}, false
}

// uiPlace finds where a new UI node of the kind goes when the user adds it
// with sel selected: the selected node if it can hold the kind, else the
// nearest ancestor that can, else the first Canvas of the document that can.
// It returns nil if there is no such place (the caller then makes a Canvas).
// The second result says the node was not put where the user pointed.
func (s *Studio) uiPlace(sel *scene.Node, kind scene.Kind) (parent *scene.Node, moved bool) {
	for p := sel; p != nil; p = p.Parent {
		if s.checkPlace(p, kind, nil) == nil {
			return p, p != sel
		}
	}
	var found *scene.Node
	s.scene.Root.Walk(func(n *scene.Node, _ int) {
		if found == nil && n.Kind == scene.KindCanvas && s.checkPlace(n, kind, nil) == nil {
			found = n
		}
	})
	return found, found != nil
}

// addUINode adds a UI node of the kind next to the selection (see uiPlace). A
// document without a Canvas gets one first (a UI node needs it), under the
// root. The new node is selected; what was decided is said in the console.
func (s *Studio) addUINode(kind scene.Kind) (*scene.Node, error) {
	sel := s.sel
	if sel == nil {
		sel = s.scene.Root
	}
	if s.scene.Type == scene.DocMap && s.scene.Optimization && kind != scene.KindCanvas {
		return nil, errNoUIInMap
	}
	parent, moved := s.uiPlace(sel, kind)
	var madeCanvas *scene.Node
	if parent == nil {
		if kind == scene.KindCanvas {
			return nil, s.checkPlace(sel, kind, nil) // says why no plain Node outside a chunk is around
		} else {
			canvas, err := s.addNewChild(s.scene.Root, len(s.scene.Root.Children), scene.KindCanvas, "UI", nil)
			if err != nil {
				return nil, errNoPlaceForUI(kind, err)
			}
			madeCanvas = canvas
			parent, moved = canvas, false
			if err := s.checkPlace(parent, kind, nil); err != nil {
				s.dropCanvas(madeCanvas)
				return nil, err
			}
		}
	}
	n, err := s.addNewChild(parent, len(parent.Children), kind, string(kind), nil)
	if err != nil {
		s.dropCanvas(madeCanvas) // all or nothing: no empty Canvas is left behind
		return nil, err
	}
	if madeCanvas != nil {
		s.Logf("There was no Canvas: added %s (the root of every UI tree).", madeCanvas.Name)
	}
	s.sel = n
	s.expandTo(n)
	if s.mode != ModeUI && s.ui != nil { // show what was just made (the toolbar's UI button or Tab switch back)
		s.mode = ModeUI
		s.Logf("Viewport: UI view (the toolbar's 2D / UI buttons or Tab switch back).")
	}
	if moved {
		s.Logf("%s cannot go into %s: added to %s instead.", kind, sel.Name, parent.Name)
	} else {
		s.Logf("Added %s", n.Name)
	}
	return n, nil
}

var errNoUIInMap = errors.New("an optimized map holds chunks only: put UI in a scene or an object")

func errNoPlaceForUI(kind scene.Kind, err error) error {
	return fmt.Errorf("there is no place for %s: %v", kind, err)
}

var (
	errBadThemePath = errors.New("a theme is a document in game/themes, like game/themes/main.vide.json")
	errBadUIScale   = errors.New("the UI scale is auto, or a number from 0.5 to 8")
)

// texChanged is called when an image file the studio wrote or rescanned may
// have changed: the texture cache is dropped and the UI view rebuilds (it
// loaded images by itself).
func (s *Studio) texChanged() {
	s.tex.reset()
	s.uiVer++
}

// dropCanvas removes a Canvas addUINode made when a later step failed.
func (s *Studio) dropCanvas(c *scene.Node) {
	if c != nil && s.inTree(c) {
		if s.sel != nil && c.Contains(s.sel) {
			s.sel = c.Parent
		}
		s.scene.Remove(c)
		s.editDone()
	}
}
