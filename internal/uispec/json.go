package uispec

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image/color"
	"math"
	"reflect"
	"strings"
	"unicode"
	"unicode/utf8"
)

// JSON is the "ui" object of a node in a scene file (format version 7). Every
// field is optional: a missing one has the default of the kind. Unknown fields
// are an error (a misspelt name must not be silently ignored).
type JSON struct {
	Anchors   *[4]float64 `json:"anchors,omitempty"`
	Offsets   *[4]float64 `json:"offsets,omitempty"`
	MinSize   *[2]float64 `json:"min_size,omitempty"`
	HSize     string      `json:"h_size,omitempty"`
	VSize     string      `json:"v_size,omitempty"`
	HExpand   *bool       `json:"h_expand,omitempty"`
	VExpand   *bool       `json:"v_expand,omitempty"`
	Stretch   *float64    `json:"stretch,omitempty"`
	Visible   *bool       `json:"visible,omitempty"`
	Clip      *bool       `json:"clip,omitempty"`
	Mouse     string      `json:"mouse,omitempty"`
	Focus     string      `json:"focus,omitempty"`
	Tooltip   string      `json:"tooltip,omitempty"`
	Theme     string      `json:"theme,omitempty"`
	Variant   string      `json:"variant,omitempty"`
	Neighbors *[4]string  `json:"neighbors,omitempty"`

	Text        *string  `json:"text,omitempty"`
	Placeholder string   `json:"placeholder,omitempty"`
	Align       string   `json:"align,omitempty"`
	VAlign      string   `json:"valign,omitempty"`
	Wrap        *bool    `json:"wrap,omitempty"`
	Overflow    string   `json:"overflow,omitempty"`
	Font        string   `json:"font,omitempty"`
	FontSize    *float64 `json:"font_size,omitempty"`
	Color       string   `json:"color,omitempty"`
	Password    *bool    `json:"password,omitempty"`
	MaxLen      *int     `json:"max_len,omitempty"`

	Icon     string   `json:"icon,omitempty"`
	Toggle   *bool    `json:"toggle,omitempty"`
	Disabled *bool    `json:"disabled,omitempty"`
	Checked  *bool    `json:"checked,omitempty"`
	Value    *float64 `json:"value,omitempty"`
	Min      *float64 `json:"min,omitempty"`
	Max      *float64 `json:"max,omitempty"`
	Step     *float64 `json:"step,omitempty"`
	Vertical *bool    `json:"vertical,omitempty"`

	Texture string  `json:"texture,omitempty"`
	Patch   *[4]int `json:"patch,omitempty"`
	Fit     string  `json:"fit,omitempty"`

	Columns  *int        `json:"columns,omitempty"`
	HSep     *float64    `json:"h_sep,omitempty"`
	VSep     *float64    `json:"v_sep,omitempty"`
	Margin   *[4]float64 `json:"margin,omitempty"`
	ScrollH  *bool       `json:"scroll_h,omitempty"`
	ScrollV  *bool       `json:"scroll_v,omitempty"`
	ItemW    *float64    `json:"item_w,omitempty"`
	ItemH    *float64    `json:"item_h,omitempty"`
	Items    []string    `json:"items,omitempty"`
	Modal    *bool       `json:"modal,omitempty"`
	EscClose *bool       `json:"close_on_escape,omitempty"`

	// Format version 8.
	Group      string   `json:"group,omitempty"`
	Selected   *int     `json:"selected,omitempty"`
	Ratio      *float64 `json:"ratio,omitempty"`
	Split      *float64 `json:"split,omitempty"`
	Prefix     string   `json:"prefix,omitempty"`
	Suffix     string   `json:"suffix,omitempty"`
	Color2     string   `json:"color2,omitempty"`
	Speed      *float64 `json:"speed,omitempty"`
	OKText     *string  `json:"ok_text,omitempty"`
	CancelText *string  `json:"cancel_text,omitempty"`
}

const (
	allKinds   = "*"
	textKinds  = "Label Button CheckBox TextInput RadioButton TextArea SpinBox OptionButton"
	valueKinds = "Slider ProgressBar"
)

// applies says which kinds may use a field (by its JSON name).
var applies = map[string]string{
	"anchors": allKinds, "offsets": allKinds, "min_size": allKinds, "h_size": allKinds, "v_size": allKinds,
	"h_expand": allKinds, "v_expand": allKinds, "stretch": allKinds, "visible": allKinds, "clip": allKinds,
	"mouse": allKinds, "focus": allKinds, "tooltip": allKinds, "theme": allKinds, "variant": allKinds, "neighbors": allKinds,
	"text": "Label Button CheckBox TextInput RadioButton TextArea Dialog", "placeholder": "TextInput TextArea OptionButton",
	"align": "Label Button CheckBox TextInput RadioButton TextArea SpinBox", "valign": "Label Button CheckBox TextInput RadioButton TextArea SpinBox",
	"wrap": "Label Button TextArea", "overflow": "Label Button CheckBox TextInput RadioButton SpinBox",
	"font": textKinds + " TabContainer Menu ItemList Dialog", "font_size": textKinds + " TabContainer Menu ItemList Dialog",
	"color":    "Label Button CheckBox TextInput Image ProgressBar RadioButton TextArea SpinBox Separator ColorRect Spinner",
	"password": "TextInput", "max_len": "TextInput TextArea",
	"icon": "Button", "toggle": "Button", "disabled": "Button CheckBox Slider TextInput ItemList RadioButton OptionButton TabContainer SpinBox TextArea",
	"checked": "CheckBox Button RadioButton",
	"value":   "Slider ProgressBar SpinBox", "min": "Slider ProgressBar SpinBox", "max": "Slider ProgressBar SpinBox",
	"step": "Slider SpinBox", "vertical": "Slider ProgressBar Separator ColorRect",
	"texture": "Image", "patch": "Image", "fit": "Image",
	"columns": "Grid ItemList", "h_sep": "HBox Grid ItemList FlowBox HSplit", "v_sep": "VBox Grid ItemList FlowBox VSplit", "margin": "Margin",
	"scroll_h": "Scroll", "scroll_v": "Scroll", "item_w": "ItemList", "item_h": "ItemList", "items": "ItemList OptionButton TabContainer Menu",
	"modal": "Popup Dialog", "close_on_escape": "Popup Dialog Menu",
	"group": "Button RadioButton", "selected": "OptionButton TabContainer ItemList", "ratio": "AspectRatio", "split": "HSplit VSplit",
	"prefix": "SpinBox", "suffix": "SpinBox", "color2": "ColorRect", "speed": "Spinner", "ok_text": "Dialog", "cancel_text": "Dialog",
}

// Applicable reports whether the kind may use the JSON field name.
func Applicable(k Kind, field string) bool {
	a, ok := applies[field]
	if !ok {
		return false
	}
	if a == allKinds {
		return true
	}
	for _, w := range strings.Fields(a) {
		if w == string(k) {
			return true
		}
	}
	return false
}

// UnmarshalJSON rejects unknown fields.
func (j *JSON) UnmarshalJSON(data []byte) error {
	type plain JSON
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var p plain
	if err := dec.Decode(&p); err != nil {
		return err
	}
	*j = JSON(p)
	return nil
}

// setFields lists the JSON names of the fields that are present in j.
func (j *JSON) setFields() []string {
	var out []string
	v := reflect.ValueOf(j).Elem()
	t := v.Type()
	for i := 0; i < t.NumField(); i++ {
		name := strings.Split(t.Field(i).Tag.Get("json"), ",")[0]
		f := v.Field(i)
		set := false
		switch f.Kind() {
		case reflect.Pointer:
			set = !f.IsNil()
		case reflect.String:
			set = f.String() != ""
		case reflect.Slice:
			set = f.Len() > 0
		}
		if set {
			out = append(out, name)
		}
	}
	return out
}

// ParseColor reads "#rrggbb" or "#rrggbbaa".
func ParseColor(s string) (color.RGBA, error) {
	if (len(s) != 7 && len(s) != 9) || s[0] != '#' {
		return color.RGBA{}, fmt.Errorf("bad color %q (want #rrggbb or #rrggbbaa)", s)
	}
	var b [4]uint8
	b[3] = 0xff
	for i := 0; i < (len(s)-1)/2; i++ {
		hi, ok1 := unhex(s[1+2*i])
		lo, ok2 := unhex(s[2+2*i])
		if !ok1 || !ok2 {
			return color.RGBA{}, fmt.Errorf("bad color %q (want #rrggbb or #rrggbbaa)", s)
		}
		b[i] = hi<<4 | lo
	}
	return color.RGBA{b[0], b[1], b[2], b[3]}, nil
}

func unhex(c byte) (uint8, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}

// FormatColor writes a color as "#rrggbb", or "#rrggbbaa" when not opaque.
func FormatColor(c color.RGBA) string {
	if c.A == 0xff {
		return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
	}
	return fmt.Sprintf("#%02x%02x%02x%02x", c.R, c.G, c.B, c.A)
}

func finite(vals ...float64) bool {
	for _, v := range vals {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}
	return true
}

func coord(name string, vals ...float64) error {
	for _, v := range vals {
		if !finite(v) || math.Abs(v) > MaxCoord {
			return fmt.Errorf("%s is out of range (at most %d in absolute value)", name, MaxCoord)
		}
	}
	return nil
}

func goodText(name, s string, max int) error {
	if utf8.RuneCountInString(s) > max {
		return fmt.Errorf("%s is longer than %d characters", name, max)
	}
	if !utf8.ValidString(s) {
		return fmt.Errorf("%s is not valid UTF-8", name)
	}
	for _, r := range s {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return fmt.Errorf("%s has a control character", name)
		}
	}
	return nil
}

func oneOf(name, v string, ok ...string) error {
	if v == "" {
		return nil
	}
	for _, o := range ok {
		if v == o {
			return nil
		}
	}
	return fmt.Errorf("%s %q is not one of %s", name, v, strings.Join(ok, ", "))
}

// FromJSON builds the properties of a node of kind k from its "ui" object (nil
// means all defaults), checking everything. Paths of theme and images are
// checked by the caller (they depend on the project layout, see
// project.Unmarshal); here they only have to be short, clean text.
func FromJSON(k Kind, j *JSON) (*Props, error) {
	p := Defaults(k)
	if j == nil {
		return &p, nil
	}
	for _, f := range j.setFields() {
		if !Applicable(k, f) {
			return nil, fmt.Errorf("a %s has no field %q", k, f)
		}
	}
	if a := j.Anchors; a != nil {
		for _, v := range a {
			if !finite(v) || v < 0 || v > 1 {
				return nil, errors.New("anchors must be between 0 and 1")
			}
		}
		if a[2] < a[0] || a[3] < a[1] {
			return nil, errors.New("anchors: right/bottom must not be smaller than left/top")
		}
		p.Anchors = *a
	}
	if o := j.Offsets; o != nil {
		if err := coord("offsets", o[:]...); err != nil {
			return nil, err
		}
		p.Offsets = *o
	}
	if m := j.MinSize; m != nil {
		if err := coord("min_size", m[:]...); err != nil {
			return nil, err
		}
		if m[0] < 0 || m[1] < 0 {
			return nil, errors.New("min_size cannot be negative")
		}
		p.MinW, p.MinH = m[0], m[1]
	}
	al := []string{"fill", "begin", "center", "end"}
	if err := oneOf("h_size", j.HSize, al...); err != nil {
		return nil, err
	}
	if err := oneOf("v_size", j.VSize, al...); err != nil {
		return nil, err
	}
	if j.HSize != "" {
		p.HAlign = Align(j.HSize)
	}
	if j.VSize != "" {
		p.VAlign = Align(j.VSize)
	}
	setB(&p.HExpand, j.HExpand)
	setB(&p.VExpand, j.VExpand)
	if s := j.Stretch; s != nil {
		if !finite(*s) || *s < 0 || *s > 1000 {
			return nil, errors.New("stretch must be between 0 and 1000")
		}
		p.Stretch = *s
		if *s == 0 {
			p.Stretch = 1
		}
	}
	if j.Visible != nil {
		p.Hidden = !*j.Visible
	}
	setB(&p.Clip, j.Clip)
	if err := oneOf("mouse", j.Mouse, "stop", "pass", "ignore"); err != nil {
		return nil, err
	}
	if err := oneOf("focus", j.Focus, "none", "click", "all"); err != nil {
		return nil, err
	}
	p.Mouse, p.Focus = MouseFilter(j.Mouse), FocusMode(j.Focus)
	if err := goodText("tooltip", j.Tooltip, MaxTooltip); err != nil {
		return nil, err
	}
	p.Tooltip = j.Tooltip
	if err := goodText("variant", j.Variant, MaxNameRef); err != nil || strings.ContainsAny(j.Variant, ". ") {
		return nil, errors.New("variant must be a short name without dots or spaces")
	}
	p.Variant, p.Theme = j.Variant, j.Theme
	if n := j.Neighbors; n != nil {
		for _, s := range n {
			if err := goodText("neighbor", s, MaxNameRef); err != nil {
				return nil, err
			}
		}
		p.Neighbors = *n
	}
	if t := j.Text; t != nil {
		if err := goodText("text", *t, MaxText); err != nil {
			return nil, err
		}
		p.Text = *t
	}
	if err := goodText("placeholder", j.Placeholder, 200); err != nil {
		return nil, err
	}
	if j.Placeholder != "" {
		p.Placeholder = j.Placeholder
	}
	if err := oneOf("align", j.Align, "left", "center", "right"); err != nil {
		return nil, err
	}
	if err := oneOf("valign", j.VAlign, "top", "middle", "bottom"); err != nil {
		return nil, err
	}
	if j.Align != "" {
		p.TextAlign = j.Align
	}
	if j.VAlign != "" {
		p.TextVAlign = j.VAlign
	}
	setB(&p.Wrap, j.Wrap)
	if err := oneOf("overflow", j.Overflow, OverflowClip, OverflowEllipsis, OverflowVisible); err != nil {
		return nil, err
	}
	if j.Overflow != "" {
		p.Overflow = j.Overflow
	}
	if err := goodText("font", j.Font, MaxNameRef); err != nil {
		return nil, err
	}
	p.Font = j.Font
	if f := j.FontSize; f != nil {
		if !finite(*f) || *f < MinFontSize || *f > MaxFontSize {
			return nil, fmt.Errorf("font_size must be between %g and %g", MinFontSize, MaxFontSize)
		}
		p.FontSize = *f
	}
	if j.Color != "" {
		c, err := ParseColor(j.Color)
		if err != nil {
			return nil, err
		}
		p.Color = &c
	}
	setB(&p.Password, j.Password)
	if m := j.MaxLen; m != nil {
		lim := MaxMaxLen
		if k == TextArea {
			lim = MaxAreaLen
		}
		if *m < 1 || *m > lim {
			return nil, fmt.Errorf("max_len must be between 1 and %d", lim)
		}
		p.MaxLen = *m
	}
	p.Icon = j.Icon
	setB(&p.Toggle, j.Toggle)
	setB(&p.Disabled, j.Disabled)
	setB(&p.Checked, j.Checked)
	setB(&p.Vertical, j.Vertical)
	for _, nv := range []struct {
		n string
		v *float64
		d *float64
	}{{"value", j.Value, &p.Value}, {"min", j.Min, &p.Min}, {"max", j.Max, &p.Max}, {"step", j.Step, &p.Step}} {
		if nv.v != nil {
			if err := coord(nv.n, *nv.v); err != nil {
				return nil, err
			}
			*nv.d = *nv.v
		}
	}
	if p.Step < 0 {
		return nil, errors.New("step cannot be negative")
	}
	if (k == Slider || k == ProgressBar || k == SpinBox) && p.Max <= p.Min {
		return nil, errors.New("max must be greater than min")
	}
	if (k == Slider || k == SpinBox) && p.Step > 0 && p.Step < (p.Max-p.Min)*1e-6 {
		return nil, errors.New("step is too small for the range (at least a millionth of max - min)")
	}
	if k == Slider || k == ProgressBar || k == SpinBox {
		p.Value = p.Clamp(p.Value)
	}
	p.Texture = j.Texture
	if pt := j.Patch; pt != nil {
		for _, v := range pt {
			if v < 0 || v > MaxPatch {
				return nil, fmt.Errorf("patch margins must be between 0 and %d", MaxPatch)
			}
		}
		p.Patch = *pt
	}
	if err := oneOf("fit", j.Fit, FitStretch, FitContain, FitCover, FitKeep, FitTile); err != nil {
		return nil, err
	}
	if j.Fit != "" {
		p.Fit = j.Fit
	}
	if c := j.Columns; c != nil {
		if *c < 1 || *c > MaxColumns {
			return nil, fmt.Errorf("columns must be between 1 and %d", MaxColumns)
		}
		p.Columns = *c
	}
	for _, nv := range []struct {
		n string
		v *float64
		d *float64
	}{{"h_sep", j.HSep, &p.HSep}, {"v_sep", j.VSep, &p.VSep}, {"item_w", j.ItemW, &p.ItemW}, {"item_h", j.ItemH, &p.ItemH}} {
		if nv.v != nil {
			if err := coord(nv.n, *nv.v); err != nil {
				return nil, err
			}
			if *nv.v < 0 {
				return nil, fmt.Errorf("%s cannot be negative", nv.n)
			}
			*nv.d = *nv.v
		}
	}
	if m := j.Margin; m != nil {
		if err := coord("margin", m[:]...); err != nil {
			return nil, err
		}
		p.Margin = *m
	}
	setB(&p.ScrollH, j.ScrollH)
	setB(&p.ScrollV, j.ScrollV)
	setB(&p.Modal, j.Modal)
	setB(&p.EscClose, j.EscClose)
	if len(j.Items) > MaxItems {
		return nil, fmt.Errorf("more than %d items", MaxItems)
	}
	for _, it := range j.Items {
		if err := goodText("item", it, MaxItemText); err != nil {
			return nil, err
		}
	}
	p.Items = append([]string(nil), j.Items...)
	if len(j.Items) > 0 && k == TabContainer && len(j.Items) > MaxTabs {
		return nil, fmt.Errorf("more than %d tabs", MaxTabs)
	}
	if j.Group != "" {
		if err := goodText("group", j.Group, MaxNameRef); err != nil {
			return nil, err
		}
		p.Group = j.Group
	}
	if v := j.Selected; v != nil {
		if *v < 0 || *v > MaxItems {
			return nil, fmt.Errorf("selected must be between 0 and %d", MaxItems)
		}
		if k == ItemList || k == OptionButton {
			if *v > len(j.Items) {
				return nil, errors.New("selected is beyond the items")
			}
		}
		p.Selected = *v
	}
	if r := j.Ratio; r != nil {
		if !finite(*r) || *r < 0.05 || *r > 20 {
			return nil, errors.New("ratio must be between 0.05 and 20")
		}
		p.Ratio = *r
	}
	if sp := j.Split; sp != nil {
		if !finite(*sp) || *sp < 0 || *sp > 1 {
			return nil, errors.New("split must be between 0 and 1")
		}
		p.Split = *sp
	}
	for _, nv := range []struct {
		n string
		v string
		d *string
	}{{"prefix", j.Prefix, &p.Prefix}, {"suffix", j.Suffix, &p.Suffix}} {
		if err := goodText(nv.n, nv.v, 32); err != nil {
			return nil, err
		}
		*nv.d = nv.v
	}
	if j.Color2 != "" {
		c, err := ParseColor(j.Color2)
		if err != nil {
			return nil, err
		}
		p.Color2 = &c
	}
	if sp := j.Speed; sp != nil {
		if !finite(*sp) || *sp < -10 || *sp > 10 {
			return nil, errors.New("speed must be between -10 and 10")
		}
		p.Speed = *sp
	}
	for _, nv := range []struct {
		n string
		v *string
		d *string
	}{{"ok_text", j.OKText, &p.OKText}, {"cancel_text", j.CancelText, &p.CancelText}} {
		if nv.v != nil {
			if err := goodText(nv.n, *nv.v, 40); err != nil {
				return nil, err
			}
			*nv.d = *nv.v
		}
	}
	if k == ItemList && p.ItemH <= 0 {
		return nil, errors.New("item_h must be positive")
	}
	return &p, nil
}

func setB(dst *bool, src *bool) {
	if src != nil {
		*dst = *src
	}
}

// ToJSON is the inverse of FromJSON: it writes only what differs from the
// defaults of the kind (nil if nothing does).
func ToJSON(k Kind, p *Props) *JSON {
	d := Defaults(k)
	j := &JSON{}
	if p.Anchors != d.Anchors {
		a := p.Anchors
		j.Anchors = &a
	}
	if p.Offsets != d.Offsets {
		o := p.Offsets
		j.Offsets = &o
	}
	if p.MinW != 0 || p.MinH != 0 {
		j.MinSize = &[2]float64{p.MinW, p.MinH}
	}
	if p.HAlign != d.HAlign {
		j.HSize = string(p.HAlign)
	}
	if p.VAlign != d.VAlign {
		j.VSize = string(p.VAlign)
	}
	bp := func(v, def bool) *bool {
		if v != def {
			return &v
		}
		return nil
	}
	fp := func(v, def float64) *float64 {
		if v != def {
			return &v
		}
		return nil
	}
	j.HExpand, j.VExpand = bp(p.HExpand, d.HExpand), bp(p.VExpand, d.VExpand)
	j.Stretch = fp(p.Stretch, d.Stretch)
	if p.Hidden != d.Hidden {
		v := !p.Hidden
		j.Visible = &v
	}
	j.Clip = bp(p.Clip, d.Clip)
	j.Mouse, j.Focus = string(p.Mouse), string(p.Focus)
	j.Tooltip, j.Theme, j.Variant = p.Tooltip, p.Theme, p.Variant
	if p.Neighbors != d.Neighbors {
		n := p.Neighbors
		j.Neighbors = &n
	}
	if p.Text != d.Text {
		t := p.Text
		j.Text = &t
	}
	if p.Placeholder != d.Placeholder {
		j.Placeholder = p.Placeholder
	}
	if p.TextAlign != d.TextAlign {
		j.Align = p.TextAlign
	}
	if p.TextVAlign != d.TextVAlign {
		j.VAlign = p.TextVAlign
	}
	j.Wrap = bp(p.Wrap, d.Wrap)
	if p.Overflow != d.Overflow {
		j.Overflow = p.Overflow
	}
	j.Font = p.Font
	if p.FontSize != 0 {
		j.FontSize = &p.FontSize
	}
	if p.Color != nil {
		j.Color = FormatColor(*p.Color)
	}
	j.Password = bp(p.Password, false)
	if p.MaxLen != d.MaxLen {
		m := p.MaxLen
		j.MaxLen = &m
	}
	j.Icon = p.Icon
	j.Toggle, j.Disabled, j.Checked = bp(p.Toggle, false), bp(p.Disabled, false), bp(p.Checked, false)
	j.Vertical = bp(p.Vertical, false)
	j.Value, j.Min, j.Max, j.Step = fp(p.Value, d.Value), fp(p.Min, d.Min), fp(p.Max, d.Max), fp(p.Step, d.Step)
	j.Texture, j.Fit = p.Texture, ""
	if p.Fit != d.Fit {
		j.Fit = p.Fit
	}
	if p.Patch != d.Patch {
		pt := p.Patch
		j.Patch = &pt
	}
	if p.Columns != d.Columns {
		c := p.Columns
		j.Columns = &c
	}
	j.HSep, j.VSep = fp(p.HSep, d.HSep), fp(p.VSep, d.VSep)
	if p.Margin != d.Margin {
		m := p.Margin
		j.Margin = &m
	}
	j.ScrollH, j.ScrollV = bp(p.ScrollH, d.ScrollH), bp(p.ScrollV, d.ScrollV)
	j.ItemW, j.ItemH = fp(p.ItemW, d.ItemW), fp(p.ItemH, d.ItemH)
	j.Items = p.Items
	j.Modal, j.EscClose = bp(p.Modal, d.Modal), bp(p.EscClose, d.EscClose)
	j.Group = p.Group
	if p.Selected != d.Selected {
		v := p.Selected
		j.Selected = &v
	}
	j.Ratio, j.Split, j.Speed = fp(p.Ratio, d.Ratio), fp(p.Split, d.Split), fp(p.Speed, d.Speed)
	j.Prefix, j.Suffix = p.Prefix, p.Suffix
	if p.Color2 != nil {
		j.Color2 = FormatColor(*p.Color2)
	}
	if p.OKText != d.OKText {
		v := p.OKText
		j.OKText = &v
	}
	if p.CancelText != d.CancelText {
		v := p.CancelText
		j.CancelText = &v
	}
	// fields the kind does not use are never written
	for _, f := range j.setFields() {
		if !Applicable(k, f) {
			clearField(j, f)
		}
	}
	if len(j.setFields()) == 0 {
		return nil
	}
	return j
}

func clearField(j *JSON, name string) {
	v := reflect.ValueOf(j).Elem()
	t := v.Type()
	for i := 0; i < t.NumField(); i++ {
		if strings.Split(t.Field(i).Tag.Get("json"), ",")[0] == name {
			v.Field(i).Set(reflect.Zero(t.Field(i).Type))
		}
	}
}
