package uispec

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image/color"
	"sort"
	"strings"
)

// ThemeVersion is the format version of theme documents (they appeared in
// project format version 7).
const ThemeVersion = 7

// ThemeMaxVersion is the newest theme document version that is read (themes of 7 and 8 are alike).
const ThemeMaxVersion = 8

// DocTheme is the "type" of a theme document.
const DocTheme = "theme"

// ThemesDir is the project folder for theme documents.
const ThemesDir = "game/themes"

// Color is a color in a theme: a literal "#rrggbb[aa]" or a reference "$name"
// to the colors table of the theme.
type Color struct {
	RGBA color.RGBA
	Ref  string // "" for a literal
}

// MarshalJSON writes the literal or the reference.
func (c Color) MarshalJSON() ([]byte, error) {
	if c.Ref != "" {
		return json.Marshal("$" + c.Ref)
	}
	return json.Marshal(FormatColor(c.RGBA))
}

// UnmarshalJSON reads "#rrggbb[aa]" or "$name".
func (c *Color) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return errors.New("a color must be a text like \"#rrggbb\" or \"$name\"")
	}
	if strings.HasPrefix(s, "$") {
		if len(s) < 2 || len(s) > MaxNameRef {
			return fmt.Errorf("bad color reference %q", s)
		}
		*c = Color{Ref: s[1:]}
		return nil
	}
	v, err := ParseColor(s)
	if err != nil {
		return err
	}
	*c = Color{RGBA: v}
	return nil
}

// Lit returns a literal color.
func Lit(s string) Color {
	v, err := ParseColor(s)
	if err != nil {
		panic(err)
	}
	return Color{RGBA: v}
}

// Ref returns a reference to a named color.
func Ref(name string) Color { return Color{Ref: name} }

// Shadow is a soft drop shadow under a box.
type Shadow struct {
	Color  Color   `json:"color"`
	DX     float64 `json:"dx,omitempty"`
	DY     float64 `json:"dy,omitempty"`
	Blur   float64 `json:"blur,omitempty"`
	Spread float64 `json:"spread,omitempty"`
}

// Box is how one state of a node is drawn. Every field is optional: a missing
// one is taken from the base state, the base style, the built-in theme.
type Box struct {
	Bg      *Color      `json:"bg,omitempty"`
	Border  *Color      `json:"border,omitempty"`
	BorderW *float64    `json:"border_w,omitempty"`
	Radius  *float64    `json:"radius,omitempty"`
	Image   string      `json:"image,omitempty"` // nine-patch or plain image instead of the flat color
	Patch   *[4]int     `json:"patch,omitempty"`
	Shadow  *Shadow     `json:"shadow,omitempty"`
	Pad     *[4]float64 `json:"pad,omitempty"`  // left, top, right, bottom, logical pixels
	Text    *Color      `json:"text,omitempty"` // text color in this state
}

// FontDef is a named font of a theme. File is a project path of a .ttf or
// .otf (vector font; Size is the size in logical pixels) or of a pixel font
// description (".pxfont.json"; Scale is the integer magnification). An empty
// File is the built-in font.
type FontDef struct {
	File  string  `json:"file,omitempty"`
	Size  float64 `json:"size,omitempty"`
	Scale int     `json:"scale,omitempty"`
}

// Style is the look of one node kind (or of a variant, "Button.primary").
type Style struct {
	Font      string          `json:"font,omitempty"`
	FontSize  float64         `json:"font_size,omitempty"`
	TextColor *Color          `json:"text_color,omitempty"`
	Boxes     map[string]*Box `json:"boxes,omitempty"`
}

// Theme is a theme document.
type Theme struct {
	Colors      map[string]Color   `json:"colors,omitempty"`
	Fonts       map[string]FontDef `json:"fonts,omitempty"`
	DefaultFont string             `json:"default_font,omitempty"`
	Styles      map[string]*Style  `json:"styles,omitempty"`
}

// Names of the boxes (states and parts) a style may define, with the box each
// one falls back to for the fields it leaves out.
var boxFallback = map[string][]string{
	"normal": nil, "hover": {"normal"}, "pressed": {"hover", "normal"}, "on": {"pressed", "normal"},
	"disabled": {"normal"}, "focus": {"normal"},
	"track": nil, "fill": nil, "handle": nil, "handle_hover": {"handle"}, "handle_pressed": {"handle_hover", "handle"},
	"item": nil, "item_hover": {"item"}, "item_selected": {"item_hover", "item"}, "item_focus": {"item"},
	"dim": nil, "title": nil, "thumb": nil, "selection": nil, "caret": nil,
	// version 8: tabs, spin box arrows, menus, separators
	"tab": nil, "tab_hover": {"tab"}, "tab_selected": {"tab"}, "bar": nil,
	"button": nil, "button_hover": {"button"}, "button_pressed": {"button_hover", "button"},
	"separator": nil, "item_disabled": {"item"},
}

// BoxNames lists the valid box names, sorted.
func BoxNames() []string {
	out := make([]string, 0, len(boxFallback))
	for k := range boxFallback {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// TooltipType is the style key of the tooltip bubble; ToastType the one of toasts.
const (
	TooltipType = "Tooltip"
	ToastType   = "Toast"
)

// ValidStyleKey reports whether key is a node kind, "Tooltip", or one of
// them with a variant ("Button.primary").
func ValidStyleKey(key string) bool {
	base, variant, hasVar := strings.Cut(key, ".")
	if hasVar && (variant == "" || strings.ContainsAny(variant, ". ")) {
		return false
	}
	return base == TooltipType || base == ToastType || IsUI(base)
}

func cleanRel(s string) bool {
	if s == "" || len(s) > 260 || strings.HasPrefix(s, "/") || strings.ContainsAny(s, "\\\x00:") {
		return false
	}
	for _, seg := range strings.Split(s, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	return true
}

// CleanRel reports whether s is a clean project-relative path (slash
// separated, no "..", no absolute path, no backslash): the only paths a
// document may name.
func CleanRel(s string) bool { return cleanRel(s) }

// Validate checks the theme as a whole.
func (t *Theme) Validate() error {
	if len(t.Colors) > MaxThemeColors || len(t.Fonts) > MaxThemeFonts || len(t.Styles) > MaxThemeStyles {
		return errors.New("theme has too many colors, fonts or styles")
	}
	checkColor := func(where string, c *Color) error {
		if c == nil || c.Ref == "" {
			return nil
		}
		if lit, ok := t.Colors[c.Ref]; !ok {
			return fmt.Errorf("%s: unknown color $%s", where, c.Ref)
		} else if lit.Ref != "" {
			return fmt.Errorf("%s: $%s refers to another color; references go one level only", where, c.Ref)
		}
		return nil
	}
	for n, c := range t.Colors {
		if n == "" || len(n) > MaxNameRef || strings.ContainsAny(n, "$ ") {
			return fmt.Errorf("bad color name %q", n)
		}
		if c.Ref != "" {
			return fmt.Errorf("color %q: the colors table holds literals, not references", n)
		}
	}
	for n, f := range t.Fonts {
		if n == "" || len(n) > MaxNameRef {
			return fmt.Errorf("bad font name %q", n)
		}
		if f.File != "" && !cleanRel(f.File) {
			return fmt.Errorf("font %q: bad file path %q", n, f.File)
		}
		if f.Size != 0 && (!finite(f.Size) || f.Size < MinFontSize || f.Size > MaxFontSize) {
			return fmt.Errorf("font %q: size must be between %g and %g", n, MinFontSize, MaxFontSize)
		}
		if f.Scale < 0 || f.Scale > 16 {
			return fmt.Errorf("font %q: scale must be between 1 and 16", n)
		}
	}
	if t.DefaultFont != "" {
		if _, ok := t.Fonts[t.DefaultFont]; !ok {
			return fmt.Errorf("default_font %q is not in fonts", t.DefaultFont)
		}
	}
	for key, st := range t.Styles {
		if st == nil || !ValidStyleKey(key) {
			return fmt.Errorf("bad style name %q (want a node kind such as Button, or Button.variant)", key)
		}
		if st.Font != "" {
			if _, ok := t.Fonts[st.Font]; !ok && st.Font != "default" {
				return fmt.Errorf("style %s: unknown font %q", key, st.Font)
			}
		}
		if st.FontSize != 0 && (!finite(st.FontSize) || st.FontSize < MinFontSize || st.FontSize > MaxFontSize) {
			return fmt.Errorf("style %s: bad font_size", key)
		}
		if err := checkColor("style "+key, st.TextColor); err != nil {
			return err
		}
		if len(st.Boxes) > MaxStyleBoxes {
			return fmt.Errorf("style %s has too many boxes", key)
		}
		for bn, b := range st.Boxes {
			where := "style " + key + "." + bn
			if _, ok := boxFallback[bn]; !ok || b == nil {
				return fmt.Errorf("%s: unknown box (valid: %s)", where, strings.Join(BoxNames(), ", "))
			}
			for _, c := range []*Color{b.Bg, b.Border, b.Text} {
				if err := checkColor(where, c); err != nil {
					return err
				}
			}
			if b.Shadow != nil {
				if err := checkColor(where, &b.Shadow.Color); err != nil {
					return err
				}
				if err := coord(where+" shadow", b.Shadow.DX, b.Shadow.DY, b.Shadow.Blur, b.Shadow.Spread); err != nil {
					return err
				}
				if b.Shadow.Blur < 0 || b.Shadow.Blur > 64 {
					return fmt.Errorf("%s: shadow blur must be between 0 and 64", where)
				}
			}
			if b.BorderW != nil && (!finite(*b.BorderW) || *b.BorderW < 0 || *b.BorderW > 64) {
				return fmt.Errorf("%s: border_w must be between 0 and 64", where)
			}
			if b.Radius != nil && (!finite(*b.Radius) || *b.Radius < 0 || *b.Radius > 1000) {
				return fmt.Errorf("%s: radius must be between 0 and 1000", where)
			}
			if b.Pad != nil {
				if err := coord(where+" pad", b.Pad[:]...); err != nil {
					return err
				}
			}
			if b.Patch != nil {
				for _, v := range b.Patch {
					if v < 0 || v > MaxPatch {
						return fmt.Errorf("%s: patch margins must be between 0 and %d", where, MaxPatch)
					}
				}
			}
			if b.Image != "" && !cleanRel(b.Image) {
				return fmt.Errorf("%s: bad image path %q", where, b.Image)
			}
		}
	}
	return nil
}

type themeFile struct {
	Version int    `json:"version"`
	Type    string `json:"type"`
	Theme   *Theme `json:"theme"`
}

// ParseTheme reads and validates a theme document.
func ParseTheme(data []byte) (*Theme, error) {
	if len(data) > MaxThemeBytes {
		return nil, fmt.Errorf("theme document is larger than %d bytes", MaxThemeBytes)
	}
	var f themeFile
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return nil, fmt.Errorf("invalid theme document: %w", err)
	}
	if f.Version < ThemeVersion {
		return nil, fmt.Errorf("invalid theme document: version %d (themes need %d)", f.Version, ThemeVersion)
	}
	if f.Version > ThemeMaxVersion {
		return nil, fmt.Errorf("theme document version %d is newer than supported (%d)", f.Version, ThemeMaxVersion)
	}
	if f.Type != DocTheme || f.Theme == nil {
		return nil, errors.New("invalid theme document: type must be \"theme\" and \"theme\" must be present")
	}
	if err := f.Theme.Validate(); err != nil {
		return nil, fmt.Errorf("invalid theme document: %w", err)
	}
	return f.Theme, nil
}

// MarshalTheme writes a theme document.
func MarshalTheme(t *Theme) ([]byte, error) {
	if err := t.Validate(); err != nil {
		return nil, err
	}
	return json.MarshalIndent(themeFile{Version: ThemeVersion, Type: DocTheme, Theme: t}, "", "  ")
}

// IsThemeDoc reports whether a JSON document declares "type": "theme".
func IsThemeDoc(data []byte) bool {
	var h struct {
		Type string `json:"type"`
	}
	return json.Unmarshal(data, &h) == nil && h.Type == DocTheme
}

// ---- resolution ----

// RBox is a box with every field resolved.
type RBox struct {
	Bg, Border, Text color.RGBA
	BorderW, Radius  float64
	Image            string
	Patch            [4]int
	Shadow           *RShadow
	Pad              [4]float64
}

// RShadow is a resolved shadow.
type RShadow struct {
	Color                color.RGBA
	DX, DY, Blur, Spread float64
}

// Themes is a lookup chain, nearest theme first; the built-in theme should be
// last. A value missing in a theme is taken from the next one.
type Themes []*Theme

// color resolves a color; a reference is looked up through the whole chain,
// nearest theme first, so a project theme that redefines "accent" recolors
// the built-in styles that use $accent too.
func (ts Themes) color(c *Color) (color.RGBA, bool) {
	if c == nil {
		return color.RGBA{}, false
	}
	if c.Ref == "" {
		return c.RGBA, true
	}
	return ts.Color(c.Ref)
}

// Box resolves the box part of the style (kind, variant). Unset fields fall
// back through the part's fallbacks, the base style of the kind and the next theme.
func (ts Themes) Box(kind string, variant, part string) RBox {
	var r RBox
	var got struct{ bg, border, bw, rad, img, patch, shadow, pad, text bool }
	apply := func(b *Box) {
		if b == nil {
			return
		}
		if c, ok := ts.color(b.Bg); ok && !got.bg {
			r.Bg, got.bg = c, true
		}
		if c, ok := ts.color(b.Border); ok && !got.border {
			r.Border, got.border = c, true
		}
		if c, ok := ts.color(b.Text); ok && !got.text {
			r.Text, got.text = c, true
		}
		if b.BorderW != nil && !got.bw {
			r.BorderW, got.bw = *b.BorderW, true
		}
		if b.Radius != nil && !got.rad {
			r.Radius, got.rad = *b.Radius, true
		}
		if b.Image != "" && !got.img {
			r.Image, got.img = b.Image, true
		}
		if b.Patch != nil && !got.patch {
			r.Patch, got.patch = *b.Patch, true
		}
		if b.Pad != nil && !got.pad {
			r.Pad, got.pad = *b.Pad, true
		}
		if b.Shadow != nil && !got.shadow {
			got.shadow = true
			if c, ok := ts.color(&b.Shadow.Color); ok && c.A > 0 {
				r.Shadow = &RShadow{c, b.Shadow.DX, b.Shadow.DY, b.Shadow.Blur, b.Shadow.Spread}
			}
		}
	}
	parts := append([]string{part}, boxFallback[part]...)
	keys := []string{kind}
	if variant != "" {
		keys = []string{kind + "." + variant, kind}
	}
	// Theme by theme (nearest first). Inside a theme, by specificity: for each part of
	// the state chain (pressed, hover, normal), the variant's box and then the base
	// style's box. So (variant,state) > (kind,state) > (variant,normal) > (kind,normal):
	// a state of the base style beats the variant's plain normal. The first value found
	// per field wins; only then the next theme is looked at.
	for _, t := range ts {
		if t == nil {
			continue
		}
		for _, p := range parts {
			for _, k := range keys {
				if st := t.Styles[k]; st != nil {
					apply(st.Boxes[p])
				}
			}
		}
	}
	return r
}

// FontOf returns the font name and size of a style (variant, then kind, then
// the theme's default).
func (ts Themes) FontOf(kind, variant string) (name string, size float64) {
	keys := []string{kind}
	if variant != "" {
		keys = []string{kind + "." + variant, kind}
	}
	sizeDone := false
	for _, k := range keys {
		for _, t := range ts {
			if t == nil {
				continue
			}
			st := t.Styles[k]
			if st == nil {
				continue
			}
			// A style that names a font brings that font's own size unless it also gives a
			// size: a project theme saying "Label uses font big" must not inherit the
			// built-in Label size of 15.
			if name == "" && st.Font != "" {
				name = st.Font
				if !sizeDone && st.FontSize == 0 {
					sizeDone = true
				}
			}
			if !sizeDone && st.FontSize != 0 {
				size, sizeDone = st.FontSize, true
			}
		}
	}
	if name == "" {
		for _, t := range ts {
			if t != nil && t.DefaultFont != "" {
				name = t.DefaultFont
				break
			}
		}
	}
	return name, size
}

// TextColor returns the text color for the state part (a box's Text field
// first, then the style's text_color).
func (ts Themes) TextColor(kind, variant, part string) color.RGBA {
	if b := ts.Box(kind, variant, part); b.Text.A != 0 {
		return b.Text
	}
	keys := []string{kind}
	if variant != "" {
		keys = []string{kind + "." + variant, kind}
	}
	for _, k := range keys {
		for _, t := range ts {
			if t == nil {
				continue
			}
			if st := t.Styles[k]; st != nil {
				if c, ok := ts.color(st.TextColor); ok {
					return c
				}
			}
		}
	}
	return color.RGBA{0xe6, 0xe9, 0xf0, 0xff}
}

// Font looks a font name up through the chain.
func (ts Themes) Font(name string) (FontDef, bool) {
	for _, t := range ts {
		if t == nil {
			continue
		}
		if f, ok := t.Fonts[name]; ok {
			return f, true
		}
	}
	return FontDef{}, false
}

// Color looks a named color up through the chain.
func (ts Themes) Color(name string) (color.RGBA, bool) {
	for _, t := range ts {
		if t == nil {
			continue
		}
		if c, ok := t.Colors[name]; ok {
			return c.RGBA, true
		}
	}
	return color.RGBA{}, false
}
