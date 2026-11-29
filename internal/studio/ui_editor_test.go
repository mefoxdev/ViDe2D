package studio

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/mefoxdev/vide-formats/project"
	"github.com/mefoxdev/vide-formats/scene"
	"github.com/mefoxdev/vide-formats/uispec"
)

// ---- the add menu ----

func TestEveryUIKindIsInAGroupOnce(t *testing.T) {
	seen := map[scene.Kind]int{}
	for _, g := range uiGroups {
		for _, k := range g.Kinds {
			seen[k]++
		}
	}
	seen[scene.KindCanvas]++ // the root group
	for _, k := range scene.UIKinds() {
		if seen[k] != 1 {
			t.Errorf("%s is in %d menu groups", k, seen[k])
		}
		if _, _, ok := uiIcon(k); !ok {
			t.Errorf("%s has no icon", k)
		}
	}
	if len(seen) != len(scene.UIKinds()) {
		t.Errorf("menu lists %d kinds, the format has %d", len(seen), len(scene.UIKinds()))
	}
}

func TestAddUINodeEveryKindFromTheRoot(t *testing.T) {
	for _, k := range scene.UIKinds() {
		s := newTestStudio(t)
		n, err := s.addUINode(k)
		if err != nil {
			t.Errorf("%s: %v", k, err)
			continue
		}
		if n.Kind != k || n.UI == nil || s.sel != n {
			t.Errorf("%s: wrong node %+v", k, n)
		}
		if k != scene.KindCanvas {
			if n.Parent == nil || (n.Parent.Kind != scene.KindCanvas && uispec.Kind(k).Floating()) {
				t.Errorf("%s: parent %v", k, n.Parent)
			}
			if p := n.Parent; p.Kind != scene.KindCanvas && n.Parent.Parent == nil {
				t.Errorf("%s: no Canvas was made", k)
			}
		}
		if err := s.docProblem(); err != nil {
			t.Errorf("%s: the document is invalid: %v", k, err)
		}
	}
}

func TestAddUINodePlacementRules(t *testing.T) {
	s := newTestStudio(t)
	canvas, _ := s.addUINode(scene.KindCanvas)
	vbox, _ := s.addUINode(scene.KindVBox)
	btn, _ := s.addUINode(scene.KindButton)
	if btn.Parent != vbox {
		t.Fatal("a button goes into the selected VBox")
	}
	// a Label cannot go into the Button (a leaf): it goes to the Button's parent
	lbl, err := s.addUINode(scene.KindLabel)
	if err != nil || lbl.Parent != vbox {
		t.Fatalf("label next to the button: %v %v", err, lbl)
	}
	// a Popup under a VBox goes to the Canvas
	s.sel = vbox
	for _, k := range []scene.Kind{scene.KindPopup, scene.KindDialog, scene.KindMenu} {
		p, err := s.addUINode(k)
		if err != nil || p.Parent != canvas {
			t.Fatalf("%s: %v", k, err)
		}
		s.sel = vbox
	}
	// a full Margin gives way to its parent
	m, _ := s.addUINode(scene.KindMargin)
	in, _ := s.addUINode(scene.KindLabel)
	if in.Parent != m {
		t.Fatal("first child into the margin")
	}
	s.sel = m
	second, err := s.addUINode(scene.KindLabel)
	if err != nil || second.Parent != m.Parent {
		t.Fatalf("second child must go next to the margin: %v", err)
	}
	// a Canvas goes under a plain Node, never into the UI
	s.sel = vbox
	c2, err := s.addUINode(scene.KindCanvas)
	if err != nil || c2.Parent != s.scene.Root {
		t.Fatalf("second canvas: %v %v", err, c2)
	}
	// the selection is a plain sprite: UI goes to the first Canvas
	sp := s.scene.Add(nil, scene.KindSprite, "Spr")
	s.sel = sp
	lb, err := s.addUINode(scene.KindLabel)
	if err != nil || lb.Parent.Kind != scene.KindCanvas {
		t.Fatalf("label from a sprite: %v", err)
	}
	if err := s.docProblem(); err != nil {
		t.Fatal(err)
	}
}

func TestAddUINodeInMapsAndDepth(t *testing.T) {
	s, _, _ := optimizedMap(t)
	if _, err := s.addUINode(scene.KindLabel); err == nil {
		t.Fatal("UI in an optimized map accepted")
	}
	s2 := newTestStudio(t)
	canvas, _ := s2.addUINode(scene.KindCanvas)
	p := canvas
	for i := 0; i < uispec.MaxDepth; i++ {
		var err error
		if p, err = s2.addNewChild(p, 0, scene.KindPanel, "p", nil); err != nil {
			t.Fatalf("level %d: %v", i, err)
		}
	}
	s2.sel = p // the deepest allowed level: no more nesting; the node goes up
	n, err := s2.addUINode(scene.KindLabel)
	if err == nil && n.Parent == p {
		t.Fatal("UI nested deeper than the limit")
	}
}

// ---- version selection ----

func TestSaveWritesLowestVersionForUIKinds(t *testing.T) {
	for _, k := range []scene.Kind{scene.KindButton, scene.KindPanel, scene.KindDialog, scene.KindTabContainer} {
		s := newTestStudio(t)
		if _, err := s.addUINode(k); err != nil {
			t.Fatal(k, err)
		}
		s.save()
		data, err := readTestDoc(s)
		if err != nil {
			t.Fatalf("%s: %v", k, err)
		}
		want := uispec.MinVersion(uispec.Kind(k))
		if got := project.FileVersion(data); got != want {
			t.Errorf("%s: saved as v%d, want v%d", k, got, want)
		}
		if _, err := project.Unmarshal(data); err != nil {
			t.Errorf("%s: saved file does not load: %v", k, err)
		}
	}
}

// ---- inspector fields ----

func TestFieldTableMatchesApplicable(t *testing.T) {
	// every JSON field of the format is in the table once
	inTable := map[string]int{}
	for _, f := range uiFieldList {
		inTable[f.JSON]++
		if f.get == nil || f.set == nil || f.Label == "" {
			t.Errorf("%s: incomplete", f.JSON)
		}
	}
	rt := reflect.TypeOf(uispec.JSON{})
	for i := 0; i < rt.NumField(); i++ {
		name := strings.Split(rt.Field(i).Tag.Get("json"), ",")[0]
		if inTable[name] != 1 {
			t.Errorf("JSON field %q is in the table %d times", name, inTable[name])
		}
	}
	for _, k := range scene.UIKinds() {
		fields := uiFieldsFor(k)
		got := map[string]bool{}
		for _, f := range fields {
			got[f.JSON] = true
			if !uispec.Applicable(uispec.Kind(k), f.JSON) {
				t.Errorf("%s: offers %s, which the format rejects", k, f.JSON)
			}
		}
		for i := 0; i < rt.NumField(); i++ {
			name := strings.Split(rt.Field(i).Tag.Get("json"), ",")[0]
			if uispec.Applicable(uispec.Kind(k), name) && !got[name] {
				t.Errorf("%s: field %s is missing", k, name)
			}
		}
		for _, must := range []string{"anchors", "offsets", "min_size", "visible", "mouse", "focus", "variant", "tooltip"} {
			if !got[must] {
				t.Errorf("%s lacks %s", k, must)
			}
		}
	}
}

func TestEditingAFieldWithItsOwnValueKeepsPropsValid(t *testing.T) {
	for _, k := range scene.UIKinds() {
		d := uispec.Defaults(uispec.Kind(k))
		if err := validateUIProps(k, &d); err != nil {
			t.Errorf("%s: defaults invalid: %v", k, err)
			continue
		}
		for _, f := range uiFieldsFor(k) {
			np, err := applyUIField(k, &d, f, f.get(&d))
			if err != nil {
				t.Errorf("%s.%s: re-applying its own value fails: %v", k, f.JSON, err)
				continue
			}
			if !reflect.DeepEqual(*np, d) {
				t.Errorf("%s.%s: re-applying its own value changed the props", k, f.JSON)
			}
		}
	}
}

func TestFieldValidationAndParsing(t *testing.T) {
	d := uispec.Defaults(uispec.TextInput)
	field := func(json string) uiField {
		for _, f := range uiFieldList {
			if f.JSON == json {
				return f
			}
		}
		t.Fatal("no field", json)
		return uiField{}
	}
	bad := []struct {
		json string
		v    []string
	}{
		{"max_len", []string{"-5"}},
		{"max_len", []string{"x"}},
		{"max_len", []string{"99999999"}},
		{"font_size", []string{"1"}},
		{"font_size", []string{"abc"}},
		{"color", []string{"#12"}},
		{"align", []string{"diagonal"}},
		{"mouse", []string{"maybe"}},
		{"offsets", []string{"0", "0", "x", "0"}},
		{"offsets", []string{"0", "0", "1e9", "0"}},
		{"anchors", []string{"0", "0", "2", "0"}},
		{"anchors", []string{"1", "0", "0", "0"}}, // right before left
		{"tooltip", []string{strings.Repeat("x", 600)}},
	}
	for _, c := range bad {
		if _, err := applyUIField(scene.KindTextInput, &d, field(c.json), c.v); err == nil {
			t.Errorf("%s %v accepted", c.json, c.v)
		}
	}
	// accepted forms
	np, err := applyUIField(scene.KindTextInput, &d, field("color"), []string{"ff8800"})
	if err != nil || np.Color == nil || np.Color.R != 0xff || np.Color.G != 0x88 {
		t.Fatalf("color without #: %v %+v", err, np)
	}
	if np, err = applyUIField(scene.KindTextInput, &d, field("text"), []string{`a\nb\\c`}); err != nil || np.Text != "a\nb\\c" {
		t.Fatalf("escapes: %v %q", err, np.Text)
	}
	if np, err = applyUIField(scene.KindTextInput, &d, field("visible"), []string{"false"}); err != nil || !np.Hidden {
		t.Fatal("visible=false must hide")
	}
	if np, err = applyUIField(scene.KindTextInput, &d, field("color"), []string{""}); err != nil || np.Color != nil {
		t.Fatal("empty color must clear")
	}
	if c, err := parseColorText("#11223344"); err != nil || c.A != 0x44 {
		t.Fatal("alpha")
	}
	if unescapeLines(escapeLines("a\nb\\n")) != "a\nb\\n" {
		t.Fatal("escape round trip")
	}
}

func TestItemsFieldAndLimits(t *testing.T) {
	d := uispec.Defaults(uispec.Menu)
	var f uiField
	for _, x := range uiFieldsFor(scene.KindMenu) {
		if x.JSON == "items" {
			f = x
		}
	}
	np, err := applyUIField(scene.KindMenu, &d, f, []string{"Open\tCtrl+O", "-", "[x] Grid"})
	if err != nil || len(np.Items) != 3 || len(d.Items) != 0 {
		t.Fatalf("items: %v %v", err, np)
	}
	many := make([]string, uispec.MaxItems+1)
	if _, err := applyUIField(scene.KindMenu, &d, f, many); err == nil {
		t.Fatal("too many items accepted")
	}
}

// ---- anchor presets ----

func TestAnchorPresets(t *testing.T) {
	seen := map[string]bool{}
	for _, a := range anchorPresets {
		if seen[a.Name] {
			t.Errorf("duplicate preset %s", a.Name)
		}
		seen[a.Name] = true
		p := uispec.Defaults(uispec.Button)
		if !applyAnchorPreset(&p, a.Name) {
			t.Fatal(a.Name)
		}
		if err := validateUIProps(scene.KindButton, &p); err != nil {
			t.Errorf("%s: %v", a.Name, err)
		}
		if anchorPresetOf(&p) != a.Name {
			t.Errorf("%s not recognized", a.Name)
		}
		for i := 0; i < 4; i++ {
			if a.Anchors[i] < 0 || a.Anchors[i] > 1 {
				t.Errorf("%s: anchor out of range", a.Name)
			}
		}
		if a.Anchors[2] < a.Anchors[0] || a.Anchors[3] < a.Anchors[1] {
			t.Errorf("%s: right/bottom before left/top", a.Name)
		}
	}
	p := uispec.Defaults(uispec.Button)
	applyAnchorPreset(&p, "Full rect")
	if p.Anchors != [4]float64{0, 0, 1, 1} || p.Offsets != [4]float64{} {
		t.Fatalf("full rect %+v", p)
	}
	p.Offsets[0] = 5
	if anchorPresetOf(&p) != "" {
		t.Fatal("custom offsets are not a preset")
	}
	if applyAnchorPreset(&p, "nope") {
		t.Fatal("unknown preset")
	}
}

func readTestDoc(s *Studio) ([]byte, error) { return os.ReadFile(s.path) }
