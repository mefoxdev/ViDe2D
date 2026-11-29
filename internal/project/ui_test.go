package project

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/mefoxdev/vide-formats/scene"
	"github.com/mefoxdev/vide-formats/uispec"
)

func uiScene(t *testing.T) *scene.Scene {
	t.Helper()
	s := scene.New("Menu")
	cv := s.Add(nil, scene.KindCanvas, "UI")
	box := s.Add(cv, scene.KindVBox, "Box")
	box.UI.HSep = 12
	l := s.Add(box, scene.KindLabel, "Title")
	l.UI.Text, l.UI.FontSize = "Привет, мир", 24
	b := s.Add(box, scene.KindButton, "Play")
	b.UI.Variant, b.UI.HExpand, b.UI.Toggle = "primary", true, true
	sl := s.Add(box, scene.KindSlider, "Vol")
	sl.UI.Min, sl.UI.Max, sl.UI.Step, sl.UI.Value = 0, 10, 1, 4
	il := s.Add(box, scene.KindItemList, "Games")
	il.UI.Columns, il.UI.ItemW, il.UI.Items = 3, 120, []string{"a", "b"}
	s.Add(cv, scene.KindPopup, "Settings")
	s.UIScale, s.Theme = 1.5, "game/themes/dark.vide.json"
	return s
}

func TestUIRoundTrip(t *testing.T) {
	s := uiScene(t)
	if VersionFor(s) != 7 {
		t.Fatalf("version %d", VersionFor(s))
	}
	data, err := Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	if FileVersion(data) != 7 {
		t.Fatalf("written version %d", FileVersion(data))
	}
	back, err := Unmarshal(data)
	if err != nil {
		t.Fatalf("%v\n%s", err, data)
	}
	data2, _ := Marshal(back)
	if string(data) != string(data2) {
		t.Fatalf("not stable:\n%s\n---\n%s", data, data2)
	}
	if back.UIScale != 1.5 || back.Theme != s.Theme {
		t.Fatal("scene ui settings lost")
	}
	var games *scene.Node
	back.Root.Walk(func(n *scene.Node, _ int) {
		if n.Name == "Games" {
			games = n
		}
	})
	if games == nil || games.UI.Columns != 3 || games.UI.ItemW != 120 || len(games.UI.Items) != 2 {
		t.Fatalf("games: %+v", games)
	}
}

func TestMinimumVersionStaysLow(t *testing.T) {
	s := scene.New("Plain")
	s.Add(nil, scene.KindSprite, "s")
	data, _ := Marshal(s)
	if FileVersion(data) != 5 {
		t.Fatalf("plain scene written as v%d", FileVersion(data))
	}
	s.Add(nil, scene.KindBody, "b")
	data, _ = Marshal(s)
	if FileVersion(data) != 6 {
		t.Fatalf("body scene written as v%d", FileVersion(data))
	}
}

func TestUINeedsV7(t *testing.T) {
	doc := `{"version":6,"type":"scene","scene":{"name":"S","kind":"Node","children":[{"name":"C","kind":"Canvas"}]}}`
	if _, err := Unmarshal([]byte(doc)); err == nil || !strings.Contains(err.Error(), "version 7") {
		t.Fatalf("v6 Canvas accepted: %v", err)
	}
	doc = `{"version":6,"type":"scene","ui_scale":2,"scene":{"name":"S","kind":"Node"}}`
	if _, err := Unmarshal([]byte(doc)); err == nil {
		t.Fatal("v6 ui_scale accepted")
	}
	// the same content in v7 is fine, and an older document upgrades by re-saving
	doc = `{"version":7,"type":"scene","scene":{"name":"S","kind":"Node","children":[{"name":"C","kind":"Canvas"}]}}`
	if _, err := Unmarshal([]byte(doc)); err != nil {
		t.Fatal(err)
	}
	old := `{"version":5,"type":"scene","scene":{"name":"S","kind":"Node","children":[{"name":"a","kind":"Sprite","w":4,"h":4}]}}`
	s, err := Unmarshal([]byte(old))
	if err != nil {
		t.Fatal(err)
	}
	if data, _ := Marshal(s); FileVersion(data) != 5 {
		t.Fatal("v5 document did not stay v5")
	}
}

func wrap(children string) string {
	return `{"version":7,"type":"scene","scene":{"name":"S","kind":"Node","children":[{"name":"C","kind":"Canvas","children":[` + children + `]}]}}`
}

func TestUIRejects(t *testing.T) {
	bad := map[string]string{
		"unknown field":      wrap(`{"name":"a","kind":"Label","ui":{"colour":"#fff"}}`),
		"field not for kind": wrap(`{"name":"a","kind":"Label","ui":{"columns":3}}`),
		"bad align":          wrap(`{"name":"a","kind":"Label","ui":{"h_size":"middle"}}`),
		"bad anchors":        wrap(`{"name":"a","kind":"Label","ui":{"anchors":[0,0,2,1]}}`),
		"inverted anchors":   wrap(`{"name":"a","kind":"Label","ui":{"anchors":[0.8,0,0.2,1]}}`),
		"huge offset":        wrap(`{"name":"a","kind":"Label","ui":{"offsets":[0,0,1e12,0]}}`),
		"bad color":          wrap(`{"name":"a","kind":"Label","ui":{"color":"red"}}`),
		"font size":          wrap(`{"name":"a","kind":"Label","ui":{"font_size":1000}}`),
		"slider range":       wrap(`{"name":"a","kind":"Slider","ui":{"min":5,"max":1}}`),
		"columns":            wrap(`{"name":"a","kind":"Grid","ui":{"columns":0}}`),
		"max_len":            wrap(`{"name":"a","kind":"TextInput","ui":{"max_len":999999}}`),
		"child of leaf":      wrap(`{"name":"a","kind":"Label","children":[{"name":"b","kind":"Label"}]}`),
		"two in margin":      wrap(`{"name":"a","kind":"Margin","children":[{"name":"b","kind":"Label"},{"name":"c","kind":"Label"}]}`),
		"sprite in ui":       wrap(`{"name":"a","kind":"Panel","children":[{"name":"b","kind":"Sprite","w":1,"h":1}]}`),
		"nested canvas":      wrap(`{"name":"a","kind":"Canvas"}`),
		"ui without canvas":  `{"version":7,"type":"scene","scene":{"name":"S","kind":"Node","children":[{"name":"a","kind":"Label"}]}}`,
		"xy on ui":           wrap(`{"name":"a","kind":"Label","x":5}`),
		"ui on sprite":       `{"version":7,"type":"scene","scene":{"name":"S","kind":"Node","children":[{"name":"a","kind":"Sprite","w":1,"h":1,"ui":{}}]}}`,
		"template ui":        wrap(`{"name":"a","kind":"Label","template":true}`),
		"bad texture":        wrap(`{"name":"a","kind":"Image","ui":{"texture":"../x.png"}}`),
		"bad theme path":     wrap(`{"name":"a","kind":"Panel","ui":{"theme":"x.vide.json"}}`),
		"variant dot":        wrap(`{"name":"a","kind":"Button","ui":{"variant":"a.b"}}`),
		"control char text":  wrap(`{"name":"a","kind":"Label","ui":{"text":"a\u0007b"}}`),
		"canvas in chunk":    `{"version":7,"type":"map","scene":{"name":"M","kind":"Node","children":[{"name":"c","kind":"Chunk","chunk":[0,0],"children":[{"name":"C","kind":"Canvas"}]}]}}`,
		"ui root":            `{"version":7,"type":"scene","scene":{"name":"S","kind":"Canvas"}}`,
		"ui_scale tiny":      `{"version":7,"type":"scene","ui_scale":0.1,"scene":{"name":"S","kind":"Node"}}`,
		"theme doc as scene": `{"version":7,"type":"theme","theme":{},"scene":{"name":"S","kind":"Node"}}`,
	}
	for name, doc := range bad {
		if _, err := Unmarshal([]byte(doc)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestUILimits(t *testing.T) {
	// depth: 33 nested boxes under the Canvas is too deep, 32 is fine
	nest := func(n int) string {
		s := ""
		for i := 0; i < n; i++ {
			s += fmt.Sprintf(`{"name":"b%d","kind":"VBox","children":[`, i)
		}
		s += `{"name":"leaf","kind":"Spacer"}`
		s += strings.Repeat("]}", n)
		return s
	}
	if _, err := Unmarshal([]byte(wrap(nest(30)))); err != nil {
		t.Fatalf("depth 31: %v", err)
	}
	if _, err := Unmarshal([]byte(wrap(nest(40)))); err == nil {
		t.Fatal("depth 41 accepted")
	}
	// too many children
	var kids []string
	for i := 0; i < uispec.MaxChildren+1; i++ {
		kids = append(kids, fmt.Sprintf(`{"name":"s%d","kind":"Spacer"}`, i))
	}
	if _, err := Unmarshal([]byte(wrap(`{"name":"v","kind":"VBox","children":[` + strings.Join(kids, ",") + `]}`))); err == nil {
		t.Fatal("too many children accepted")
	}
	// long text and many items
	long := strings.Repeat("я", uispec.MaxText+1)
	if _, err := Unmarshal([]byte(wrap(`{"name":"a","kind":"Label","ui":{"text":"` + long + `"}}`))); err == nil {
		t.Fatal("long text accepted")
	}
	items, _ := json.Marshal(make([]string, uispec.MaxItems+1))
	if _, err := Unmarshal([]byte(wrap(`{"name":"a","kind":"ItemList","ui":{"items":` + string(items) + `}}`))); err == nil {
		t.Fatal("too many items accepted")
	}
	// many UI nodes
	var sp []string
	for i := 0; i < 900; i++ {
		sp = append(sp, fmt.Sprintf(`{"name":"s%d","kind":"Spacer"}`, i))
	}
	var boxes []string
	for i := 0; i < 25; i++ {
		boxes = append(boxes, fmt.Sprintf(`{"name":"v%d","kind":"VBox","children":[%s]}`, i, strings.Join(sp, ",")))
	}
	if _, err := Unmarshal([]byte(wrap(strings.Join(boxes, ",")))); err == nil {
		t.Fatal("22k UI nodes accepted")
	}
}

func TestThemeDocAPI(t *testing.T) {
	data := uispec.DefaultThemeJSON()
	if !IsThemeDoc(data) {
		t.Fatal("not recognized")
	}
	th, err := UnmarshalTheme(data)
	if err != nil {
		t.Fatal(err)
	}
	if out, err := MarshalTheme(th); err != nil || len(out) == 0 {
		t.Fatal(err)
	}
	if _, err := Unmarshal(data); err == nil {
		t.Fatal("a theme loaded as a scene")
	}
}

func FuzzUnmarshalUI(f *testing.F) {
	s := scene.New("F")
	cv := s.Add(nil, scene.KindCanvas, "UI")
	b := s.Add(cv, scene.KindButton, "b")
	b.UI.Text = "x"
	s.Add(cv, scene.KindItemList, "l")
	seed, _ := Marshal(s)
	f.Add(seed)
	f.Add([]byte(wrap(`{"name":"a","kind":"Grid","ui":{"columns":3,"h_sep":2,"anchors":[0,0,1,1]}}`)))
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
