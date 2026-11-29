package uispec

import (
	"image/color"
	"strings"
	"testing"
)

func TestDefaultThemeValid(t *testing.T) {
	d := DefaultTheme()
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
	b, err := MarshalTheme(d)
	if err != nil {
		t.Fatal(err)
	}
	back, err := ParseTheme(b)
	if err != nil {
		t.Fatal(err)
	}
	if len(back.Styles) != len(d.Styles) {
		t.Fatalf("styles %d != %d", len(back.Styles), len(d.Styles))
	}
	if !IsThemeDoc(b) || IsThemeDoc([]byte(`{"type":"scene"}`)) {
		t.Fatal("IsThemeDoc")
	}
}

func TestThemeResolveFallbacksAndOverride(t *testing.T) {
	user := &Theme{
		Colors: map[string]Color{"accent": Lit("#ff0000")},
		Styles: map[string]*Style{"Button": {Boxes: map[string]*Box{"hover": {Radius: fp(2)}}}},
	}
	ts := Themes{user, DefaultTheme()}
	hover := ts.Box("Button", "", "hover")
	if hover.Radius != 2 {
		t.Fatalf("user radius not applied: %v", hover.Radius)
	}
	// color not set by the user's hover: from the built-in hover
	if hover.Bg != (color.RGBA{0x34, 0x3d, 0x52, 0xff}) {
		t.Fatalf("hover bg %v", hover.Bg)
	}
	// pressed falls back to hover (radius 2) but has its own bg
	pr := ts.Box("Button", "", "pressed")
	if pr.Radius != 2 || pr.Bg != (color.RGBA{0x1f, 0x25, 0x35, 0xff}) {
		t.Fatalf("pressed %+v", pr)
	}
	// variant: primary normal bg is $accent: the user's red wins over the built-in blue
	pri := ts.Box("Button", "primary", "normal")
	if pri.Bg != (color.RGBA{0xff, 0, 0, 0xff}) {
		t.Fatalf("variant accent %v", pri.Bg)
	}
	// the variant inherits what it does not define from the base style
	if pri.Radius != 8 || pri.Pad != [4]float64{16, 9, 16, 9} {
		t.Fatalf("variant base: %+v", pri)
	}
	if got := ts.TextColor("Button", "primary", "normal"); got != (color.RGBA{255, 255, 255, 255}) {
		t.Fatalf("text color %v", got)
	}
}

func TestThemeInvalid(t *testing.T) {
	bad := map[string]string{
		"unknown color":  `{"colors":{},"styles":{"Button":{"boxes":{"normal":{"bg":"$nope"}}}}}`,
		"bad style":      `{"styles":{"Nope":{}}}`,
		"bad box":        `{"styles":{"Button":{"boxes":{"wat":{}}}}}`,
		"bad font":       `{"styles":{"Button":{"font":"zz"}}}`,
		"bad path":       `{"fonts":{"a":{"file":"../x.ttf"}}}`,
		"abs path":       `{"fonts":{"a":{"file":"/x.ttf"}}}`,
		"default font":   `{"default_font":"x"}`,
		"huge radius":    `{"styles":{"Button":{"boxes":{"normal":{"radius":1e9}}}}}`,
		"bad color":      `{"colors":{"a":"red"}}`,
		"ref in colors":  `{"colors":{"a":"$b","b":"#000000"}}`,
		"unknown field":  `{"zzz":1}`,
		"bad variant":    `{"styles":{"Button.":{}}}`,
		"shadow blur":    `{"styles":{"Button":{"boxes":{"normal":{"shadow":{"color":"#000000","blur":9999}}}}}}`,
		"patch negative": `{"styles":{"Button":{"boxes":{"normal":{"patch":[-1,0,0,0]}}}}}`,
	}
	for name, body := range bad {
		doc := `{"version":7,"type":"theme","theme":` + body + `}`
		if _, err := ParseTheme([]byte(doc)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	for _, doc := range []string{``, `{`, `{"version":7,"type":"scene","theme":{}}`, `{"version":6,"type":"theme","theme":{}}`,
		`{"version":99,"type":"theme","theme":{}}`, `{"version":7,"type":"theme"}`, `null`} {
		if _, err := ParseTheme([]byte(doc)); err == nil {
			t.Errorf("accepted %q", doc)
		}
	}
	if _, err := ParseTheme([]byte(strings.Repeat(" ", MaxThemeBytes+1))); err == nil {
		t.Error("oversize theme accepted")
	}
}

func FuzzParseTheme(f *testing.F) {
	f.Add(DefaultThemeJSON())
	f.Add([]byte(`{"version":7,"type":"theme","theme":{"colors":{"a":"#112233"}}}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		th, err := ParseTheme(data)
		if err != nil {
			return
		}
		if _, err := MarshalTheme(th); err != nil {
			t.Fatalf("accepted theme does not marshal: %v", err)
		}
		_ = Themes{th, DefaultTheme()}.Box("Button", "x", "pressed")
	})
}

func TestThemeFallbackOrderIsThemeFirst(t *testing.T) {
	red := Lit("#ff0000")
	user := &Theme{Styles: map[string]*Style{"Button": {Boxes: map[string]*Box{"normal": {Bg: &red}}}}}
	ts := Themes{user, DefaultTheme()}
	// the project's own base state beats the built-in theme's hover
	if b := ts.Box("Button", "", "hover"); b.Bg != (color.RGBA{255, 0, 0, 255}) {
		t.Fatalf("hover bg %v", b.Bg)
	}
	// fields the project's normal does not give still come from the built-in hover
	if b := ts.Box("Button", "", "hover"); b.Radius != 8 {
		t.Fatalf("radius %v", b.Radius)
	}
	// inside one theme: variant state, variant normal, base state, base normal
	green := Lit("#00ff00")
	blue := Lit("#0000ff")
	user2 := &Theme{Styles: map[string]*Style{
		"Button.x": {Boxes: map[string]*Box{"normal": {Bg: &green}}},
		"Button":   {Boxes: map[string]*Box{"hover": {Bg: &blue}}},
	}}
	if b := (Themes{user2, DefaultTheme()}).Box("Button", "x", "hover"); b.Bg != (color.RGBA{0, 0, 255, 255}) {
		t.Fatalf("base hover must beat variant normal: %v", b.Bg)
	}
	if b := (Themes{user2, DefaultTheme()}).Box("Button", "y", "hover"); b.Bg != (color.RGBA{0, 0, 255, 255}) {
		t.Fatalf("unknown variant falls to the base hover: %v", b.Bg)
	}
}

func TestVariantStateSpecificity(t *testing.T) {
	ts := Themes{DefaultTheme()}
	dis := ts.Box("Button", "", "disabled")
	if b := ts.Box("Button", "danger", "disabled"); b.Bg != dis.Bg || b.Bg == (color.RGBA{0xe5, 0x48, 0x4d, 0xff}) {
		t.Fatalf("disabled danger button must look disabled: %v (disabled %v)", b.Bg, dis.Bg)
	}
	on := ts.Box("Button", "", "on")
	if on.Bg.A == 0 {
		t.Fatal("the built-in theme must define Button.on")
	}
	if b := ts.Box("Button", "flat", "on"); b.Bg != on.Bg {
		t.Fatalf("checked flat toggle must look on: %v want %v", b.Bg, on.Bg)
	}
	// a variant's own state still wins over the base state
	if b := ts.Box("Button", "primary", "hover"); b.Bg != (color.RGBA{0x6b, 0xb0, 0xff, 0xff}) {
		t.Fatalf("primary hover %v", b.Bg)
	}
	// the project's plain normal still beats the built-in theme's hover
	red := Lit("#ff0000")
	user := &Theme{Styles: map[string]*Style{"Button": {Boxes: map[string]*Box{"normal": {Bg: &red}}}}}
	if b := (Themes{user, DefaultTheme()}).Box("Button", "", "hover"); b.Bg != (color.RGBA{255, 0, 0, 255}) {
		t.Fatalf("%v", b.Bg)
	}
}

func TestDefaultThemeStylesTheNewKinds(t *testing.T) {
	ts := Themes{DefaultTheme()}
	for _, k := range []Kind{RadioButton, OptionButton, TabContainer, SpinBox, TextArea, Separator, Menu, Dialog} {
		for _, part := range []string{"normal", "hover", "focus"} {
			if b := ts.Box(string(k), "", part); b.Bg.A == 0 && b.Border.A == 0 && b.Text.A == 0 && k != TabContainer {
				t.Errorf("%s %s has no look", k, part)
			}
		}
	}
	for _, part := range []string{"tab", "tab_hover", "tab_selected", "bar"} {
		if b := ts.Box("TabContainer", "", part); b.Bg.A == 0 && b.Border.A == 0 && b.Text.A == 0 {
			t.Errorf("tabs: %s", part)
		}
	}
	for _, part := range []string{"button", "button_hover", "button_pressed"} {
		if b := ts.Box("SpinBox", "", part); b.Bg.A == 0 {
			t.Errorf("spin box arrows: %s", part)
		}
	}
	if b := ts.Box(ToastType, "", "normal"); b.Bg.A == 0 || b.Radius == 0 {
		t.Error("toast")
	}
	if b := ts.Box("Popup", "dropdown", "normal"); b.Bg.A == 0 || b.Radius != 8 {
		t.Error("drop-down popup")
	}
	if !ValidStyleKey("Toast") || !ValidStyleKey("Menu.compact") || ValidStyleKey("Menu.") {
		t.Error("style keys")
	}
	for _, k := range All {
		if MinVersion(k) < 7 || MinVersion(k) > 8 {
			t.Errorf("%s: version %d", k, MinVersion(k))
		}
	}
}
