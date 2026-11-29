package uispec

import (
	"encoding/json"
	"image/color"
	"reflect"
	"strings"
	"testing"
)

func TestDefaultsRoundTripAsNothing(t *testing.T) {
	for _, k := range All {
		d := Defaults(k)
		if j := ToJSON(k, &d); j != nil {
			b, _ := json.Marshal(j)
			t.Errorf("%s: defaults serialize as %s, want nothing", k, b)
		}
		p, err := FromJSON(k, nil)
		if err != nil || !reflect.DeepEqual(*p, d) {
			t.Errorf("%s: FromJSON(nil) differs from the defaults (%v)", k, err)
		}
	}
}

func TestRoundTripChangedProps(t *testing.T) {
	red := color.RGBA{255, 0, 0, 128}
	for _, k := range All {
		p := Defaults(k)
		p.Anchors = [4]float64{0.1, 0.2, 0.9, 1}
		p.Offsets = [4]float64{1, 2, 3, 4}
		p.MinW, p.MinH = 10, 20
		p.HAlign, p.VAlign, p.HExpand, p.VExpand, p.Stretch = AlignCenter, AlignEnd, true, true, 2.5
		p.Hidden = !p.Hidden
		p.Clip = true
		p.Mouse, p.Focus = MousePass, FocusClick
		p.Tooltip, p.Variant = "tip", "v"
		p.Neighbors = [4]string{"a", "", "c", ""}
		for _, f := range []string{"text", "placeholder"} {
			if Applicable(k, f) {
				if f == "text" {
					p.Text = "привет"
				} else {
					p.Placeholder = "ph"
				}
			}
		}
		if Applicable(k, "color") {
			p.Color = &red
		}
		if Applicable(k, "font_size") {
			p.FontSize = 22
		}
		switch k {
		case Slider, ProgressBar:
			p.Min, p.Max, p.Value, p.Step = -5, 5, 2, 0.5
			if k == ProgressBar {
				p.Step = 0 // only sliders have a step
			}
		case Image:
			p.Texture, p.Patch, p.Fit = "assets/a.png", [4]int{1, 2, 3, 4}, FitCover
		case ItemList:
			p.Columns, p.ItemW, p.ItemH, p.Items = 3, 100, 80, []string{"a\nb", "c"}
		case Grid:
			p.Columns = 5
		case Margin:
			p.Margin = [4]float64{1, 2, 3, 4}
		case Scroll:
			p.ScrollH, p.ScrollV = true, false
		case Popup:
			p.Modal, p.EscClose = false, false
		case Button:
			p.Toggle, p.Checked, p.Icon, p.Wrap = true, true, "assets/i.png", true
		}
		j := ToJSON(k, &p)
		b, err := json.Marshal(j)
		if err != nil {
			t.Fatal(err)
		}
		var j2 JSON
		if err := json.Unmarshal(b, &j2); err != nil {
			t.Fatalf("%s: %v (%s)", k, err, b)
		}
		back, err := FromJSON(k, &j2)
		if err != nil {
			t.Fatalf("%s: %v (%s)", k, err, b)
		}
		// fields the kind does not use are dropped by design: compare what the kind uses
		want := p
		want2 := *back
		for _, f := range []*Props{&want, &want2} {
			if !Applicable(k, "text") {
				f.Text = ""
			}
			if !Applicable(k, "placeholder") {
				f.Placeholder = ""
			}
			if !Applicable(k, "color") {
				f.Color = nil
			}
			if !Applicable(k, "font_size") {
				f.FontSize = 0
			}
		}
		if !reflect.DeepEqual(want, want2) {
			t.Errorf("%s:\n got %+v\nwant %+v\njson %s", k, want2, want, b)
		}
	}
}

func TestApplicable(t *testing.T) {
	cases := []struct {
		k Kind
		f string
		w bool
	}{{Label, "text", true}, {Label, "columns", false}, {Grid, "columns", true}, {Slider, "value", true},
		{Label, "value", false}, {Image, "patch", true}, {Button, "patch", false}, {Popup, "modal", true},
		{Label, "nonsense", false}, {Spacer, "anchors", true}, {Spacer, "text", false}, {TextInput, "password", true}}
	for _, c := range cases {
		if got := Applicable(c.k, c.f); got != c.w {
			t.Errorf("Applicable(%s, %s) = %v", c.k, c.f, got)
		}
	}
}

func TestJSONUnknownFieldRejected(t *testing.T) {
	var j JSON
	if err := json.Unmarshal([]byte(`{"text":"a","colour":"#fff"}`), &j); err == nil {
		t.Fatal("unknown field accepted")
	}
}

func TestColors(t *testing.T) {
	for in, want := range map[string]color.RGBA{"#ff8800": {255, 136, 0, 255}, "#FF880080": {255, 136, 0, 128}, "#000000": {0, 0, 0, 255}} {
		got, err := ParseColor(in)
		if err != nil || got != want {
			t.Errorf("%s -> %v %v", in, got, err)
		}
	}
	for _, bad := range []string{"", "#", "#fff", "ff8800", "#gg0000", "#ff88000", "red", "#ff8800 ", "\x00"} {
		if _, err := ParseColor(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if FormatColor(color.RGBA{1, 2, 3, 255}) != "#010203" || FormatColor(color.RGBA{1, 2, 3, 4}) != "#01020304" {
		t.Fatal("format")
	}
}

func TestClamp(t *testing.T) {
	p := Props{Min: 0, Max: 10, Step: 2}
	for in, want := range map[float64]float64{-3: 0, 0: 0, 2.9: 2, 3.1: 4, 9: 10, 100: 10} {
		if got := p.Clamp(in); got != want {
			t.Errorf("Clamp(%v) = %v want %v", in, got, want)
		}
	}
	nan := 0.0
	nan = nan / nan
	if got := p.Clamp(nan); got != 0 {
		t.Errorf("Clamp(NaN) = %v", got)
	}
	if got := (&Props{Min: 5, Max: 1}).Clamp(3); got != 5 {
		t.Errorf("inverted range: %v", got)
	}
}

func TestFromJSONLimits(t *testing.T) {
	big := strings.Repeat("x", MaxText+1)
	for name, doc := range map[string]string{
		"text":      `{"text":"` + big + `"}`,
		"tooltip":   `{"tooltip":"` + strings.Repeat("y", MaxTooltip+1) + `"}`,
		"offset":    `{"offsets":[0,0,100001,0]}`,
		"nan-ish":   `{"offsets":[0,0,1e999,0]}`,
		"neg min":   `{"min_size":[-1,0]}`,
		"stretch":   `{"stretch":-1}`,
		"font":      `{"font_size":3}`,
		"max_len":   `{"max_len":0}`,
		"patch":     `{"patch":[5000,0,0,0]}`,
		"item len":  `{"items":["` + strings.Repeat("z", MaxItemText+1) + `"]}`,
		"neighbour": `{"neighbors":["` + strings.Repeat("n", MaxNameRef+1) + `","","",""]}`,
	} {
		kind := Label
		switch name {
		case "max_len":
			kind = TextInput
		case "patch":
			kind = Image
		case "item len":
			kind = ItemList
		}
		var j JSON
		if err := json.Unmarshal([]byte(doc), &j); err != nil {
			continue // rejected already by the decoder
		}
		if _, err := FromJSON(kind, &j); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func FuzzFromJSON(f *testing.F) {
	f.Add(`{"anchors":[0,0,1,1],"text":"a","columns":3,"items":["x"],"color":"#ffffff"}`)
	f.Add(`{"min":1,"max":0}`)
	f.Fuzz(func(t *testing.T, s string) {
		var j JSON
		if json.Unmarshal([]byte(s), &j) != nil {
			return
		}
		for _, k := range All {
			p, err := FromJSON(k, &j)
			if err != nil {
				continue
			}
			out := ToJSON(k, p)
			b, err := json.Marshal(out)
			if err != nil {
				t.Fatal(err)
			}
			var j2 JSON
			if err := json.Unmarshal(b, &j2); err != nil {
				t.Fatalf("%s: saved ui does not parse: %v (%s)", k, err, b)
			}
			if _, err := FromJSON(k, &j2); err != nil {
				t.Fatalf("%s: saved ui does not validate: %v (%s)", k, err, b)
			}
		}
	})
}

func TestClampTinyStepDoesNotOverflow(t *testing.T) {
	p := Props{Min: 0, Max: 1e9, Step: 1e-300}
	if v := p.Clamp(5e8); v != 5e8 {
		t.Fatalf("%v", v)
	}
	p = Props{Min: -1e5, Max: 1e5, Step: 1e-12}
	if v := p.Clamp(123.456); v != 123.456 {
		t.Fatalf("%v", v)
	}
	var j JSON
	if err := json.Unmarshal([]byte(`{"min":0,"max":1000,"step":1e-9}`), &j); err != nil {
		t.Fatal(err)
	}
	if _, err := FromJSON(Slider, &j); err == nil {
		t.Fatal("a step of a trillionth of the range accepted")
	}
}
