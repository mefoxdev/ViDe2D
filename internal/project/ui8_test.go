package project

import (
	"image/color"
	"strings"
	"testing"

	"github.com/mefoxdev/vide-formats/scene"
	"github.com/mefoxdev/vide-formats/uispec"
)

func uiScene8(t *testing.T) *scene.Scene {
	t.Helper()
	s := scene.New("App")
	cv := s.Add(nil, scene.KindCanvas, "UI")
	tabs := s.Add(cv, scene.KindTabContainer, "Tabs")
	tabs.UI.Items = []string{"General", "Sound"}
	tabs.UI.Selected = 2
	page := s.Add(tabs, scene.KindVBox, "General")
	opt := s.Add(page, scene.KindOptionButton, "Quality")
	opt.UI.Items, opt.UI.Selected, opt.UI.Placeholder = []string{"Low", "High"}, 2, "Pick"
	spin := s.Add(page, scene.KindSpinBox, "Volume")
	spin.UI.Min, spin.UI.Max, spin.UI.Step, spin.UI.Value, spin.UI.Prefix, spin.UI.Suffix = 0, 100, 5, 40, "x", " %"
	r := s.Add(page, scene.KindRadioButton, "Easy")
	r.UI.Group, r.UI.Checked = "difficulty", true
	s.Add(page, scene.KindSeparator, "Line")
	cr := s.Add(page, scene.KindColorRect, "Bar")
	c1, c2 := color.RGBA{255, 0, 0, 255}, color.RGBA{0, 0, 255, 128}
	cr.UI.Color, cr.UI.Color2, cr.UI.Vertical = &c1, &c2, true
	ta := s.Add(page, scene.KindTextArea, "Notes")
	ta.UI.Text, ta.UI.MaxLen = "line1\nстрока 2", uispec.MaxAreaLen
	fl := s.Add(page, scene.KindFlowBox, "Chips")
	s.Add(fl, scene.KindButton, "chip")
	ar := s.Add(page, scene.KindAspectRatio, "Cover")
	ar.UI.Ratio = 1.5
	s.Add(ar, scene.KindImage, "img")
	sp := s.Add(page, scene.KindHSplit, "Split")
	sp.UI.Split = 0.3
	s.Add(sp, scene.KindPanel, "left")
	s.Add(sp, scene.KindPanel, "right")
	s.Add(page, scene.KindSpinner, "Busy").UI.Speed = 2
	m := s.Add(cv, scene.KindMenu, "Ctx")
	m.UI.Items = []string{"Open\tCtrl+O", "-", "[x] Grid", "!Delete"}
	d := s.Add(cv, scene.KindDialog, "Confirm")
	d.UI.Text, d.UI.OKText, d.UI.CancelText = "Quit?", "Yes", ""
	s.Add(d, scene.KindLabel, "msg")
	return s
}

func TestV8KindsRoundTripAndVersion(t *testing.T) {
	s := uiScene8(t)
	if VersionFor(s) != 8 {
		t.Fatalf("version %d", VersionFor(s))
	}
	data, err := Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	back, err := Unmarshal(data)
	if err != nil {
		t.Fatalf("%v\n%s", err, data)
	}
	again, _ := Marshal(back)
	if string(data) != string(again) {
		t.Fatalf("not stable:\n%s\n---\n%s", data, again)
	}
	var d *scene.Node
	back.Root.Walk(func(n *scene.Node, _ int) {
		if n.Name == "Confirm" {
			d = n
		}
	})
	if d == nil || d.UI.OKText != "Yes" || d.UI.CancelText != "" || d.UI.Text != "Quit?" {
		t.Fatalf("dialog: %+v", d.UI)
	}
}

func TestOlderUIDocumentsStayAtV7(t *testing.T) {
	s := uiScene(t) // the version 7 kinds only
	data, _ := Marshal(s)
	if FileVersion(data) != 7 {
		t.Fatalf("a document without new kinds is written as v%d", FileVersion(data))
	}
	// adding one new kind raises the version, removing it lowers it again
	cv := s.Root.Children[0]
	n := s.Add(cv, scene.KindSeparator, "sep")
	data, _ = Marshal(s)
	if FileVersion(data) != 8 {
		t.Fatalf("v%d", FileVersion(data))
	}
	s.Remove(n)
	data, _ = Marshal(s)
	if FileVersion(data) != 7 {
		t.Fatalf("v%d", FileVersion(data))
	}
}

func TestV8KindsNeedV8(t *testing.T) {
	doc := func(v int, kind string) string {
		return `{"version":` + string(rune('0'+v)) + `,"type":"scene","scene":{"name":"S","kind":"Node","children":[{"name":"C","kind":"Canvas","children":[{"name":"x","kind":"` + kind + `"}]}]}}`
	}
	for _, k := range []string{"Separator", "ColorRect", "RadioButton", "OptionButton", "TabContainer", "SpinBox", "TextArea", "FlowBox", "AspectRatio", "HSplit", "VSplit", "Spinner", "Menu", "Dialog"} {
		if _, err := Unmarshal([]byte(doc(7, k))); err == nil || !strings.Contains(err.Error(), "version 8") {
			t.Errorf("%s in a v7 file: %v", k, err)
		}
		if _, err := Unmarshal([]byte(doc(8, k))); err != nil {
			t.Errorf("%s in a v8 file: %v", k, err)
		}
	}
	if _, err := Unmarshal([]byte(strings.Replace(doc(8, "Label"), `"version":8`, `"version":9`, 1))); err == nil {
		t.Error("v9 accepted")
	}
}

func wrap8(children string) string {
	return `{"version":8,"type":"scene","scene":{"name":"S","kind":"Node","children":[{"name":"C","kind":"Canvas","children":[` + children + `]}]}}`
}

func TestV8Rejects(t *testing.T) {
	bad := map[string]string{
		"ratio zero":           wrap8(`{"name":"a","kind":"AspectRatio","ui":{"ratio":0}}`),
		"ratio huge":           wrap8(`{"name":"a","kind":"AspectRatio","ui":{"ratio":100}}`),
		"split range":          wrap8(`{"name":"a","kind":"HSplit","ui":{"split":1.5}}`),
		"three in a split":     wrap8(`{"name":"a","kind":"HSplit","children":[{"name":"1","kind":"Spacer"},{"name":"2","kind":"Spacer"},{"name":"3","kind":"Spacer"}]}`),
		"two in aspect":        wrap8(`{"name":"a","kind":"AspectRatio","children":[{"name":"1","kind":"Spacer"},{"name":"2","kind":"Spacer"}]}`),
		"two in a dialog":      wrap8(`{"name":"a","kind":"Dialog","children":[{"name":"1","kind":"Spacer"},{"name":"2","kind":"Spacer"}]}`),
		"dialog not in canvas": wrap8(`{"name":"p","kind":"Panel","children":[{"name":"d","kind":"Dialog"}]}`),
		"menu not in canvas":   wrap8(`{"name":"p","kind":"Panel","children":[{"name":"m","kind":"Menu"}]}`),
		"children of menu":     wrap8(`{"name":"m","kind":"Menu","children":[{"name":"1","kind":"Spacer"}]}`),
		"selected beyond":      wrap8(`{"name":"o","kind":"OptionButton","ui":{"items":["a"],"selected":3}}`),
		"selected negative":    wrap8(`{"name":"o","kind":"OptionButton","ui":{"selected":-1}}`),
		"too many tabs":        wrap8(`{"name":"t","kind":"TabContainer","ui":{"items":[` + strings.TrimSuffix(strings.Repeat(`"x",`, uispec.MaxTabs+1), ",") + `]}}`),
		"spin range":           wrap8(`{"name":"s","kind":"SpinBox","ui":{"min":5,"max":1}}`),
		"spin step":            wrap8(`{"name":"s","kind":"SpinBox","ui":{"min":0,"max":1000,"step":1e-9}}`),
		"prefix long":          wrap8(`{"name":"s","kind":"SpinBox","ui":{"prefix":"` + strings.Repeat("p", 40) + `"}}`),
		"area max_len":         wrap8(`{"name":"t","kind":"TextArea","ui":{"max_len":100001}}`),
		"input max_len":        wrap8(`{"name":"t","kind":"TextInput","ui":{"max_len":10001}}`),
		"color2 bad":           wrap8(`{"name":"c","kind":"ColorRect","ui":{"color2":"red"}}`),
		"speed":                wrap8(`{"name":"s","kind":"Spinner","ui":{"speed":100}}`),
		"group on label":       wrap8(`{"name":"l","kind":"Label","ui":{"group":"g"}}`),
		"ratio on panel":       wrap8(`{"name":"l","kind":"Panel","ui":{"ratio":2}}`),
		"ok_text long":         wrap8(`{"name":"d","kind":"Dialog","ui":{"ok_text":"` + strings.Repeat("o", 41) + `"}}`),
		"unknown field":        wrap8(`{"name":"d","kind":"Dialog","ui":{"okay":"x"}}`),
		"text on spinbox":      wrap8(`{"name":"s","kind":"SpinBox","ui":{"text":"5"}}`),
		"items on label":       wrap8(`{"name":"s","kind":"Label","ui":{"items":["a"]}}`),
	}
	for name, doc := range bad {
		if _, err := Unmarshal([]byte(doc)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	good := map[string]string{
		"dialog in canvas": wrap8(`{"name":"d","kind":"Dialog","ui":{"modal":false,"ok_text":"Да","cancel_text":""},"children":[{"name":"m","kind":"Label"}]}`),
		"menu in canvas":   wrap8(`{"name":"m","kind":"Menu","ui":{"items":["a","-","[ ] b"]}}`),
		"tabs":             wrap8(`{"name":"t","kind":"TabContainer","ui":{"selected":2,"items":["a","b"]},"children":[{"name":"p1","kind":"Panel"},{"name":"p2","kind":"Panel"}]}`),
	}
	for name, doc := range good {
		if _, err := Unmarshal([]byte(doc)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func FuzzUnmarshalUI8(f *testing.F) {
	s := scene.New("F")
	cv := s.Add(nil, scene.KindCanvas, "UI")
	s.Add(cv, scene.KindSpinBox, "s")
	s.Add(cv, scene.KindMenu, "m").UI.Items = []string{"a", "-"}
	d := s.Add(cv, scene.KindDialog, "d")
	s.Add(d, scene.KindTextArea, "t")
	seed, _ := Marshal(s)
	f.Add(seed)
	f.Add([]byte(wrap8(`{"name":"o","kind":"OptionButton","ui":{"items":["a","b"],"selected":2,"placeholder":"p"}}`)))
	f.Fuzz(func(t *testing.T, data []byte) {
		sc, err := Unmarshal(data)
		if err != nil {
			return
		}
		out, err := Marshal(sc)
		if err != nil {
			t.Fatalf("accepted document does not marshal: %v", err)
		}
		if _, err := Unmarshal(out); err != nil {
			t.Fatalf("saved document does not load: %v\n%s", err, out)
		}
	})
}
