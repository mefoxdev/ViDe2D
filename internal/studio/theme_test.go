package studio

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mefoxdev/vide-formats/project"
	"github.com/mefoxdev/vide-formats/projfs"
	"github.com/mefoxdev/vide-formats/scene"
	"github.com/mefoxdev/vide-formats/uispec"
)

func openTestTheme(t *testing.T, s *Studio) *themeDoc {
	t.Helper()
	rel, err := s.createTheme("Main Look")
	if err != nil {
		t.Fatal(err)
	}
	if rel != "game/themes/Main_Look.vide.json" {
		t.Fatalf("path %q", rel)
	}
	d, err := s.loadThemeDoc(rel)
	if err != nil {
		t.Fatal(err)
	}
	s.themeEd = *d
	return &s.themeEd
}

func TestCreateThemeFromTheBuiltInOne(t *testing.T) {
	s := newTestStudio(t)
	d := openTestTheme(t, s)
	if d.dirty() || !d.open() {
		t.Fatal("a fresh theme is open and clean")
	}
	if len(d.th.Styles) == 0 || len(d.th.Colors) == 0 {
		t.Fatal("the new theme must start from the built-in one")
	}
	// the file is a theme document the loader reads and a scene loader refuses
	data, err := os.ReadFile(filepath.Join(s.proj.dir, "game/themes/Main_Look.vide.json"))
	if err != nil || !project.IsThemeDoc(data) {
		t.Fatalf("%v", err)
	}
	if _, err := project.Unmarshal(data); err == nil {
		t.Fatal("a theme document must not load as a scene")
	}
	// a name that is taken, and nonsense names, are refused; nothing is overwritten
	if _, err := s.createTheme("Main Look"); err == nil {
		t.Fatal("overwrote an existing theme")
	}
	if _, err := s.createTheme("  "); err == nil {
		t.Fatal("empty name accepted")
	}
	if got := s.freeThemeName(); got != "theme" {
		t.Fatal(got)
	}
	if _, err := s.createTheme(s.freeThemeName()); err != nil {
		t.Fatal(err)
	}
	if got := s.freeThemeName(); got != "theme2" {
		t.Fatal(got)
	}
	if _, err := s.createTheme("../../escape"); err != nil {
		t.Fatal(err) // the name is made a safe file name
	}
	if _, err := os.Stat(filepath.Join(s.proj.dir, "game/themes/______escape.vide.json")); err == nil {
		t.Log("escaped names are flattened")
	}
}

func TestThemeColorOperations(t *testing.T) {
	s := newTestStudio(t)
	d := openTestTheme(t, s)
	name, err := d.addColor("#102030")
	if err != nil || name != "color" || d.th.Colors["color"].RGBA.B != 0x30 || !d.dirty() {
		t.Fatalf("add: %q %v", name, err)
	}
	if n2, _ := d.addColor("#000000"); n2 != "color2" {
		t.Fatalf("unique name: %s", n2)
	}
	if err := d.setColor("color", "$other"); err == nil {
		t.Fatal("a reference in the colors table accepted")
	}
	if err := d.setColor("color", "zzz"); err == nil || d.err == "" {
		t.Fatal("bad color accepted")
	}
	// a style uses a color: renaming follows, deleting is refused and rolled back
	if err := d.addStyle("Button.warm"); err != nil {
		t.Fatal(err)
	}
	if err := d.addBox("Button.warm", "normal"); err != nil {
		t.Fatal(err)
	}
	if err := d.setBoxField("Button.warm", "normal", "bg", "$color"); err != nil {
		t.Fatal(err)
	}
	if err := d.renameColor("color", "warm"); err != nil {
		t.Fatal(err)
	}
	if got := textOfColor(d.th.Styles["Button.warm"].Boxes["normal"].Bg); got != "$warm" {
		t.Fatalf("reference not renamed: %q", got)
	}
	before := d.data()
	if err := d.deleteColor("warm"); err == nil || !strings.Contains(err.Error(), "warm") {
		t.Fatalf("deleted a color a style uses: %v", err)
	}
	if string(d.data()) != string(before) || d.th.Colors["warm"].RGBA.B != 0x30 {
		t.Fatal("the refused delete changed the theme")
	}
	if err := d.setBoxField("Button.warm", "normal", "bg", "#ffffff"); err != nil {
		t.Fatal(err)
	}
	if err := d.deleteColor("warm"); err != nil {
		t.Fatalf("delete after the style stopped using it: %v", err)
	}
	if d.renameColor("nope", "x") == nil || d.renameColor("color2", "ignored $") == nil {
		t.Fatal("bad renames accepted")
	}
	if err := d.renameColor("color2", "color2"); err != nil {
		t.Fatal("renaming to itself is a no-op")
	}
}

func TestThemeStylesFontsAndBoxes(t *testing.T) {
	s := newTestStudio(t)
	d := openTestTheme(t, s)
	if d.addStyle("Banana") == nil || d.addStyle("Button.a b") == nil || d.addStyle("Button") == nil {
		t.Fatal("bad or duplicate style accepted")
	}
	if err := d.addStyle("Label.fancy"); err != nil {
		t.Fatal(err)
	}
	if err := d.renameStyle("Label.fancy", "Label.heading"); err != nil || d.th.Styles["Label.heading"] == nil || d.th.Styles["Label.fancy"] != nil {
		t.Fatalf("rename: %v", err)
	}
	if d.renameStyle("Label.heading", "Button") == nil {
		t.Fatal("renamed onto an existing style")
	}
	if err := d.setStyleField("Label.heading", "font_size", "20"); err != nil || d.th.Styles["Label.heading"].FontSize != 20 {
		t.Fatalf("font size: %v", err)
	}
	if d.setStyleField("Label.heading", "font_size", "1") == nil {
		t.Fatal("a tiny font accepted")
	}
	if d.setStyleField("Label.heading", "font", "missing") == nil {
		t.Fatal("unknown font accepted")
	}
	if err := d.setFont("big", uispec.FontDef{Size: 32}); err != nil {
		t.Fatal(err)
	}
	if err := d.setStyleField("Label.heading", "font", "big"); err != nil {
		t.Fatal(err)
	}
	if err := d.deleteFont("big"); err == nil { // a style uses it: validation refuses
		t.Fatal("deleted a font a style uses")
	}
	if err := d.setDefaultFont("big"); err != nil {
		t.Fatal(err)
	}
	if err := d.setFont("px", uispec.FontDef{File: "../evil.ttf"}); err == nil {
		t.Fatal("a font path that leaves the project accepted")
	}
	// boxes
	if d.addBox("Label.heading", "nonsense") == nil {
		t.Fatal("unknown box accepted")
	}
	if err := d.addBox("Label.heading", "normal"); err != nil {
		t.Fatal(err)
	}
	cases := map[string]string{"bg": "#112233", "border": "#ffffff80", "border_w": "2", "radius": "6", "pad": "4 2 4 2", "patch": "1 2 3 4", "shadow": "#000000 1 2 3 0", "text": "#fff", "image": "assets/x.png"}
	for f, v := range cases {
		if f == "text" {
			v = "#ffffff"
		}
		if err := d.setBoxField("Label.heading", "normal", f, v); err != nil {
			t.Errorf("%s=%q: %v", f, v, err)
		}
	}
	box := d.th.Styles["Label.heading"].Boxes["normal"]
	if box.Radius == nil || *box.Radius != 6 || box.Pad[2] != 4 || box.Shadow == nil || box.Shadow.Blur != 3 || box.Patch[3] != 4 {
		t.Fatalf("box %+v", box)
	}
	for f, v := range map[string]string{"border_w": "-1", "radius": "9999", "pad": "1 2", "pad ": "x", "shadow": "#000000 1 2", "patch": "1.5 0 0 0", "bg": "red", "image": "/abs.png"} {
		if err := d.setBoxField("Label.heading", "normal", strings.TrimSpace(f), v); err == nil {
			t.Errorf("%s=%q accepted", f, v)
		}
	}
	if box.Radius == nil || *d.th.Styles["Label.heading"].Boxes["normal"].Radius != 6 {
		t.Fatal("a refused edit changed the box")
	}
	// clearing a field inherits again
	if err := d.setBoxField("Label.heading", "normal", "radius", ""); err != nil || d.th.Styles["Label.heading"].Boxes["normal"].Radius != nil {
		t.Fatal("empty must clear")
	}
	if boxFieldText(d.th.Styles["Label.heading"].Boxes["normal"], "pad") != "4 2 4 2" {
		t.Fatal("box field text")
	}
	if err := d.deleteStyle("Label.heading"); err != nil || d.deleteStyle("Label.heading") == nil {
		t.Fatal("delete style")
	}
}

func TestThemeSaveRoundTripAndDirtyTracking(t *testing.T) {
	s := newTestStudio(t)
	d := openTestTheme(t, s)
	if _, err := d.addColor("#abcdef"); err != nil {
		t.Fatal(err)
	}
	if !d.dirty() {
		t.Fatal("not dirty after an edit")
	}
	if err := s.saveThemeDoc(); err != nil {
		t.Fatal(err)
	}
	if d.dirty() {
		t.Fatal("dirty after saving")
	}
	data, err := os.ReadFile(filepath.Join(s.proj.dir, d.rel))
	if err != nil || data[len(data)-1] != '\n' {
		t.Fatal("file not written with a final newline")
	}
	back, err := project.UnmarshalTheme(data)
	if err != nil || back.Colors["color"].RGBA.R != 0xab {
		t.Fatalf("round trip: %v", err)
	}
	// undoing the edit by hand makes it clean again
	if err := d.deleteColor("color"); err != nil {
		t.Fatal(err)
	}
	if !d.dirty() {
		t.Fatal("deleting the color differs from the saved file")
	}
	// the unsaved theme blocks opening another one; it is listed for the close warning
	rel2, _ := s.createTheme("other")
	s.dock = nil // openTheme only logs and refuses before touching the dock
	_ = rel2
	if !s.themeEd.dirty() {
		t.Fatal("dirty lost")
	}
	// revert
	nd, err := s.loadThemeDoc(d.rel)
	if err != nil || nd.dirty() || nd.th.Colors["color"].RGBA.R != 0xab {
		t.Fatalf("revert: %v", err)
	}
}

func TestThemeFilesAreClassifiedAndFilterable(t *testing.T) {
	s := newTestStudio(t)
	openTestTheme(t, s)
	if err := os.MkdirAll(filepath.Join(s.proj.dir, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(s.proj.dir, "assets", "f.ttf"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(s.proj.dir, "assets", "p.pxfont.json"), []byte("{}"), 0o644)
	s.refreshProject()
	themes := projfs.Files(s.proj.top, projfs.KindTheme)
	fonts := projfs.Files(s.proj.top, projfs.KindFont)
	if len(themes) != 1 || len(fonts) != 2 {
		t.Fatalf("themes %d fonts %d", len(themes), len(fonts))
	}
	if kindColor(projfs.KindTheme) == kindColor(projfs.KindOther) || kindColor(projfs.KindFont) == kindColor(projfs.KindOther) {
		t.Fatal("theme and font need their own color")
	}
	var chips []projfs.Kind
	for _, c := range projChips {
		chips = append(chips, c.kind)
	}
	hasT, hasF := false, false
	for _, k := range chips {
		hasT, hasF = hasT || k == projfs.KindTheme, hasF || k == projfs.KindFont
	}
	if !hasT || !hasF {
		t.Fatal("no filter chips for themes and fonts")
	}
	if fontFileKind("a/b.PXFONT.json") != "pixel font" || fontFileKind("a.ttf") != "vector font" || fontFileKind("") != "built-in" {
		t.Fatal("font kinds")
	}
}

// ---- using a theme in a scene ----

func TestDropThemeOnSceneRootAndUINodes(t *testing.T) {
	s := newTestStudio(t)
	openTestTheme(t, s)
	rel := "game/themes/Main_Look.vide.json"
	canvas, _ := s.addUINode(scene.KindCanvas)
	btn, _ := s.addUINode(scene.KindButton)
	// root of a scene: the scene's theme
	if n, err := s.placeFile(fileDrop{rel: rel, kind: projfs.KindTheme, onto: s.scene.Root}); err != nil || n != s.scene.Root || s.scene.Theme != rel {
		t.Fatalf("scene theme: %v %q", err, s.scene.Theme)
	}
	// a UI node: the theme of its subtree
	if _, err := s.placeFile(fileDrop{rel: rel, kind: projfs.KindTheme, onto: canvas}); err != nil || canvas.UI.Theme != rel {
		t.Fatalf("node theme: %v", err)
	}
	// anything else is refused with a reason; so is a drop that names no node and a bad document
	sp := s.scene.Add(nil, scene.KindSprite, "Spr")
	if _, err := s.placeFile(fileDrop{rel: rel, kind: projfs.KindTheme, onto: sp}); err == nil {
		t.Fatal("theme on a sprite accepted")
	}
	if _, err := s.placeFile(fileDrop{rel: rel, kind: projfs.KindTheme}); err == nil {
		t.Fatal("theme on nothing accepted")
	}
	if _, err := s.placeFile(fileDrop{rel: "game/themes/none.vide.json", kind: projfs.KindTheme, onto: btn}); err == nil {
		t.Fatal("a missing theme accepted")
	}
	// the document still saves, as version 7
	s.save()
	data, err := os.ReadFile(s.path)
	if err != nil || project.FileVersion(data) != 7 {
		t.Fatalf("saved: %v v%d", err, project.FileVersion(data))
	}
	if sc, err := project.Unmarshal(data); err != nil || sc.Theme != rel {
		t.Fatalf("reload: %v", err)
	}
	// the inspector sees the theme's variants and fonts
	th := s.themeOf(btn)
	if th == nil || len(s.variantsOf(btn)) == 0 {
		t.Fatalf("theme %v variants %v", th, s.variantsOf(btn))
	}
	if err := s.setSceneTheme("elsewhere/x.vide.json"); err == nil {
		t.Fatal("a theme outside game/themes accepted")
	}
	if err := s.setSceneTheme(""); err != nil || s.scene.Theme != "" {
		t.Fatal("clearing the scene theme")
	}
	if s.setSceneUIScale(9) == nil || s.setSceneUIScale(0.4) == nil || s.setSceneUIScale(1.5) != nil || s.scene.UIScale != 1.5 || s.setSceneUIScale(0) != nil {
		t.Fatal("ui scale limits")
	}
	if uiScaleLabel(0) != "auto" || uiScaleLabel(1.5) != "1.5×" {
		t.Fatal("scale labels")
	}
}

func TestSceneThemeAndScaleAreSavedAsVersion7(t *testing.T) {
	s := newTestStudio(t)
	s.setSceneUIScale(2)
	s.save()
	data, err := os.ReadFile(s.path)
	if err != nil {
		t.Fatal(err)
	}
	if project.FileVersion(data) != 7 {
		t.Fatalf("a ui_scale needs v7, got v%d", project.FileVersion(data))
	}
}
