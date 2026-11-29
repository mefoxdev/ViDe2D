package scene

import (
	"fmt"

	"github.com/mefoxdev/vide-formats/uispec"
)

// The UI node kinds (format version 7, docs/ui.md). They carry Node.UI.
const (
	KindCanvas      = Kind(uispec.Canvas)
	KindPanel       = Kind(uispec.Panel)
	KindLabel       = Kind(uispec.Label)
	KindButton      = Kind(uispec.Button)
	KindCheckBox    = Kind(uispec.CheckBox)
	KindSlider      = Kind(uispec.Slider)
	KindProgressBar = Kind(uispec.ProgressBar)
	KindImage       = Kind(uispec.Image)
	KindTextInput   = Kind(uispec.TextInput)
	KindHBox        = Kind(uispec.HBox)
	KindVBox        = Kind(uispec.VBox)
	KindGrid        = Kind(uispec.Grid)
	KindMargin      = Kind(uispec.Margin)
	KindCenter      = Kind(uispec.Center)
	KindScroll      = Kind(uispec.Scroll)
	KindSpacer      = Kind(uispec.Spacer)
	KindItemList    = Kind(uispec.ItemList)
	KindPopup       = Kind(uispec.Popup)

	// version 8
	KindSeparator    = Kind(uispec.Separator)
	KindColorRect    = Kind(uispec.ColorRect)
	KindRadioButton  = Kind(uispec.RadioButton)
	KindOptionButton = Kind(uispec.OptionButton)
	KindTabContainer = Kind(uispec.TabContainer)
	KindSpinBox      = Kind(uispec.SpinBox)
	KindTextArea     = Kind(uispec.TextArea)
	KindFlowBox      = Kind(uispec.FlowBox)
	KindAspectRatio  = Kind(uispec.AspectRatio)
	KindHSplit       = Kind(uispec.HSplit)
	KindVSplit       = Kind(uispec.VSplit)
	KindSpinner      = Kind(uispec.Spinner)
	KindMenu         = Kind(uispec.Menu)
	KindDialog       = Kind(uispec.Dialog)
)

// IsUIKind reports whether k is one of the UI kinds.
func IsUIKind(k Kind) bool { return uispec.IsUI(string(k)) }

// UIKinds lists the UI kinds in a stable order, for editors' menus.
func UIKinds() []Kind {
	out := make([]Kind, len(uispec.All))
	for i, k := range uispec.All {
		out[i] = Kind(k)
	}
	return out
}

// canParentUI: a Canvas lives under a plain Node (not inside a map chunk, see
// CheckUI); any other UI node lives under a UI node that can hold children and
// has room.
func canParentUI(parent *Node, kind Kind) bool {
	if kind == KindCanvas {
		return parent.Kind == KindNode && !inChunk(parent)
	}
	if uispec.Kind(kind).Floating() { // a pop-up floats above everything: it belongs directly to the Canvas
		return parent.Kind == KindCanvas
	}
	if !IsUIKind(parent.Kind) {
		return false
	}
	pk := uispec.Kind(parent.Kind)
	return pk.CanHaveChildren() && len(parent.Children) < pk.MaxChildren()
}

func inChunk(n *Node) bool {
	for p := n; p != nil; p = p.Parent {
		if p.Kind == KindChunk {
			return true
		}
	}
	return false
}

// HasUI reports whether the document needs format version 7 for its content:
// a UI node, or a scene UI setting.
func (s *Scene) HasUI() bool {
	if s.UIScale != 0 || s.Theme != "" {
		return true
	}
	found := false
	s.Root.Walk(func(n *Node, _ int) {
		if IsUIKind(n.Kind) {
			found = true
		}
	})
	return found
}

// CheckUI verifies the rules of the UI nodes of a tree and returns the first
// violation: a Canvas sits under a plain Node outside of map chunks and is not
// a template; other UI nodes sit under UI nodes that take them (Margin, Center,
// Scroll and Popup hold one child, leaf kinds none); depth below a Canvas is
// at most uispec.MaxDepth; at most uispec.MaxChildren children and
// uispec.MaxNodes UI nodes; UI nodes are not templates and not alive.
func CheckUI(root *Node) error {
	total := 0
	var err error
	var walk func(n *Node, depth int)
	walk = func(n *Node, depth int) {
		if err != nil {
			return
		}
		ui := IsUIKind(n.Kind)
		if !ui {
			if n.UI != nil {
				err = fmt.Errorf("%q: only UI nodes have ui properties", n.Name)
				return
			}
			for _, c := range n.Children {
				depth2 := 0
				if IsUIKind(c.Kind) && c.Kind != KindCanvas {
					err = fmt.Errorf("%q: a UI node %q must be inside a Canvas", n.Name, c.Name)
					return
				}
				walk(c, depth2)
			}
			return
		}
		if n.UI == nil {
			err = fmt.Errorf("%q: UI node without ui properties", n.Name)
			return
		}
		if total++; total > uispec.MaxNodes {
			err = fmt.Errorf("more than %d UI nodes", uispec.MaxNodes)
			return
		}
		k := uispec.Kind(n.Kind)
		if depth > uispec.MaxDepth {
			err = fmt.Errorf("%q: UI nested deeper than %d levels", n.Name, uispec.MaxDepth)
			return
		}
		if n.Template || n.Alive {
			err = fmt.Errorf("%q: a UI node cannot be a template or alive", n.Name)
			return
		}
		if n.Kind == KindCanvas {
			if n.Parent == nil || n.Parent.Kind != KindNode || inChunk(n) {
				err = fmt.Errorf("canvas %q must be placed under a plain Node of a scene or object, outside map chunks", n.Name)
				return
			}
		} else if n.Parent == nil || !IsUIKind(n.Parent.Kind) {
			err = fmt.Errorf("%q: a UI node must be inside a Canvas", n.Name)
			return
		} else if uispec.Kind(n.Kind).Floating() && n.Parent.Kind != KindCanvas {
			err = fmt.Errorf("%s %q must be a direct child of a Canvas", n.Kind, n.Name)
			return
		}
		if len(n.Children) > k.MaxChildren() {
			err = fmt.Errorf("%q (%s) cannot have %d children (at most %d)", n.Name, n.Kind, len(n.Children), k.MaxChildren())
			return
		}
		for _, c := range n.Children {
			if !IsUIKind(c.Kind) || c.Kind == KindCanvas {
				err = fmt.Errorf("%q: only UI nodes (not %s %q) can be inside %s", n.Name, c.Kind, c.Name, n.Kind)
				return
			}
			walk(c, depth+1)
		}
	}
	walk(root, 0)
	return err
}

// FindUI returns the first UI node named name in the subtree of n (depth
// first), or nil. Used to resolve explicit focus neighbors.
func (n *Node) FindUI(name string) *Node {
	if n.Name == name && IsUIKind(n.Kind) {
		return n
	}
	for _, c := range n.Children {
		if r := c.FindUI(name); r != nil {
			return r
		}
	}
	return nil
}

// UIVersion returns the lowest format version that has every UI kind used in
// the tree: 0 if there are none, 7 or 8.
func UIVersion(root *Node) int {
	v := 0
	root.Walk(func(n *Node, _ int) {
		if IsUIKind(n.Kind) {
			v = max(v, uispec.MinVersion(uispec.Kind(n.Kind)))
		}
	})
	return v
}
