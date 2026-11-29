package uispec

import (
	"image/color"
	"math"
)

// Align is how a node sits in the space its parent gives it on one axis.
type Align string

// The alignments.
const (
	AlignFill   Align = "fill" // take the whole space (the default)
	AlignBegin  Align = "begin"
	AlignCenter Align = "center"
	AlignEnd    Align = "end"
)

// MouseFilter says how a node reacts to the mouse (docs/ui.md, section 8).
type MouseFilter string

// The mouse filters. The empty value means the default of the kind.
const (
	MouseStop   MouseFilter = "stop"   // takes the event; nothing behind it sees it
	MousePass   MouseFilter = "pass"   // takes the event and lets the nodes behind it see it too
	MouseIgnore MouseFilter = "ignore" // transparent for the mouse
)

// FocusMode says how a node takes the keyboard focus.
type FocusMode string

// The focus modes. The empty value means the default of the kind.
const (
	FocusNone  FocusMode = "none"  // never
	FocusClick FocusMode = "click" // by a click or a touch only
	FocusAll   FocusMode = "all"   // by a click, Tab and arrow navigation
)

// Text overflow modes.
const (
	OverflowClip     = "clip"
	OverflowEllipsis = "ellipsis"
	OverflowVisible  = "visible"
)

// Image fit modes.
const (
	FitStretch = "stretch" // fill the box, the aspect ratio is not kept
	FitContain = "contain" // whole image inside the box, aspect kept
	FitCover   = "cover"   // the box is filled, the image is cut
	FitKeep    = "keep"    // natural size, centered
	FitTile    = "tile"
)

// Props are the properties of a UI node. One struct serves every kind; the
// kinds use only part of it (see Applicable). The zero value of most fields is
// the default, and Defaults(kind) fills the rest.
type Props struct {
	// Layout (every kind). Anchors are fractions 0..1 of the parent box
	// (left, top, right, bottom); Offsets are logical pixels added to them.
	// A node whose parent is a container ignores both: the container places it.
	Anchors [4]float64
	Offsets [4]float64
	MinW    float64 // custom minimum size, logical pixels
	MinH    float64
	HAlign  Align // size flags: in a container, or inside the box of the anchors
	VAlign  Align
	HExpand bool    // wants a share of the free space of a box container
	VExpand bool    //
	Stretch float64 // weight of the share (0 means 1)

	Hidden  bool // visible = false
	Clip    bool // children are cut by the box
	Mouse   MouseFilter
	Focus   FocusMode
	Tooltip string
	Theme   string // project path of a theme document for this subtree ("" inherits)
	Variant string // style variant: the theme type "Button.primary" for variant "primary"
	// Neighbors are explicit focus targets (node names) for left, right, up,
	// down; "" means the nearest focusable node in that direction.
	Neighbors [4]string

	// Text.
	Text        string
	Placeholder string
	TextAlign   string // "left" (default), "center", "right"
	TextVAlign  string // "top", "middle", "bottom"
	Wrap        bool
	Overflow    string // clip (default), ellipsis, visible
	Font        string // theme font name ("" = the style's font)
	FontSize    float64
	Color       *color.RGBA // text color (Image: tint); nil = from the theme
	Password    bool
	MaxLen      int

	// Buttons and values.
	Icon     string // project path of an image
	Toggle   bool
	Disabled bool
	Checked  bool
	Value    float64
	Min, Max float64
	Step     float64
	Vertical bool

	// Image.
	Texture string
	Patch   [4]int // nine-patch margins: left, top, right, bottom; all 0 = plain
	Fit     string

	// Containers.
	Columns  int
	HSep     float64
	VSep     float64
	Margin   [4]float64
	ScrollH  bool
	ScrollV  bool
	ItemW    float64
	ItemH    float64
	Items    []string // static items of an ItemList
	Modal    bool
	EscClose bool // Popup: Escape closes it

	// Version 8.
	Group      string      // Button (toggle), RadioButton: the exclusive group
	Selected   int         // OptionButton, TabContainer, ItemList: chosen entry, 1-based, 0 none
	Ratio      float64     // AspectRatio: width / height
	Split      float64     // HSplit, VSplit: share of the first child, 0..1
	Prefix     string      // SpinBox
	Suffix     string      // SpinBox
	Color2     *color.RGBA // ColorRect: the end of a gradient
	Speed      float64     // Spinner: turns per second
	OKText     string      // Dialog
	CancelText string      // Dialog ("" - no Cancel button)
}

// Defaults returns the properties a new node of the kind starts with.
func Defaults(k Kind) Props {
	p := Props{HAlign: AlignFill, VAlign: AlignFill, Stretch: 1}
	switch k {
	case Canvas:
		p.Anchors = [4]float64{0, 0, 1, 1}
	case Label:
		p.Text = "Label"
		p.TextVAlign = "top"
	case Button:
		p.Text = "Button"
		p.TextAlign, p.TextVAlign = "center", "middle"
	case CheckBox:
		p.Text = "Check"
		p.TextVAlign = "middle"
	case Slider, ProgressBar:
		p.Max = 1
		if k == ProgressBar {
			p.Value = 0
		}
	case Image:
		p.Fit = FitStretch
	case TextInput:
		p.MaxLen = 256
		p.TextVAlign = "middle"
	case HBox, VBox:
		p.HSep, p.VSep = 8, 8
	case Grid:
		p.Columns, p.HSep, p.VSep = 2, 8, 8
	case Margin:
		p.Margin = [4]float64{8, 8, 8, 8}
	case Scroll:
		p.ScrollV = true
	case ItemList:
		p.Columns, p.ItemH, p.HSep, p.VSep = 1, 28, 4, 4
	case Popup:
		p.Hidden, p.Modal, p.EscClose = true, true, true
	case RadioButton:
		p.Text = "Radio"
		p.TextVAlign = "middle"
	case OptionButton:
		p.Placeholder = "Select…"
		p.TextVAlign = "middle"
	case TabContainer:
		p.Selected = 1
	case SpinBox:
		p.Max, p.Step, p.MaxLen = 100, 1, 24
		p.TextVAlign = "middle"
	case TextArea:
		p.MaxLen, p.Wrap = 10_000, true
		p.TextVAlign = "top"
	case FlowBox:
		p.HSep, p.VSep = 8, 8
	case AspectRatio:
		p.Ratio = 1
	case HSplit, VSplit:
		p.Split, p.HSep, p.VSep = 0.5, 8, 8
	case Spinner:
		p.Speed = 1
	case Menu:
		p.Hidden, p.EscClose = true, true
	case Dialog:
		p.Hidden, p.Modal, p.EscClose = true, true, true
		p.Text, p.OKText, p.CancelText = "Dialog", "OK", "Cancel"
		p.VSep = 18
	}
	if k == Label || k == Button || k == CheckBox || k == TextInput || k == RadioButton || k == OptionButton || k == SpinBox {
		p.Overflow = OverflowClip
	}
	return p
}

// EffMouse is the mouse filter in force: the node's own or the default of the kind.
func EffMouse(k Kind, p *Props) MouseFilter {
	if p.Mouse != "" {
		return p.Mouse
	}
	switch k {
	case Label, ProgressBar, Image, Spacer, HBox, VBox, Grid, Margin, Center, Canvas, Separator, ColorRect, Spinner, FlowBox, AspectRatio:
		return MouseIgnore
	case Scroll, HSplit, VSplit:
		return MousePass
	}
	return MouseStop
}

// EffFocus is the focus mode in force: the node's own or the default of the kind.
func EffFocus(k Kind, p *Props) FocusMode {
	if p.Focus != "" {
		return p.Focus
	}
	if k.Focusable() {
		return FocusAll
	}
	return FocusNone
}

// Clamp keeps value inside [Min, Max] and on the Step grid; used by sliders and
// progress bars. It never returns NaN.
func (p *Props) Clamp(v float64) float64 {
	lo, hi := p.Min, p.Max
	if hi < lo {
		hi = lo
	}
	if v != v {
		v = lo
	}
	v = math.Min(math.Max(v, lo), hi)
	// A step far below the range cannot be meant (and its quotient would overflow):
	// it is ignored. The quotient is rounded in floating point, never converted to an int.
	if p.Step > 0 && p.Step >= (hi-lo)*1e-9 {
		n := math.Round(float64((v - lo) / p.Step))
		v = float64(lo + float64(n*p.Step))
	}
	return math.Min(math.Max(v, lo), hi)
}
