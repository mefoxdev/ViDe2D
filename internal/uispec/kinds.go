// Package uispec is the data model of the ViDe2D UI system (docs/ui.md): the
// node kinds, their properties, the theme document, the limits, the JSON
// forms and the validation. It is pure data: no layout, no drawing, no
// Ebitengine. The scene model, the project loader, the runtime and the
// editors all share it, so the format has a single definition.
package uispec

// Kind is the type of a UI node. The values are the "kind" strings of the
// scene file (format version 7).
type Kind string

// The UI node kinds.
const (
	Canvas      Kind = "Canvas" // root of a UI tree, fills the window
	Panel       Kind = "Panel"
	Label       Kind = "Label"
	Button      Kind = "Button"
	CheckBox    Kind = "CheckBox"
	Slider      Kind = "Slider"
	ProgressBar Kind = "ProgressBar"
	Image       Kind = "Image" // also the nine-patch (Patch set)
	TextInput   Kind = "TextInput"
	HBox        Kind = "HBox"
	VBox        Kind = "VBox"
	Grid        Kind = "Grid"
	Margin      Kind = "Margin"
	Center      Kind = "Center"
	Scroll      Kind = "Scroll"
	Spacer      Kind = "Spacer"
	ItemList    Kind = "ItemList" // virtual list or grid of items (only visible ones exist)
	Popup       Kind = "Popup"    // modal or modeless pop-up window

	// Kinds of format version 8.
	Separator    Kind = "Separator"    // a thin line
	ColorRect    Kind = "ColorRect"    // a solid or gradient rectangle
	RadioButton  Kind = "RadioButton"  // one of a group of mutually exclusive choices
	OptionButton Kind = "OptionButton" // a drop-down choice
	TabContainer Kind = "TabContainer" // a tab bar and one visible page
	SpinBox      Kind = "SpinBox"      // a number field with arrows
	TextArea     Kind = "TextArea"     // multi-line text input
	FlowBox      Kind = "FlowBox"      // children in rows that wrap
	AspectRatio  Kind = "AspectRatio"  // a child that keeps a ratio of width to height
	HSplit       Kind = "HSplit"       // two children side by side with a draggable divider
	VSplit       Kind = "VSplit"       // two children one above the other with a draggable divider
	Spinner      Kind = "Spinner"      // an indeterminate "busy" indicator
	Menu         Kind = "Menu"         // a list of actions: a menu or a context menu
	Dialog       Kind = "Dialog"       // a pop-up with a title and OK / Cancel buttons
)

// All lists every UI kind in a stable order.
var All = []Kind{Canvas, Panel, Label, Button, CheckBox, Slider, ProgressBar, Image, TextInput,
	HBox, VBox, Grid, Margin, Center, Scroll, Spacer, ItemList, Popup,
	Separator, ColorRect, RadioButton, OptionButton, TabContainer, SpinBox, TextArea, FlowBox, AspectRatio,
	HSplit, VSplit, Spinner, Menu, Dialog}

// MinVersion is the lowest format version that has the kind: 7 for the first
// UI kinds, 8 for the ones added later.
func MinVersion(k Kind) int {
	switch k {
	case Separator, ColorRect, RadioButton, OptionButton, TabContainer, SpinBox, TextArea, FlowBox, AspectRatio,
		HSplit, VSplit, Spinner, Menu, Dialog:
		return 8
	}
	return 7
}

// Floating reports whether the kind floats above the page: a Popup, a Dialog or
// a Menu. They are direct children of a Canvas and are laid out by the Canvas.
func (k Kind) Floating() bool { return k == Popup || k == Dialog || k == Menu }

var isUI = func() map[string]bool {
	m := map[string]bool{}
	for _, k := range All {
		m[string(k)] = true
	}
	return m
}()

// IsUI reports whether kind (a scene "kind" string) is a UI kind.
func IsUI(kind string) bool { return isUI[kind] }

// Container reports whether nodes of the kind arrange their children
// themselves (HBox, VBox, Grid, Margin, Center, Scroll, Popup).
func (k Kind) Container() bool {
	switch k {
	case HBox, VBox, Grid, Margin, Center, Scroll, Popup, FlowBox, AspectRatio, HSplit, VSplit, TabContainer, Dialog:
		return true
	}
	return false
}

// CanHaveChildren reports whether nodes of the kind may hold UI children.
func (k Kind) CanHaveChildren() bool {
	switch k {
	case Canvas, Panel, HBox, VBox, Grid, Margin, Center, Scroll, Popup, FlowBox, AspectRatio, HSplit, VSplit, TabContainer, Dialog:
		return true
	}
	return false
}

// MaxChildren is how many children a node of the kind may have.
func (k Kind) MaxChildren() int {
	switch k {
	case Margin, Center, Scroll, Popup, AspectRatio, Dialog:
		return 1
	case HSplit, VSplit:
		return 2
	case Canvas, Panel, HBox, VBox, Grid, FlowBox, TabContainer:
		return MaxChildren
	}
	return 0
}

// Focusable reports whether nodes of the kind can take the keyboard focus
// by default (the Focus property can override it).
func (k Kind) Focusable() bool {
	switch k {
	case Button, CheckBox, Slider, TextInput, ItemList, RadioButton, OptionButton, TabContainer, SpinBox, TextArea:
		return true
	}
	return false
}

// Limits of the format and of the runtime (docs/ui.md, section 12).
const (
	MaxDepth       = 32      // nesting of UI nodes below a Canvas
	MaxChildren    = 1000    // children of one node
	MaxNodes       = 20_000  // UI nodes in one document
	MaxText        = 10_000  // characters of a text
	MaxTooltip     = 500     // characters of a tooltip
	MaxItems       = 1000    // items written in a file
	MaxRuntimeList = 100_000 // items a script may put into an ItemList
	MaxItemText    = 1000    // characters of one item field
	MaxColumns     = 64      // columns of a Grid or ItemList
	MaxCoord       = 100_000 // offsets, sizes, separations (logical pixels)
	MinFontSize    = 4.0
	MaxFontSize    = 256.0
	MaxPatch       = 4096 // nine-patch margin
	MaxMaxLen      = 10_000
	MaxAreaLen     = 100_000 // max_len of a TextArea
	MaxTabs        = 64      // pages of a TabContainer
	MaxNameRef     = 200     // a neighbour reference or a variant name

	MaxThemeBytes   = 1 << 20  // a theme document
	MaxFontBytes    = 16 << 20 // a TTF/OTF file
	MaxThemeColors  = 256
	MaxThemeFonts   = 32
	MaxThemeStyles  = 256
	MaxStyleBoxes   = 32
	MaxBitmapPixels = 4096 * 4096 // image of a pixel font
	MaxBitmapGlyphs = 4096
)
