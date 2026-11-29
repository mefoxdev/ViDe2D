package uispec

import "sync"

var (
	defOnce  sync.Once
	defTheme *Theme
)

// DefaultTheme returns the built-in dark theme. The result is shared and
// must not be modified; use CloneDefaultTheme as a start for a new theme.
func DefaultTheme() *Theme {
	defOnce.Do(func() { defTheme = buildDefault() })
	return defTheme
}

// DefaultThemeJSON is the built-in theme as a theme document: a starting point
// for the theme editor and for projects that want to change a few colors.
func DefaultThemeJSON() []byte {
	b, err := MarshalTheme(DefaultTheme())
	if err != nil {
		panic(err)
	}
	return b
}

func fp(v float64) *float64 { return &v }
func cp(c Color) *Color     { return &c }
func pad(l, t, r, b float64) *[4]float64 {
	return &[4]float64{l, t, r, b}
}

func buildDefault() *Theme {
	t := &Theme{
		Colors: map[string]Color{
			"bg": Lit("#12151c"), "panel": Lit("#1b202b"), "panel_alt": Lit("#222836"), "border": Lit("#313a4d"),
			"text": Lit("#e6e9f0"), "text_muted": Lit("#8f99ad"), "text_disabled": Lit("#586073"),
			"accent": Lit("#4f9dff"), "accent_hover": Lit("#6bb0ff"), "accent_press": Lit("#3a84e0"),
			"control": Lit("#2a3142"), "control_hover": Lit("#343d52"), "control_press": Lit("#1f2535"),
			"danger": Lit("#e5484d"), "shadow": Lit("#00000066"), "dim": Lit("#000000b0"),
		},
		Fonts:       map[string]FontDef{"default": {Size: 15}},
		DefaultFont: "default",
		Styles:      map[string]*Style{},
	}
	t.Styles["Panel"] = &Style{Boxes: map[string]*Box{
		"normal": {Bg: cp(Ref("panel")), Border: cp(Ref("border")), BorderW: fp(1), Radius: fp(10), Pad: pad(12, 12, 12, 12)},
	}}
	t.Styles["Label"] = &Style{FontSize: 15, TextColor: cp(Ref("text"))}
	t.Styles["Label.muted"] = &Style{TextColor: cp(Ref("text_muted"))}
	t.Styles["Label.title"] = &Style{FontSize: 24, TextColor: cp(Ref("text"))}
	btn := &Style{FontSize: 15, TextColor: cp(Ref("text")), Boxes: map[string]*Box{
		"normal":   {Bg: cp(Ref("control")), Border: cp(Ref("border")), BorderW: fp(1), Radius: fp(8), Pad: pad(16, 9, 16, 9)},
		"hover":    {Bg: cp(Ref("control_hover"))},
		"pressed":  {Bg: cp(Ref("control_press"))},
		"on":       {Bg: cp(Ref("accent")), Border: cp(Ref("accent")), Text: cp(Lit("#ffffff"))},
		"disabled": {Bg: cp(Ref("panel")), Border: cp(Ref("border")), Text: cp(Ref("text_disabled"))},
		"focus":    {Border: cp(Ref("accent")), BorderW: fp(2)},
	}}
	t.Styles["Button"] = btn
	t.Styles["Button.primary"] = &Style{Boxes: map[string]*Box{
		"normal":  {Bg: cp(Ref("accent")), Border: cp(Ref("accent")), Text: cp(Lit("#ffffff"))},
		"hover":   {Bg: cp(Ref("accent_hover")), Border: cp(Ref("accent_hover"))},
		"pressed": {Bg: cp(Ref("accent_press")), Border: cp(Ref("accent_press"))},
		"focus":   {Border: cp(Lit("#ffffff")), BorderW: fp(2)},
	}}
	t.Styles["Button.danger"] = &Style{Boxes: map[string]*Box{
		"normal": {Bg: cp(Ref("danger")), Border: cp(Ref("danger")), Text: cp(Lit("#ffffff"))},
		"hover":  {Bg: cp(Lit("#f0646a"))},
	}}
	t.Styles["Button.flat"] = &Style{Boxes: map[string]*Box{
		"normal": {Bg: cp(Lit("#00000000")), Border: cp(Lit("#00000000"))},
		"hover":  {Bg: cp(Ref("control_hover"))},
	}}
	t.Styles["CheckBox"] = &Style{FontSize: 15, TextColor: cp(Ref("text")), Boxes: map[string]*Box{
		"normal":   {Bg: cp(Ref("bg")), Border: cp(Ref("border")), BorderW: fp(1.5), Radius: fp(5), Pad: pad(26, 0, 0, 0), Text: cp(Ref("text"))},
		"hover":    {Border: cp(Ref("accent_hover"))},
		"on":       {Bg: cp(Ref("accent")), Border: cp(Ref("accent")), Text: cp(Lit("#ffffff"))}, // Text: the check mark
		"disabled": {Border: cp(Ref("text_disabled"))},
		"focus":    {Border: cp(Ref("accent")), BorderW: fp(2)},
	}}
	t.Styles["Slider"] = &Style{Boxes: map[string]*Box{
		"track":          {Bg: cp(Ref("control")), Radius: fp(3), Pad: pad(0, 0, 0, 0)},
		"fill":           {Bg: cp(Ref("accent")), Radius: fp(3)},
		"handle":         {Bg: cp(Lit("#f2f5fa")), Radius: fp(9), Shadow: &Shadow{Color: Ref("shadow"), DY: 1, Blur: 3}},
		"handle_hover":   {Bg: cp(Lit("#ffffff"))},
		"handle_pressed": {Bg: cp(Ref("accent_hover"))},
		"focus":          {Border: cp(Ref("accent")), BorderW: fp(2)},
		"disabled":       {Bg: cp(Ref("panel"))},
	}}
	t.Styles["ProgressBar"] = &Style{TextColor: cp(Ref("text")), Boxes: map[string]*Box{
		"normal": {Bg: cp(Ref("control")), Radius: fp(5)},
		"fill":   {Bg: cp(Ref("accent")), Radius: fp(5)},
	}}
	t.Styles["TextInput"] = &Style{FontSize: 15, TextColor: cp(Ref("text")), Boxes: map[string]*Box{
		"normal":    {Bg: cp(Ref("bg")), Border: cp(Ref("border")), BorderW: fp(1), Radius: fp(8), Pad: pad(12, 8, 12, 8), Text: cp(Ref("text"))},
		"hover":     {Border: cp(Lit("#47526b"))},
		"focus":     {Border: cp(Ref("accent")), BorderW: fp(2)},
		"disabled":  {Bg: cp(Ref("panel")), Text: cp(Ref("text_disabled"))},
		"selection": {Bg: cp(Lit("#4f9dff66"))},
		"caret":     {Bg: cp(Ref("text"))},
		"title":     {Text: cp(Ref("text_muted"))}, // placeholder text
	}}
	t.Styles["ItemList"] = &Style{FontSize: 15, TextColor: cp(Ref("text")), Boxes: map[string]*Box{
		"normal":        {Bg: cp(Ref("bg")), Border: cp(Ref("border")), BorderW: fp(1), Radius: fp(10), Pad: pad(8, 8, 8, 8)},
		"focus":         {Border: cp(Ref("accent")), BorderW: fp(2)},
		"item":          {Bg: cp(Ref("panel_alt")), Radius: fp(8), Pad: pad(12, 8, 12, 8), Text: cp(Ref("text"))},
		"item_hover":    {Bg: cp(Lit("#2d3649"))},
		"item_selected": {Bg: cp(Lit("#25446f")), Border: cp(Ref("accent")), BorderW: fp(1.5)},
		"title":         {Text: cp(Ref("text_muted"))}, // second line of an item
	}}
	t.Styles["Scroll"] = &Style{Boxes: map[string]*Box{
		"thumb": {Bg: cp(Lit("#ffffff38")), Radius: fp(3)},
	}}
	t.Styles["Popup"] = &Style{FontSize: 17, TextColor: cp(Ref("text")), Boxes: map[string]*Box{
		"normal": {Bg: cp(Ref("panel")), Border: cp(Ref("border")), BorderW: fp(1), Radius: fp(14), Pad: pad(20, 20, 20, 20),
			Shadow: &Shadow{Color: Ref("shadow"), DY: 8, Blur: 24}},
		"dim": {Bg: cp(Ref("dim"))},
	}}
	// ---- version 8 ----
	t.Styles["Separator"] = &Style{Boxes: map[string]*Box{
		"normal": {Bg: cp(Ref("border")), BorderW: fp(1), Pad: pad(0, 4, 0, 4)}, // border_w: thickness of the line
	}}
	t.Styles["RadioButton"] = &Style{FontSize: 15, TextColor: cp(Ref("text")), Boxes: map[string]*Box{
		"normal":   {Bg: cp(Ref("bg")), Border: cp(Ref("border")), BorderW: fp(1.5), Pad: pad(26, 0, 0, 0), Text: cp(Ref("text"))},
		"hover":    {Border: cp(Ref("accent_hover"))},
		"on":       {Border: cp(Ref("accent")), Text: cp(Ref("accent"))}, // Text: the dot
		"disabled": {Border: cp(Ref("text_disabled"))},
		"focus":    {Border: cp(Ref("accent")), BorderW: fp(2)},
	}}
	t.Styles["OptionButton"] = &Style{FontSize: 15, TextColor: cp(Ref("text")), Boxes: map[string]*Box{
		"normal":   {Bg: cp(Ref("control")), Border: cp(Ref("border")), BorderW: fp(1), Radius: fp(8), Pad: pad(14, 9, 34, 9)},
		"hover":    {Bg: cp(Ref("control_hover"))},
		"pressed":  {Bg: cp(Ref("control_press"))},
		"disabled": {Bg: cp(Ref("panel")), Text: cp(Ref("text_disabled"))},
		"focus":    {Border: cp(Ref("accent")), BorderW: fp(2)},
		"title":    {Text: cp(Ref("text_muted"))}, // the placeholder and the arrow
	}}
	t.Styles["Popup.dropdown"] = &Style{Boxes: map[string]*Box{
		"normal": {Bg: cp(Ref("panel_alt")), Border: cp(Ref("border")), BorderW: fp(1), Radius: fp(8), Pad: pad(4, 4, 4, 4),
			Shadow: &Shadow{Color: Ref("shadow"), DY: 6, Blur: 16}},
	}}
	t.Styles["ItemList.dropdown"] = &Style{Boxes: map[string]*Box{
		"normal":        {Bg: cp(Lit("#00000000")), Border: cp(Lit("#00000000")), BorderW: fp(0), Radius: fp(0), Pad: pad(0, 0, 0, 0)},
		"item":          {Bg: cp(Lit("#00000000")), Radius: fp(6), Pad: pad(10, 5, 10, 5)},
		"item_hover":    {Bg: cp(Ref("control_hover"))},
		"item_selected": {Bg: cp(Lit("#25446f")), Border: cp(Lit("#00000000")), BorderW: fp(0)},
	}}
	t.Styles["TabContainer"] = &Style{FontSize: 15, TextColor: cp(Ref("text_muted")), Boxes: map[string]*Box{
		"normal":       {Bg: cp(Lit("#00000000")), Pad: pad(0, 10, 0, 0)}, // pad top: gap between the bar and the page
		"bar":          {Border: cp(Ref("border")), BorderW: fp(1)},       // the line under the tabs
		"tab":          {Bg: cp(Lit("#00000000")), Radius: fp(8), Pad: pad(16, 8, 16, 8), Text: cp(Ref("text_muted"))},
		"tab_hover":    {Bg: cp(Ref("control_hover")), Text: cp(Ref("text"))},
		"tab_selected": {Bg: cp(Ref("panel_alt")), Text: cp(Ref("text")), Border: cp(Ref("accent")), BorderW: fp(2)}, // border_w: thickness of the line under the tab
		"focus":        {Border: cp(Ref("accent")), BorderW: fp(2)},
		"disabled":     {Text: cp(Ref("text_disabled"))},
	}}
	t.Styles["SpinBox"] = &Style{FontSize: 15, TextColor: cp(Ref("text")), Boxes: map[string]*Box{
		"normal":         {Bg: cp(Ref("bg")), Border: cp(Ref("border")), BorderW: fp(1), Radius: fp(8), Pad: pad(12, 8, 12, 8), Text: cp(Ref("text"))},
		"hover":          {Border: cp(Lit("#47526b"))},
		"focus":          {Border: cp(Ref("accent")), BorderW: fp(2)},
		"disabled":       {Bg: cp(Ref("panel")), Text: cp(Ref("text_disabled"))},
		"button":         {Bg: cp(Ref("control")), Radius: fp(5), Text: cp(Ref("text_muted"))}, // the arrows
		"button_hover":   {Bg: cp(Ref("control_hover")), Text: cp(Ref("text"))},
		"button_pressed": {Bg: cp(Ref("control_press"))},
		"selection":      {Bg: cp(Lit("#4f9dff66"))},
		"caret":          {Bg: cp(Ref("text"))},
	}}
	t.Styles["TextArea"] = &Style{FontSize: 15, TextColor: cp(Ref("text")), Boxes: map[string]*Box{
		"normal":    {Bg: cp(Ref("bg")), Border: cp(Ref("border")), BorderW: fp(1), Radius: fp(8), Pad: pad(12, 10, 12, 10), Text: cp(Ref("text"))},
		"hover":     {Border: cp(Lit("#47526b"))},
		"focus":     {Border: cp(Ref("accent")), BorderW: fp(2)},
		"disabled":  {Bg: cp(Ref("panel")), Text: cp(Ref("text_disabled"))},
		"selection": {Bg: cp(Lit("#4f9dff66"))},
		"caret":     {Bg: cp(Ref("text"))},
		"title":     {Text: cp(Ref("text_muted"))},
	}}
	t.Styles["Spinner"] = &Style{TextColor: cp(Ref("accent"))}
	t.Styles["Menu"] = &Style{FontSize: 15, TextColor: cp(Ref("text")), Boxes: map[string]*Box{
		"normal": {Bg: cp(Ref("panel_alt")), Border: cp(Ref("border")), BorderW: fp(1), Radius: fp(10), Pad: pad(6, 6, 6, 6),
			Shadow: &Shadow{Color: Ref("shadow"), DY: 6, Blur: 18}},
		"item":          {Bg: cp(Lit("#00000000")), Radius: fp(6), Pad: pad(12, 6, 12, 6), Text: cp(Ref("text"))},
		"item_hover":    {Bg: cp(Ref("accent")), Text: cp(Lit("#ffffff"))},
		"item_disabled": {Text: cp(Ref("text_disabled"))},
		"separator":     {Bg: cp(Lit("#414b63")), BorderW: fp(1), Pad: pad(8, 4, 8, 4)},
		"title":         {Text: cp(Ref("text_muted"))}, // shortcuts and check marks
	}}
	t.Styles["Dialog"] = &Style{FontSize: 15, TextColor: cp(Ref("text")), Boxes: map[string]*Box{
		"normal": {Bg: cp(Ref("panel")), Border: cp(Ref("border")), BorderW: fp(1), Radius: fp(14), Pad: pad(22, 20, 22, 18),
			Shadow: &Shadow{Color: Ref("shadow"), DY: 8, Blur: 24}},
		"dim": {Bg: cp(Ref("dim"))},
	}}
	t.Styles["Label.dialogtitle"] = &Style{FontSize: 19, TextColor: cp(Ref("text"))}
	t.Styles[ToastType] = &Style{FontSize: 14, TextColor: cp(Ref("text")), Boxes: map[string]*Box{
		"normal": {Bg: cp(Lit("#10141cf2")), Border: cp(Ref("border")), BorderW: fp(1), Radius: fp(10), Pad: pad(16, 10, 16, 10),
			Shadow: &Shadow{Color: Ref("shadow"), DY: 4, Blur: 12}},
	}}
	t.Styles[TooltipType] = &Style{FontSize: 13, TextColor: cp(Ref("text")), Boxes: map[string]*Box{
		"normal": {Bg: cp(Lit("#0b0d12")), Border: cp(Ref("border")), BorderW: fp(1), Radius: fp(6), Pad: pad(9, 6, 9, 6)},
	}}
	return t
}
