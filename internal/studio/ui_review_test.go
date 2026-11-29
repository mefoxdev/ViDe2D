package studio

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mefoxdev/vide-formats/phys"
	"github.com/mefoxdev/vide-formats/project"
	"github.com/mefoxdev/vide-formats/projfs"
	"github.com/mefoxdev/vide-formats/scene"
	"github.com/vide2d/vide-studio/internal/uilayout"
	"github.com/mefoxdev/vide-formats/uispec"
)

// ---- data loss ----

func TestReopeningADirtyThemeKeepsTheEdits(t *testing.T) {
	s := newTestStudio(t)
	d := openTestTheme(t, s)
	name, err := d.addColor("#445566")
	if err != nil {
		t.Fatal(err)
	}
	rel := d.rel
	s.openTheme(rel) // double-click again, Assign again, drag again
	if !s.themeEd.dirty() || s.themeEd.th.Colors[name].RGBA.R != 0x44 {
		t.Fatal("re-opening the open theme threw the unsaved edits away")
	}
	// another theme is not opened over unsaved edits either
	other, _ := s.createTheme("other")
	s.openTheme(other)
	if s.themeEd.rel != rel || !s.themeEd.dirty() {
		t.Fatal("a dirty theme was replaced")
	}
	if err := s.saveThemeDoc(); err != nil {
		t.Fatal(err)
	}
	s.openTheme(other)
	if s.themeEd.rel != other {
		t.Fatal("a clean theme must give way")
	}
}

// ---- paths the saver rejects ----

func TestInspectorRefusesPathsTheLoaderRefuses(t *testing.T) {
	field := func(json string) uiField {
		for _, f := range uiFieldList {
			if f.JSON == json {
				return f
			}
		}
		t.Fatal(json)
		return uiField{}
	}
	d := uispec.Defaults(uispec.Button)
	cases := []struct {
		kind    scene.Kind
		json, v string
	}{
		{scene.KindButton, "icon", "x"},
		{scene.KindButton, "icon", "../x.png"},
		{scene.KindButton, "icon", "/abs.png"},
		{scene.KindImage, "texture", "x"},
		{scene.KindImage, "texture", "a/../../b.png"},
		{scene.KindButton, "theme", "foo.json"},
		{scene.KindButton, "theme", "../x"},
		{scene.KindButton, "theme", "game/objects/a.vide.json"},
		{scene.KindButton, "theme", "game/themes/a.txt"},
	}
	for _, c := range cases {
		props := uispec.Defaults(uispec.Kind(c.kind))
		if _, err := applyUIField(c.kind, &props, field(c.json), []string{c.v}); err == nil {
			t.Errorf("%s %s=%q accepted", c.kind, c.json, c.v)
		} else if err.Error() == "" {
			t.Errorf("no reason for %q", c.v)
		}
	}
	for _, ok := range []struct{ json, v string }{{"icon", "assets/a.png"}, {"icon", "assets/a.vimg"}, {"theme", "game/themes/a.vide.json"}, {"theme", ""}} {
		if _, err := applyUIField(scene.KindButton, &d, field(ok.json), []string{ok.v}); err != nil {
			t.Errorf("%s=%q: %v", ok.json, ok.v, err)
		}
	}
}

// Anything the inspector accepts must survive a save and a load.
func TestAcceptedPropsSurviveMarshalUnmarshal(t *testing.T) {
	candidates := []string{"", "x", "foo.json", "../x", "assets/a.png", "game/themes/a.vide.json", "1", "-1", "0", "0.5", "100000", "1e9", "NaN",
		"#fff", "#123456", "ff8800", "yes", "true", "false", "fill", "center", "left", "middle", "stretch", "clip", "stop", "all", "a b", "a.b", "Save\\tCtrl+S", `a\nb`, strings.Repeat("a", 300)}
	for _, k := range scene.UIKinds() {
		s := newTestStudio(t)
		n, err := s.addUINode(k)
		if err != nil {
			t.Fatalf("%s: %v", k, err)
		}
		for _, f := range uiFieldsFor(k) {
			if f.Kind == fkItems {
				continue
			}
			for _, c := range candidates {
				vals := []string{c}
				if f.N > 1 {
					vals = make([]string, f.N)
					for i := range vals {
						vals[i] = c
					}
				}
				if f.Kind == fkBool {
					vals = []string{"true"}
				}
				def := uispec.Defaults(uispec.Kind(k))
				np, err := applyUIField(k, &def, f, vals)
				if err != nil {
					continue
				}
				*n.UI = *np
				data, err := project.Marshal(s.scene)
				if err != nil {
					t.Errorf("%s.%s=%q accepted but cannot be saved: %v", k, f.JSON, c, err)
					continue
				}
				if _, err := project.Unmarshal(data); err != nil {
					t.Errorf("%s.%s=%q accepted but the saved file does not load: %v", k, f.JSON, c, err)
				}
			}
		}
	}
}

func TestRefusedEditIsLoggedAndMarkedOnItsField(t *testing.T) {
	s := newTestStudio(t)
	n, _ := s.addUINode(scene.KindButton)
	var icon uiField
	for _, f := range uiFieldsFor(scene.KindButton) {
		if f.JSON == "icon" {
			icon = f
		}
	}
	if s.uiApply(n, icon, []string{"nope"}) {
		t.Fatal("accepted")
	}
	if s.uiInsp.errNode != n.ID || s.uiInsp.errField != "icon" || s.uiInsp.err == "" {
		t.Fatalf("error not tied to the field: %+v", s.uiInsp)
	}
	if last := s.log[len(s.log)-1]; !strings.Contains(last, "icon") || !strings.Contains(last, "nope") {
		t.Fatalf("not in the console: %q", last)
	}
	if !s.uiApply(n, icon, []string{"assets/a.png"}) || s.uiInsp.err != "" {
		t.Fatal("a good edit must clear the error")
	}
}

// ---- pending text and item ids ----

func TestPendingFieldTextIsCommittedToItsOwnNode(t *testing.T) {
	s := newTestStudio(t)
	a, _ := s.addUINode(scene.KindLabel)
	b, _ := s.addUINode(scene.KindLabel) // the selection moves on to b
	s.commitUIField(fmt.Sprintf("ui%d.text.0", a.ID), "typed in a")
	if a.UI.Text != "typed in a" || b.UI.Text == "typed in a" {
		t.Fatalf("a=%q b=%q", a.UI.Text, b.UI.Text)
	}
	s.commitUIField(fmt.Sprintf("ui%d.offsets.2", a.ID), "40")
	if a.UI.Offsets[2] != 40 {
		t.Fatalf("array cell: %v", a.UI.Offsets)
	}
	s.commitUIField(fmt.Sprintf("ui%d.offsets.1", a.ID), "bad")
	if a.UI.Offsets[1] != 0 || s.uiInsp.err == "" {
		t.Fatal("a refused pending edit must be reported")
	}
	s.commitUIField("ui999999.text.0", "x") // a node that is gone
	s.commitUIField("ui1.text", "x")        // malformed
}

func TestItemRowsKeepTheirIDsWhenOthersAreRemoved(t *testing.T) {
	s := newTestStudio(t)
	n, _ := s.addUINode(scene.KindItemList)
	var f uiField
	for _, x := range uiFieldsFor(scene.KindItemList) {
		if x.JSON == "items" {
			f = x
		}
	}
	s.uiApply(n, f, []string{"a", "b", "c"})
	ids := append([]int(nil), s.itemIDsOf(n)...)
	if len(ids) != 3 || ids[0] == ids[1] {
		t.Fatalf("ids %v", ids)
	}
	// remove row 0 the way the editor does
	if s.uiApply(n, f, []string{"b", "c"}) {
		s.uiInsp.itemIDs[n.ID] = append([]int(nil), ids[1:]...)
	}
	after := s.itemIDsOf(n)
	if after[0] != ids[1] || after[1] != ids[2] {
		t.Fatalf("a focused later row changed id: %v -> %v", ids, after)
	}
	// text typed into the row whose id is ids[2] goes to "c", not to whatever is now at its old index
	s.commitUIField(fmt.Sprintf("ui%d.items.%d", n.ID, ids[2]), "C!")
	if strings.Join(n.UI.Items, ",") != "b,C!" {
		t.Fatalf("items %v", n.UI.Items)
	}
}

// ---- tabs in menu items ----

func TestMenuShortcutTabRoundTrip(t *testing.T) {
	if escapeLines("Save\tCtrl+S") != `Save\tCtrl+S` || unescapeLines(`Save\tCtrl+S`) != "Save\tCtrl+S" {
		t.Fatal("tab escape")
	}
	for _, s := range []string{"a\tb\nc\\d", `\t literal`, "", "plain"} {
		if unescapeLines(escapeLines(s)) != s {
			t.Errorf("round trip of %q", s)
		}
	}
	d := uispec.Defaults(uispec.Menu)
	var f uiField
	for _, x := range uiFieldsFor(scene.KindMenu) {
		if x.JSON == "items" {
			f = x
		}
	}
	np, err := applyUIField(scene.KindMenu, &d, f, []string{"Save\tCtrl+S", "-"})
	if err != nil || np.Items[0] != "Save\tCtrl+S" {
		t.Fatalf("%v %v", err, np)
	}
	if it := uilayout.ParseMenuItem(np.Items[0]); it.Title != "Save" || it.Sub != "Ctrl+S" {
		t.Fatalf("the menu does not read it as a shortcut: %+v", it)
	}
	if strings.Contains(escapeLines(np.Items[0]), "\t") || !strings.Contains(itemsHint(scene.KindMenu), `\t`) {
		t.Fatal("the editor must show the escape, and the hint must mention it")
	}
}

// ---- preview staleness and input ----

func TestTextureChangeRebuildsThePreview(t *testing.T) {
	s, n := previewScene(t)
	p := &s.uiPrev
	s.sel = n["Box"]
	s.ensureUIPreview()
	first := p.rt
	s.ensureUIPreview()
	if p.rt != first {
		t.Fatal("rebuilt for nothing")
	}
	s.texChanged() // what saving a .vimg and refreshing the project do
	s.ensureUIPreview()
	if p.rt == first {
		t.Fatal("a changed image did not rebuild the preview")
	}
	first = p.rt
	if err := s.saveThemeDoc(); err == nil { // no theme open: nothing to save, no rebuild
		t.Fatal("expected an error")
	}
	s.refreshProject()
	s.ensureUIPreview()
	if p.rt == first {
		t.Fatal("refreshing the project must rebuild")
	}
}

func TestPlayInputIgnoresModalsAndForeignPresses(t *testing.T) {
	p := &uiPreview{}
	in := p.playInput(true, true, true, 10, 20, 1)
	if in.MouseDown || in.MouseX != 10 {
		t.Fatal("a press that did not begin inside must not drag in")
	}
	p.pressInside = true
	if in := p.playInput(true, true, true, 10, 20, 1); !in.MouseDown {
		t.Fatal("a press inside")
	}
	if in := p.playInput(false, true, true, 10, 20, 1); in.MouseDown || in.MouseX >= 0 {
		t.Fatal("a modal is open: the pointer must be parked outside")
	}
	if in := p.playInput(true, false, true, 10, 20, 1); in.MouseX >= 0 || in.MouseDown {
		t.Fatal("pointer outside the preview")
	}
}

func TestTabModifiers(t *testing.T) {
	if !plainTab(false, false, false) || plainTab(true, false, false) || plainTab(false, true, false) || plainTab(false, false, true) {
		t.Fatal("plainTab")
	}
}

func TestHasUIIsCachedByVersion(t *testing.T) {
	s := newTestStudio(t)
	if s.hasUI() {
		t.Fatal("no UI yet")
	}
	s.scene.Add(nil, scene.KindCanvas, "UI") // no version bump: the cached answer stands
	if s.hasUI() {
		t.Fatal("not cached")
	}
	s.touchShapes()
	if !s.hasUI() {
		t.Fatal("version bump must refresh")
	}
	s.scene = scene.New("Other")
	if s.hasUI() {
		t.Fatal("another document")
	}
}

// ---- clips ----

func TestClippedChildrenAreNotPickable(t *testing.T) {
	s := newTestStudio(t)
	canvas, _ := s.addUINode(scene.KindCanvas)
	sc, _ := s.addNewChild(canvas, 0, scene.KindScroll, "Scroll", nil)
	sc.UI.Anchors = [4]float64{0, 0, 0, 0}
	sc.UI.MinW, sc.UI.MinH = 200, 60
	box, _ := s.addNewChild(sc, 0, scene.KindVBox, "Box", nil)
	var last *scene.Node
	for i := 0; i < 10; i++ {
		last, _ = s.addNewChild(box, i, scene.KindButton, fmt.Sprint("B", i), nil)
	}
	p := &s.uiPrev
	s.sel = last
	s.ensureUIPreview()
	un := p.toUI[last]
	if un.R.Empty() {
		t.Fatal("the last button has no rectangle")
	}
	cx, cy := float64(un.R.X0+un.R.X1)/2, float64(un.R.Y0+un.R.Y1)/2
	if cy < 70 {
		t.Fatalf("the button is not below the scroll window (y=%v)", cy)
	}
	if got := p.pickUI(cx, cy, false); got == last {
		t.Fatal("a child cut off by the Scroll was picked")
	}
	if r := visibleR(un); !r.Empty() {
		t.Fatalf("the outline of a cut-off child must be empty: %+v", r)
	}
	if _, ok := p.uiRect(last); ok {
		t.Fatal("outline of a clipped node")
	}
}

// ---- atomic add ----

func TestAddUINodeLeavesNoOrphanCanvas(t *testing.T) {
	s := newTestStudio(t)
	// root + groups + their children = maxDocNodes-1: a Canvas fits, the Label does not
	total := 1
	for total < maxDocNodes-1 {
		g := s.scene.Add(nil, scene.KindNode, fmt.Sprint("g", total))
		total++
		for i := 0; i < 99 && total < maxDocNodes-1; i++ {
			s.scene.Add(g, scene.KindNode, fmt.Sprint("n", i))
			total++
		}
	}
	before := len(s.scene.Root.Children)
	if _, err := s.addUINode(scene.KindLabel); err == nil {
		t.Fatal("expected the node limit to refuse the Label")
	}
	if len(s.scene.Root.Children) != before {
		t.Fatalf("an empty Canvas was left behind (%d children, was %d)", len(s.scene.Root.Children), before)
	}
	if s.sel != nil && !s.inTree(s.sel) {
		t.Fatal("selection dangles")
	}
}

// ---- themes ----

func TestThemeDirtyIsCachedAndExact(t *testing.T) {
	s := newTestStudio(t)
	d := openTestTheme(t, s)
	if d.dirty() {
		t.Fatal("clean")
	}
	d.addColor("#111111")
	if !d.dirty() || !d.dirty() {
		t.Fatal("dirty")
	}
	if err := s.saveThemeDoc(); err != nil || d.dirty() {
		t.Fatalf("save must clear the cache: %v", err)
	}
}

func TestThemeSaveDoesNotRecreateADeletedFileSilently(t *testing.T) {
	s := newTestStudio(t)
	d := openTestTheme(t, s)
	d.addColor("#222222")
	os.Remove(filepath.Join(s.proj.dir, d.rel))
	err := s.saveThemeDoc()
	if err == nil || !strings.Contains(err.Error(), "deleted") {
		t.Fatalf("silently re-created: %v", err)
	}
	if _, e := os.Stat(filepath.Join(s.proj.dir, d.rel)); e == nil {
		t.Fatal("file re-created without asking")
	}
	if err := s.saveThemeDoc(); err != nil { // the second Save is the confirmation
		t.Fatal(err)
	}
	if _, e := os.Stat(filepath.Join(s.proj.dir, d.rel)); e != nil {
		t.Fatal("confirmed save did not write")
	}
}

func TestCreateThemeNeverOverwrites(t *testing.T) {
	s := newTestStudio(t)
	rel, err := s.createTheme("keep")
	if err != nil {
		t.Fatal(err)
	}
	abs := filepath.Join(s.proj.dir, rel)
	os.WriteFile(abs, []byte("precious"), 0o644)
	if _, err := s.createTheme("keep"); err == nil {
		t.Fatal("overwrote")
	}
	if b, _ := os.ReadFile(abs); string(b) != "precious" {
		t.Fatal("the file was changed")
	}
}

func TestThemeFileDeleteAndRenameCheckUsers(t *testing.T) {
	s := newTestStudio(t)
	rel, _ := s.createTheme("used")
	s.scene.Theme = rel
	canvas, _ := s.addUINode(scene.KindCanvas)
	btn, _ := s.addUINode(scene.KindButton)
	btn.UI.Theme = rel
	_ = canvas
	if err := s.deleteThemeFile(rel); err == nil || !strings.Contains(err.Error(), "used by") || !strings.Contains(err.Error(), btn.Name) {
		t.Fatalf("delete of a used theme: %v", err)
	}
	if _, err := s.renameThemeFile(rel, "elsewhere"); err == nil {
		t.Fatal("rename of a used theme")
	}
	if _, e := os.Stat(filepath.Join(s.proj.dir, rel)); e != nil {
		t.Fatal("the file went away")
	}
	s.scene.Theme, btn.UI.Theme = "", ""
	to, err := s.renameThemeFile(rel, "fresh name")
	if err != nil || to != "game/themes/fresh_name.vide.json" {
		t.Fatalf("rename: %q %v", to, err)
	}
	if other, _ := s.createTheme("other"); true {
		if _, err := s.renameThemeFile(other, "fresh name"); err == nil {
			t.Fatal("renamed onto an existing theme")
		}
	}
	if err := s.deleteThemeFile(to); err != nil {
		t.Fatal(err)
	}
	if _, e := os.Stat(filepath.Join(s.proj.dir, to)); e == nil {
		t.Fatal("not deleted")
	}
	if len(projfs.Files(s.proj.top, projfs.KindTheme)) != 1 {
		t.Fatal("the project list was not refreshed")
	}
	if err := s.deleteThemeFile("scenes/x.vide.json"); err == nil {
		t.Fatal("deleting something that is not a theme")
	}
}

func TestVariantStylesInUseCannotBeRenamedOrDeleted(t *testing.T) {
	s := newTestStudio(t)
	d := openTestTheme(t, s)
	s.scene.Theme = d.rel
	if err := d.addStyle("Button.warm"); err != nil {
		t.Fatal(err)
	}
	s.addUINode(scene.KindCanvas)
	btn, _ := s.addUINode(scene.KindButton)
	btn.UI.Variant = "warm"
	if err := s.deleteStyleChecked("Button.warm"); err == nil || !strings.Contains(err.Error(), btn.Name) {
		t.Fatalf("delete: %v", err)
	}
	if err := s.renameStyleChecked("Button.warm", "Button.hot"); err == nil {
		t.Fatal("rename")
	}
	if d.th.Styles["Button.warm"] == nil {
		t.Fatal("the style went away")
	}
	btn.UI.Variant = ""
	if err := s.renameStyleChecked("Button.warm", "Button.hot"); err != nil {
		t.Fatal(err)
	}
	if err := s.deleteStyleChecked("Button.hot"); err != nil {
		t.Fatal(err)
	}
	// a lot of users: the list is cut
	for i := 0; i < 8; i++ {
		b, _ := s.addNewChild(btn.Parent, 0, scene.KindButton, "u", nil)
		b.UI.Variant = "x"
	}
	d.addStyle("Button.x")
	if err := s.deleteStyleChecked("Button.x"); err == nil || !strings.Contains(err.Error(), "and 3 more") {
		t.Fatalf("cut list: %v", err)
	}
}

func TestFontSizeGarbageIsRefused(t *testing.T) {
	f := uispec.FontDef{Size: 12}
	for _, bad := range []string{"", "abc", "x", "x0", "x99", "12px"} {
		if _, err := parseFontSize(f, bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if g, err := parseFontSize(f, " 18 "); err != nil || g.Size != 18 || g.Scale != 0 {
		t.Fatal("size")
	}
	if g, err := parseFontSize(f, "x3"); err != nil || g.Scale != 3 || g.Size != 0 {
		t.Fatal("scale")
	}
}

var _ = phys.MaxColliders
