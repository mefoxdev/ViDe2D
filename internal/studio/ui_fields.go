package studio

import (
	"errors"
	"fmt"
	"image/color"
	"strconv"
	"strings"

	"github.com/mefoxdev/vide-formats/project"
	"github.com/mefoxdev/vide-formats/scene"
	"github.com/mefoxdev/vide-formats/uispec"
)

// The inspector fields of UI nodes. The table lists every property of
// uispec.Props by its JSON name once; uiFieldsFor filters it with
// uispec.Applicable, so the inspector offers exactly what the format accepts
// for the kind. Values travel as strings (what the text fields hold), and
// every change is validated with the format's own FromJSON/ToJSON before it
// is applied (limits, enums, finite numbers).

// fieldKind is the control a field uses.
type fieldKind int

const (
	fkBool  fieldKind = iota // yes / no toggle
	fkNum                    // a number (float)
	fkInt                    // a whole number
	fkText                   // one line of text; "\n" is written for a line break
	fkEnum                   // one of a list
	fkColor                  // "#rrggbb[aa]" or empty
	fkNums                   // N numbers in a row
	fkInts                   // N whole numbers in a row
	fkStrs                   // N texts in a row
	fkPick                   // text with a list to pick from (texture, icon, font, variant, theme)
	fkItems                  // list of items, one per row
)

// Groups of the inspector, in display order.
const (
	gLayout     = "Layout"
	gAppearance = "Appearance"
	gContent    = "Content"
	gBehaviour  = "Behaviour"
)

// uiField describes one property.
type uiField struct {
	JSON  string // the name in the file (also the key of uispec.Applicable)
	Label string
	Group string
	Kind  fieldKind
	N     int      // fkNums, fkInts, fkStrs: how many values
	Enum  []string // fkEnum: the choices
	Pick  string   // fkPick: "texture", "icon", "font", "variant", "theme"
	Hint  string   // shown dim under the control

	get func(p *uispec.Props) []string
	set func(p *uispec.Props, v []string) error
}

// fmtNum writes a float the shortest way.
func fmtNum(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

func parseNum(s string) (float64, error) {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return 0, fmt.Errorf("%q is not a number", s)
	}
	return v, nil
}

func parseInt(s string) (int, error) {
	v, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return 0, fmt.Errorf("%q is not a whole number", s)
	}
	return v, nil
}

func boolField(json, label, group string, ptr func(*uispec.Props) *bool) uiField {
	return uiField{JSON: json, Label: label, Group: group, Kind: fkBool,
		get: func(p *uispec.Props) []string { return []string{strconv.FormatBool(*ptr(p))} },
		set: func(p *uispec.Props, v []string) error { *ptr(p) = v[0] == "true"; return nil }}
}

func numField(json, label, group string, ptr func(*uispec.Props) *float64) uiField {
	return uiField{JSON: json, Label: label, Group: group, Kind: fkNum,
		get: func(p *uispec.Props) []string { return []string{fmtNum(*ptr(p))} },
		set: func(p *uispec.Props, v []string) error {
			x, err := parseNum(v[0])
			if err == nil {
				*ptr(p) = x
			}
			return err
		}}
}

func intField(json, label, group string, ptr func(*uispec.Props) *int) uiField {
	return uiField{JSON: json, Label: label, Group: group, Kind: fkInt,
		get: func(p *uispec.Props) []string { return []string{strconv.Itoa(*ptr(p))} },
		set: func(p *uispec.Props, v []string) error {
			x, err := parseInt(v[0])
			if err == nil {
				*ptr(p) = x
			}
			return err
		}}
}

func textField(json, label, group string, ptr func(*uispec.Props) *string) uiField {
	return uiField{JSON: json, Label: label, Group: group, Kind: fkText,
		get: func(p *uispec.Props) []string { return []string{escapeLines(*ptr(p))} },
		set: func(p *uispec.Props, v []string) error { *ptr(p) = unescapeLines(v[0]); return nil }}
}

func pickField(json, label, group, pick string, ptr func(*uispec.Props) *string) uiField {
	f := textField(json, label, group, ptr)
	f.Kind, f.Pick = fkPick, pick
	return f
}

func enumField(json, label, group string, enum []string, get func(*uispec.Props) string, set func(*uispec.Props, string)) uiField {
	return uiField{JSON: json, Label: label, Group: group, Kind: fkEnum, Enum: enum,
		get: func(p *uispec.Props) []string { return []string{get(p)} },
		set: func(p *uispec.Props, v []string) error {
			for _, e := range enum {
				if e == v[0] {
					set(p, v[0])
					return nil
				}
			}
			return fmt.Errorf("%q is not one of: %s", v[0], strings.Join(enum, ", "))
		}}
}

func numsField(json, label, group string, n int, ptrs func(*uispec.Props) []*float64) uiField {
	return uiField{JSON: json, Label: label, Group: group, Kind: fkNums, N: n,
		get: func(p *uispec.Props) []string {
			var out []string
			for _, q := range ptrs(p) {
				out = append(out, fmtNum(*q))
			}
			return out
		},
		set: func(p *uispec.Props, v []string) error {
			qs := ptrs(p)
			vals := make([]float64, len(qs))
			for i := range qs {
				x, err := parseNum(v[i])
				if err != nil {
					return err
				}
				vals[i] = x
			}
			for i, q := range qs {
				*q = vals[i]
			}
			return nil
		}}
}

// colorText is the text of an optional color: "" for none.
func colorText(c *color.RGBA) string {
	if c == nil {
		return ""
	}
	return uispec.FormatColor(*c)
}

// parseColorText reads "#rrggbb[aa]" (or "" for none).
func parseColorText(s string) (*color.RGBA, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	if !strings.HasPrefix(s, "#") {
		s = "#" + s // "ff8800" is accepted
	}
	c, err := uispec.ParseColor(s)
	if err != nil {
		return nil, errors.New("a color is written #rrggbb or #rrggbbaa (empty: from the theme)")
	}
	return &c, nil
}

func colorField(json, label string, ptr func(*uispec.Props) **color.RGBA) uiField {
	return uiField{JSON: json, Label: label, Group: gAppearance, Kind: fkColor,
		get: func(p *uispec.Props) []string { return []string{colorText(*ptr(p))} },
		set: func(p *uispec.Props, v []string) error {
			c, err := parseColorText(v[0])
			if err == nil {
				*ptr(p) = c
			}
			return err
		}}
}

// escapeLines writes line breaks as \n and tabs as \t (a backslash as \\) so that a text fits the one-line field.
func escapeLines(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, "\t", `\t`)
	return strings.ReplaceAll(s, "\n", `\n`)
}

// unescapeLines is the inverse of escapeLines.
func unescapeLines(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			switch s[i+1] {
			case 'n':
				b.WriteByte('\n')
				i++
				continue
			case 't':
				b.WriteByte('\t')
				i++
				continue
			case '\\':
				b.WriteByte('\\')
				i++
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

var (
	enumSize    = []string{"fill", "begin", "center", "end"}
	enumMouse   = []string{"", "stop", "pass", "ignore"}
	enumFocus   = []string{"", "none", "click", "all"}
	enumHAlign  = []string{"", "left", "center", "right"}
	enumVAlign  = []string{"", "top", "middle", "bottom"}
	enumOver    = []string{"", "clip", "ellipsis", "visible"}
	enumFit     = []string{"stretch", "contain", "cover", "keep", "tile"}
	uiFieldList = buildUIFields()
)

func buildUIFields() []uiField {
	P := func(f func(p *uispec.Props) *string) func(*uispec.Props) *string { return f }
	fs := []uiField{
		// Layout
		numsField("anchors", "Anchors", gLayout, 4, func(p *uispec.Props) []*float64 {
			return []*float64{&p.Anchors[0], &p.Anchors[1], &p.Anchors[2], &p.Anchors[3]}
		}),
		numsField("offsets", "Offsets", gLayout, 4, func(p *uispec.Props) []*float64 {
			return []*float64{&p.Offsets[0], &p.Offsets[1], &p.Offsets[2], &p.Offsets[3]}
		}),
		numsField("min_size", "Min size", gLayout, 2, func(p *uispec.Props) []*float64 { return []*float64{&p.MinW, &p.MinH} }),
		enumField("h_size", "H size", gLayout, enumSize, func(p *uispec.Props) string { return string(p.HAlign) }, func(p *uispec.Props, v string) { p.HAlign = uispec.Align(v) }),
		enumField("v_size", "V size", gLayout, enumSize, func(p *uispec.Props) string { return string(p.VAlign) }, func(p *uispec.Props, v string) { p.VAlign = uispec.Align(v) }),
		boolField("h_expand", "H expand", gLayout, func(p *uispec.Props) *bool { return &p.HExpand }),
		boolField("v_expand", "V expand", gLayout, func(p *uispec.Props) *bool { return &p.VExpand }),
		numField("stretch", "Stretch", gLayout, func(p *uispec.Props) *float64 { return &p.Stretch }),
		numsField("margin", "Margin", gLayout, 4, func(p *uispec.Props) []*float64 {
			return []*float64{&p.Margin[0], &p.Margin[1], &p.Margin[2], &p.Margin[3]}
		}),
		intField("columns", "Columns", gLayout, func(p *uispec.Props) *int { return &p.Columns }),
		numField("h_sep", "H gap", gLayout, func(p *uispec.Props) *float64 { return &p.HSep }),
		numField("v_sep", "V gap", gLayout, func(p *uispec.Props) *float64 { return &p.VSep }),
		boolField("scroll_h", "Scroll H", gLayout, func(p *uispec.Props) *bool { return &p.ScrollH }),
		boolField("scroll_v", "Scroll V", gLayout, func(p *uispec.Props) *bool { return &p.ScrollV }),
		numField("item_w", "Item width", gLayout, func(p *uispec.Props) *float64 { return &p.ItemW }),
		numField("item_h", "Item height", gLayout, func(p *uispec.Props) *float64 { return &p.ItemH }),
		numField("ratio", "Ratio w/h", gLayout, func(p *uispec.Props) *float64 { return &p.Ratio }),
		numField("split", "Split", gLayout, func(p *uispec.Props) *float64 { return &p.Split }),

		// Appearance
		pickField("variant", "Variant", gAppearance, "variant", P(func(p *uispec.Props) *string { return &p.Variant })),
		pickField("theme", "Theme", gAppearance, "theme", P(func(p *uispec.Props) *string { return &p.Theme })),
		colorField("color", "Color", func(p *uispec.Props) **color.RGBA { return &p.Color }),
		colorField("color2", "Color 2", func(p *uispec.Props) **color.RGBA { return &p.Color2 }),
		pickField("font", "Font", gAppearance, "font", P(func(p *uispec.Props) *string { return &p.Font })),
		numField("font_size", "Font size", gAppearance, func(p *uispec.Props) *float64 { return &p.FontSize }),
		enumField("align", "Align", gAppearance, enumHAlign, func(p *uispec.Props) string { return p.TextAlign }, func(p *uispec.Props, v string) { p.TextAlign = v }),
		enumField("valign", "V align", gAppearance, enumVAlign, func(p *uispec.Props) string { return p.TextVAlign }, func(p *uispec.Props, v string) { p.TextVAlign = v }),
		boolField("wrap", "Wrap", gAppearance, func(p *uispec.Props) *bool { return &p.Wrap }),
		enumField("overflow", "Overflow", gAppearance, enumOver, func(p *uispec.Props) string { return p.Overflow }, func(p *uispec.Props, v string) { p.Overflow = v }),
		enumField("fit", "Fit", gAppearance, enumFit, func(p *uispec.Props) string { return p.Fit }, func(p *uispec.Props, v string) { p.Fit = v }),
		{JSON: "patch", Label: "9-patch", Group: gAppearance, Kind: fkInts, N: 4,
			get: func(p *uispec.Props) []string {
				return []string{strconv.Itoa(p.Patch[0]), strconv.Itoa(p.Patch[1]), strconv.Itoa(p.Patch[2]), strconv.Itoa(p.Patch[3])}
			},
			set: func(p *uispec.Props, v []string) error {
				var out [4]int
				for i := range out {
					x, err := parseInt(v[i])
					if err != nil {
						return err
					}
					out[i] = x
				}
				p.Patch = out
				return nil
			}},
		boolField("vertical", "Vertical", gAppearance, func(p *uispec.Props) *bool { return &p.Vertical }),

		// Content
		textField("text", "Text", gContent, P(func(p *uispec.Props) *string { return &p.Text })),
		textField("placeholder", "Placeholder", gContent, P(func(p *uispec.Props) *string { return &p.Placeholder })),
		textField("tooltip", "Tooltip", gContent, P(func(p *uispec.Props) *string { return &p.Tooltip })),
		pickField("icon", "Icon", gContent, "icon", P(func(p *uispec.Props) *string { return &p.Icon })),
		pickField("texture", "Texture", gContent, "texture", P(func(p *uispec.Props) *string { return &p.Texture })),
		{JSON: "items", Label: "Items", Group: gContent, Kind: fkItems,
			get: func(p *uispec.Props) []string { return append([]string(nil), p.Items...) },
			set: func(p *uispec.Props, v []string) error { p.Items = append([]string(nil), v...); return nil }},
		numField("value", "Value", gContent, func(p *uispec.Props) *float64 { return &p.Value }),
		numField("min", "Min", gContent, func(p *uispec.Props) *float64 { return &p.Min }),
		numField("max", "Max", gContent, func(p *uispec.Props) *float64 { return &p.Max }),
		numField("step", "Step", gContent, func(p *uispec.Props) *float64 { return &p.Step }),
		textField("prefix", "Prefix", gContent, P(func(p *uispec.Props) *string { return &p.Prefix })),
		textField("suffix", "Suffix", gContent, P(func(p *uispec.Props) *string { return &p.Suffix })),
		textField("ok_text", "OK text", gContent, P(func(p *uispec.Props) *string { return &p.OKText })),
		textField("cancel_text", "Cancel text", gContent, P(func(p *uispec.Props) *string { return &p.CancelText })),
		textField("group", "Group", gContent, P(func(p *uispec.Props) *string { return &p.Group })),
		boolField("toggle", "Toggle", gContent, func(p *uispec.Props) *bool { return &p.Toggle }),
		boolField("checked", "Checked", gContent, func(p *uispec.Props) *bool { return &p.Checked }),
		intField("selected", "Selected", gContent, func(p *uispec.Props) *int { return &p.Selected }),
		boolField("password", "Password", gContent, func(p *uispec.Props) *bool { return &p.Password }),
		intField("max_len", "Max length", gContent, func(p *uispec.Props) *int { return &p.MaxLen }),
		numField("speed", "Speed", gContent, func(p *uispec.Props) *float64 { return &p.Speed }),

		// Behaviour
		{JSON: "visible", Label: "Visible", Group: gBehaviour, Kind: fkBool,
			get: func(p *uispec.Props) []string { return []string{strconv.FormatBool(!p.Hidden)} },
			set: func(p *uispec.Props, v []string) error { p.Hidden = v[0] != "true"; return nil }},
		boolField("clip", "Clip", gBehaviour, func(p *uispec.Props) *bool { return &p.Clip }),
		enumField("mouse", "Mouse", gBehaviour, enumMouse, func(p *uispec.Props) string { return string(p.Mouse) }, func(p *uispec.Props, v string) { p.Mouse = uispec.MouseFilter(v) }),
		enumField("focus", "Focus", gBehaviour, enumFocus, func(p *uispec.Props) string { return string(p.Focus) }, func(p *uispec.Props, v string) { p.Focus = uispec.FocusMode(v) }),
		boolField("disabled", "Disabled", gBehaviour, func(p *uispec.Props) *bool { return &p.Disabled }),
		boolField("modal", "Modal", gBehaviour, func(p *uispec.Props) *bool { return &p.Modal }),
		boolField("close_on_escape", "Esc closes", gBehaviour, func(p *uispec.Props) *bool { return &p.EscClose }),
		{JSON: "neighbors", Label: "Neighbors", Group: gBehaviour, Kind: fkStrs, N: 4, Hint: "focus targets: left, right, up, down (node names)",
			get: func(p *uispec.Props) []string { return p.Neighbors[:] },
			set: func(p *uispec.Props, v []string) error { copy(p.Neighbors[:], v); return nil }},
	}
	return fs
}

// uiFieldsFor returns the inspector fields of a kind, in display order: the
// fields of the table that uispec.Applicable accepts for it.
func uiFieldsFor(kind scene.Kind) []uiField {
	var out []uiField
	for _, f := range uiFieldList {
		if uispec.Applicable(uispec.Kind(kind), f.JSON) {
			out = append(out, f)
		}
	}
	return out
}

// uiGroupNames is the display order of the field groups.
var uiGroupNames = []string{gLayout, gAppearance, gContent, gBehaviour}

// applyUIField sets a field of a copy of the props, validates the copy with
// the format's own rules and returns it; the caller replaces the node's props
// with it only when err is nil.
func applyUIField(kind scene.Kind, cur *uispec.Props, f uiField, v []string) (*uispec.Props, error) {
	cand := *cur
	cand.Items = append([]string(nil), cur.Items...)
	if err := f.set(&cand, v); err != nil {
		return nil, err
	}
	if err := validateUIProps(kind, &cand); err != nil {
		return nil, err
	}
	return &cand, nil
}

// validateUIProps checks props with FromJSON(ToJSON(p)): every limit and enum
// of the file format.
func validateUIProps(kind scene.Kind, p *uispec.Props) error {
	if _, err := uispec.FromJSON(uispec.Kind(kind), uispec.ToJSON(uispec.Kind(kind), p)); err != nil {
		return err
	}
	return project.CheckUIRefs(p) // the path rules of the loader
}

// ---- anchor presets ----

// anchorPreset is a named placement in the parent box: anchors and offsets set together.
type anchorPreset struct {
	Name    string
	Anchors [4]float64
	Offsets [4]float64
}

// anchorPresets: the nine points (a point grows around itself to the node's
// minimum size: top left grows right and down, bottom right grows left and
// up), the whole parent, and the four edges stretched.
var anchorPresets = []anchorPreset{
	{"Top left", [4]float64{0, 0, 0, 0}, [4]float64{}},
	{"Top center", [4]float64{.5, 0, .5, 0}, [4]float64{}},
	{"Top right", [4]float64{1, 0, 1, 0}, [4]float64{}},
	{"Center left", [4]float64{0, .5, 0, .5}, [4]float64{}},
	{"Center", [4]float64{.5, .5, .5, .5}, [4]float64{}},
	{"Center right", [4]float64{1, .5, 1, .5}, [4]float64{}},
	{"Bottom left", [4]float64{0, 1, 0, 1}, [4]float64{}},
	{"Bottom center", [4]float64{.5, 1, .5, 1}, [4]float64{}},
	{"Bottom right", [4]float64{1, 1, 1, 1}, [4]float64{}},
	{"Full rect", [4]float64{0, 0, 1, 1}, [4]float64{}},
	{"Stretch top (wide)", [4]float64{0, 0, 1, 0}, [4]float64{}},
	{"Stretch bottom (wide)", [4]float64{0, 1, 1, 1}, [4]float64{}},
	{"Stretch left (tall)", [4]float64{0, 0, 0, 1}, [4]float64{}},
	{"Stretch right (tall)", [4]float64{1, 0, 1, 1}, [4]float64{}},
	{"Stretch horizontal (middle)", [4]float64{0, .5, 1, .5}, [4]float64{}},
	{"Stretch vertical (middle)", [4]float64{.5, 0, .5, 1}, [4]float64{}},
}

// applyAnchorPreset sets the anchors and offsets of p by the named preset.
func applyAnchorPreset(p *uispec.Props, name string) bool {
	for _, a := range anchorPresets {
		if a.Name == name {
			p.Anchors, p.Offsets = a.Anchors, a.Offsets
			return true
		}
	}
	return false
}

// anchorPresetOf names the preset the props match, or "" for custom values.
func anchorPresetOf(p *uispec.Props) string {
	for _, a := range anchorPresets {
		if a.Anchors == p.Anchors && a.Offsets == p.Offsets {
			return a.Name
		}
	}
	return ""
}
