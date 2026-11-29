package studio

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"sort"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/mefoxdev/vide-formats/projfs"
	"github.com/vide2d/vide-studio/internal/runtime"
	"github.com/mefoxdev/vide-formats/scene"
	"github.com/vide2d/vide-studio/internal/ui"
	"github.com/mefoxdev/vide-formats/uispec"
)

// The Theme panel: the editor of a theme document (docs/ui.md, section 6). The
// model is in theme_model.go; this file draws it. Left: colors, fonts and styles
// (boxes of a style with their fields); right: a live sample of widgets drawn by
// the runtime with the theme being edited.

const themeSamplePath = "game/themes/_sample.vide.json"

// memFS serves the theme being edited under themeSamplePath and everything else
// from the project folder, so that the sample shows unsaved edits.
type memFS struct {
	dir  string
	data []byte
}

func (f memFS) ReadFile(rel string, max int64) ([]byte, error) {
	if rel == themeSamplePath {
		return f.data, nil
	}
	return projfs.ReadFile(f.dir, rel, max)
}

// themeSample is the sample widgets preview.
type themeSample struct {
	ver   int
	rel   string
	style string
	w, h  int
	built bool
	rt    *runtime.UI
	rend  *runtime.UIRenderer
	off   *ebiten.Image
	dirty bool
}

// buildSample makes the sample scene and its UI tree for the theme in a w×h window.
func (s *Studio) buildSample(w, h int) {
	d := &s.themeEd
	sc := scene.New("Sample")
	sc.Theme = themeSamplePath
	canvas := sc.Add(nil, scene.KindCanvas, "UI")
	panel := sc.Add(canvas, scene.KindPanel, "Panel")
	panel.UI.Anchors = [4]float64{0, 0, 1, 1}
	margin := sc.Add(panel, scene.KindMargin, "M")
	box := sc.Add(margin, scene.KindVBox, "Box")
	sc.Add(box, scene.KindLabel, "Label").UI.Text = "A label and the widgets of this theme"
	b := sc.Add(box, scene.KindButton, "Button")
	b.UI.Text = "Button"
	sc.Add(box, scene.KindCheckBox, "Check").UI.Checked = true
	sc.Add(box, scene.KindRadioButton, "Radio")
	sl := sc.Add(box, scene.KindSlider, "Slider")
	sl.UI.Value = 0.4
	pb := sc.Add(box, scene.KindProgressBar, "Progress")
	pb.UI.Value = 0.6
	ti := sc.Add(box, scene.KindTextInput, "Input")
	ti.UI.Text = "Text input"
	sc.Add(box, scene.KindSpinBox, "Spin")
	ol := sc.Add(box, scene.KindOptionButton, "Option")
	ol.UI.Items = []string{"One", "Two"}
	ol.UI.Selected = 1
	il := sc.Add(box, scene.KindItemList, "List")
	il.UI.Items = []string{"First", "Second", "Third"}
	il.UI.MinH = 80
	// the selected style, with its variant when it has one
	if base, variant, ok := cutKey(d.style); ok || base != "" {
		if k := scene.Kind(base); scene.IsUIKind(k) && k.CanHaveChildren() == false && k != scene.KindCanvas {
			n := sc.Add(box, k, "Selected")
			if variant != "" {
				n.UI.Variant = variant
			}
		}
	}
	rt := runtime.NewUI(sc, memFS{s.proj.dir, d.data()}, nil)
	rt.BuildScene(sc.Root)
	rt.SetWindow(w, h, 1)
	rt.Tree.Layout()
	s.themeSmp = themeSample{ver: d.ver, rel: d.rel, style: d.style, w: w, h: h, built: true, rt: rt, rend: s.themeSmp.rend, off: s.themeSmp.off, dirty: true}
}

// cutKey splits a style key "Button.primary" into kind and variant.
func cutKey(key string) (kind, variant string, hasVariant bool) {
	for i := 0; i < len(key); i++ {
		if key[i] == '.' {
			return key[:i], key[i+1:], true
		}
	}
	return key, "", false
}

// openTheme opens a theme document in the Theme panel. A theme with unsaved
// changes is not replaced.
func (s *Studio) openTheme(rel string) {
	if s.themeEd.open() && s.themeEd.rel == rel {
		// already open: never reload it from disk over unsaved edits
		s.activateThemePanel()
		if s.themeEd.dirty() {
			s.Logf("Theme %s is already open with unsaved changes.", rel)
		}
		return
	}
	if s.themeEd.open() && s.themeEd.dirty() {
		s.Logf("Theme %s has unsaved changes: save it or revert it first.", s.themeEd.rel)
		s.activateThemePanel()
		return
	}
	d, err := s.loadThemeDoc(rel)
	if err != nil {
		s.Logf("Cannot open theme %s: %v", rel, err)
		return
	}
	s.themeEd = *d
	s.themeSmp.built = false
	s.activateThemePanel()
	s.Logf("Opened theme %s", rel)
}

// newThemeNamed makes a theme from the built-in one and opens it.
func (s *Studio) newThemeNamed(name string) {
	rel, err := s.createTheme(name)
	if err != nil {
		s.Logf("Cannot create the theme: %v", err)
		return
	}
	s.Logf("Created %s", rel)
	s.openTheme(rel)
}

var themeNewName = "theme"

// themePanel draws the Theme panel.
func (s *Studio) themePanel(r image.Rectangle) {
	u, d := s.ui, &s.themeEd
	if !d.open() {
		u.Text(image.Rect(r.Min.X+10, r.Min.Y+8, r.Max.X-10, r.Min.Y+8+ui.LineHeight), "No theme is open. Double-click a theme in the Project panel (Themes filter), or make a new one:", u.Theme.TextDim)
		fr := image.Rect(r.Min.X+10, r.Min.Y+36, r.Min.X+230, r.Min.Y+60)
		if v, ok := u.Field("newtheme", fr, themeNewName, false); ok {
			themeNewName = v
		}
		if u.Button(image.Rect(fr.Max.X+8, fr.Min.Y, fr.Max.X+110, fr.Max.Y), "New theme", true) {
			s.newThemeNamed(themeNewName)
		}
		return
	}
	// header
	x := r.Min.X + 8
	title := d.rel
	if d.dirty() {
		title += " *"
	}
	u.Text(image.Rect(x, r.Min.Y+4, r.Max.X-250, r.Min.Y+28), u.FitText(title, float64(r.Dx()-270)), colDocObject)
	bx := r.Max.X - 244
	if u.Button(image.Rect(bx, r.Min.Y+3, bx+70, r.Min.Y+27), "Save", d.dirty()) {
		s.saveThemeCmd()
	}
	if u.Button(image.Rect(bx+76, r.Min.Y+3, bx+160, r.Min.Y+27), "Revert", d.dirty()) {
		if nd, err := s.loadThemeDoc(d.rel); err == nil {
			s.themeEd = *nd
			s.themeSmp.built = false
		} else {
			d.err = "Revert failed: " + err.Error()
			s.Logf("Cannot revert %s: %v", d.rel, err)
		}
	}
	if u.Button(image.Rect(bx+166, r.Min.Y+3, bx+240, r.Min.Y+27), "Close", true) {
		if d.dirty() {
			s.Logf("Theme %s has unsaved changes: save it or revert it first.", d.rel)
		} else {
			s.themeEd = themeDoc{}
			return
		}
	}
	top := r.Min.Y + 30
	if d.err != "" {
		u.Text(image.Rect(x, top, r.Max.X-8, top+ui.LineHeight), u.FitText(d.err, float64(r.Dx()-16)), colDropBad)
		top += ui.LineHeight + 2
	}
	left := image.Rect(r.Min.X, top, r.Max.X, r.Max.Y)
	if r.Dx() >= 700 {
		left.Max.X = r.Min.X + r.Dx()*58/100
		s.themeSample(image.Rect(left.Max.X+6, top, r.Max.X-6, r.Max.Y-6))
	}
	s.themeEditor(left)
}

// themeSample draws the live sample in r.
func (s *Studio) themeSample(r image.Rectangle) {
	u, d := s.ui, &s.themeEd
	w, h := r.Dx(), r.Dy()
	if w < 80 || h < 80 {
		return
	}
	if !s.themeSmp.built || s.themeSmp.ver != d.ver || s.themeSmp.rel != d.rel || s.themeSmp.style != d.style || s.themeSmp.w != w || s.themeSmp.h != h {
		s.buildSample(w, h)
	}
	st := &s.themeSmp
	u.Emit(func(dst *ebiten.Image) {
		sub := dst.SubImage(r).(*ebiten.Image)
		ui.FillRect(sub, r, color.RGBA{0x16, 0x17, 0x1c, 0xff})
		if st.off == nil || st.off.Bounds().Dx() != w || st.off.Bounds().Dy() != h {
			st.off = ebiten.NewImage(w, h)
			st.dirty = true
		}
		if st.dirty {
			st.off.Clear()
			if st.rend == nil {
				st.rend = runtime.NewUIRenderer()
			}
			st.rend.Draw(st.off, st.rt, 0)
			st.dirty = false
		}
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Translate(float64(r.Min.X), float64(r.Min.Y))
		sub.DrawImage(st.off, op)
		ui.StrokeRect(sub, r, u.Theme.Border)
	})
}

// themeEditor draws the colors, fonts and styles of the theme in r.
func (s *Studio) themeEditor(r image.Rectangle) {
	u, d := s.ui, &s.themeEd
	if u.Hover(r) && u.Wheel != 0 {
		d.scroll -= int(u.Wheel * 3 * rowH / 2)
	}
	d.scroll = max(d.scroll, 0)
	top := r.Min.Y + 4
	y := top - d.scroll
	line := func() image.Rectangle {
		rr := image.Rect(r.Min.X+8, y, r.Max.X-8, y+24)
		y += 28
		if rr.Min.Y < r.Min.Y || rr.Max.Y > r.Max.Y {
			return rr.Add(image.Pt(-100000, 0))
		}
		return rr
	}
	defer func() {
		content := y + d.scroll - top
		d.scroll = min(d.scroll, max(0, content-r.Dy()+30))
	}()
	head := func(text string) {
		hr := line()
		u.Fill(image.Rect(hr.Min.X, hr.Max.Y-1, hr.Max.X, hr.Max.Y), u.Theme.Border)
		u.Text(hr, text, u.Theme.TextDim)
	}
	id := func(parts ...any) string { return "th." + fmt.Sprint(parts...) }
	t := d.th

	// colors
	head("COLORS (name → #rrggbb; styles refer to them as $name)")
	names := make([]string, 0, len(t.Colors))
	for n := range t.Colors {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		c := t.Colors[n]
		rr := line()
		nf := image.Rect(rr.Min.X, rr.Min.Y, rr.Min.X+130, rr.Max.Y)
		vf := image.Rect(nf.Max.X+4, rr.Min.Y, nf.Max.X+4+110, rr.Max.Y)
		sw := image.Rect(vf.Max.X+4, rr.Min.Y, vf.Max.X+30, rr.Max.Y)
		if v, ok := u.Field(id("cn.", n), nf, n, false); ok && v != n {
			d.renameColor(n, v)
		}
		if v, ok := u.Field(id("cv.", n), vf, uispec.FormatColor(c.RGBA), false); ok {
			d.setColor(n, v)
		}
		fill := c.RGBA
		u.Emit(func(dst *ebiten.Image) {
			ui.FillRect(dst, sw, fill)
			ui.StrokeRect(dst, sw, u.Theme.Border)
		})
		if u.Hover(sw) && u.Pressed {
			name := n
			s.openPick(sw, "Color "+name, uispec.FormatColor(fill), colorOptions()[1:], func(v string) { d.setColor(name, v) })
		}
		if u.Button(image.Rect(sw.Max.X+6, rr.Min.Y, sw.Max.X+30, rr.Max.Y), "×", true) {
			d.deleteColor(n)
		}
	}
	if ar := line(); u.Button(image.Rect(ar.Min.X, ar.Min.Y, ar.Min.X+82, ar.Max.Y), "+ Color", true) {
		d.addColor("#808080")
	}

	// fonts
	head("FONTS (name → project font file; empty file = built-in)")
	fonts := make([]string, 0, len(t.Fonts))
	for n := range t.Fonts {
		fonts = append(fonts, n)
	}
	sort.Strings(fonts)
	dr := line()
	u.Text(image.Rect(dr.Min.X, dr.Min.Y, dr.Min.X+100, dr.Max.Y), "Default font", u.Theme.TextDim)
	db := image.Rect(dr.Min.X+104, dr.Min.Y, dr.Min.X+300, dr.Max.Y)
	dl := t.DefaultFont
	if dl == "" {
		dl = "(built-in)"
	}
	if u.Button(db, dl+"  ▾", true) {
		opts := []pickOpt{{"(built-in)", "", nil}}
		for _, f := range fonts {
			opts = append(opts, pickOpt{f, f, nil})
		}
		s.openPick(db, "Default font", t.DefaultFont, opts, func(v string) { d.setDefaultFont(v) })
	}
	for _, n := range fonts {
		f := t.Fonts[n]
		rr := line()
		nf := image.Rect(rr.Min.X, rr.Min.Y, rr.Min.X+90, rr.Max.Y)
		sz := image.Rect(rr.Max.X-110, rr.Min.Y, rr.Max.X-56, rr.Max.Y)
		ff := image.Rect(nf.Max.X+4, rr.Min.Y, sz.Min.X-30, rr.Max.Y)
		pk := image.Rect(ff.Max.X+2, rr.Min.Y, ff.Max.X+26, rr.Max.Y)
		u.Text(nf, u.FitText(n, 86), u.Theme.Text)
		if v, ok := u.Field(id("ff.", n), ff, f.File, false); ok && v != f.File {
			nf := f
			nf.File = v
			d.setFont(n, nf)
		}
		if u.Button(pk, "…", true) {
			name := n
			opts := []pickOpt{{"(built-in)", "", nil}}
			for _, e := range projfs.Files(s.proj.top, projfs.KindFont) {
				opts = append(opts, pickOpt{e.Path + "  (" + fontFileKind(e.Path) + ")", e.Path, nil})
			}
			s.openPick(pk, "Font file", f.File, opts, func(v string) { nf := t.Fonts[name]; nf.File = v; d.setFont(name, nf) })
		}
		label := fmtNum(f.Size)
		if f.Scale > 0 {
			label = "x" + fmt.Sprint(f.Scale) // pixel fonts have a whole-number scale
		}
		if v, ok := u.Field(id("fs.", n), sz, label, false); ok && v != label {
			if nf, err := parseFontSize(f, v); err != nil {
				d.err = err.Error()
			} else {
				d.setFont(n, nf)
			}
		}
		u.Text(image.Rect(sz.Max.X+2, rr.Min.Y, sz.Max.X+54, rr.Max.Y), "size/xN", u.Theme.TextDim)
		if u.Button(image.Rect(rr.Max.X-26, rr.Min.Y, rr.Max.X, rr.Max.Y), "×", true) {
			d.deleteFont(n)
		}
	}
	if ar := line(); u.Button(image.Rect(ar.Min.X, ar.Min.Y, ar.Min.X+82, ar.Max.Y), "+ Font", true) {
		d.addFont()
	}

	// styles
	head("STYLES (a node kind, or Kind.variant)")
	for _, k := range styleKeys(t) {
		rr := line()
		b := image.Rect(rr.Min.X, rr.Min.Y, rr.Max.X-30, rr.Max.Y)
		if u.Toggle(b, k, d.style == k) {
			d.style = k
		}
		if u.Button(image.Rect(rr.Max.X-26, rr.Min.Y, rr.Max.X, rr.Max.Y), "×", true) {
			if d.style == k {
				d.style = ""
			}
			s.deleteStyleChecked(k)
		}
	}
	nr := line()
	vf := image.Rect(nr.Min.X, nr.Min.Y, nr.Min.X+120, nr.Max.Y)
	themeVariantName, _ = u.Field("th.newvariant", vf, themeVariantName, false)
	ab := image.Rect(vf.Max.X+6, nr.Min.Y, vf.Max.X+170, nr.Max.Y)
	if u.Button(ab, "+ Style for ▾", true) {
		var opts []pickOpt
		for _, k := range scene.UIKinds() {
			opts = append(opts, pickOpt{string(k), string(k), nil})
		}
		opts = append(opts, pickOpt{uispec.TooltipType, uispec.TooltipType, nil}, pickOpt{uispec.ToastType, uispec.ToastType, nil})
		s.openPick(ab, "Style of kind (variant name at the left)", "", opts, func(kind string) {
			key := kind
			if themeVariantName != "" {
				key += "." + themeVariantName
			}
			if d.addStyle(key) == nil {
				d.style = key
			}
		})
	}
	u.Text(image.Rect(ab.Max.X+8, nr.Min.Y, nr.Max.X, nr.Max.Y), "variant name (optional)", u.Theme.TextDim)

	if st := t.Styles[d.style]; st != nil {
		s.themeStyleEditor(d, d.style, st, line, head)
	}
}

var themeVariantName string

// themeStyleEditor draws the fields of the selected style and its boxes.
func (s *Studio) themeStyleEditor(d *themeDoc, key string, st *uispec.Style, line func() image.Rectangle, head func(string)) {
	u := s.ui
	head("STYLE " + key)
	field := func(label, cur string, apply func(string) error, hint string) {
		rr := line()
		u.Text(image.Rect(rr.Min.X, rr.Min.Y, rr.Min.X+96, rr.Max.Y), label, u.Theme.TextDim)
		f := image.Rect(rr.Min.X+98, rr.Min.Y, rr.Max.X-30, rr.Max.Y)
		if v, ok := u.Field("th.sf."+key+"."+label, f, cur, false); ok && v != cur {
			apply(v)
		}
		if hint != "" {
			u.Text(image.Rect(f.Max.X+2, rr.Min.Y, rr.Max.X, rr.Max.Y), "", u.Theme.TextDim)
		}
	}
	nr := line()
	u.Text(image.Rect(nr.Min.X, nr.Min.Y, nr.Min.X+96, nr.Max.Y), "Name", u.Theme.TextDim)
	if v, ok := u.Field("th.sname."+key, image.Rect(nr.Min.X+98, nr.Min.Y, nr.Max.X-30, nr.Max.Y), key, false); ok && v != key {
		if s.renameStyleChecked(key, v) == nil {
			d.style = v
		}
		return
	}
	field("Font", st.Font, func(v string) error { return d.setStyleField(key, "font", v) }, "")
	field("Font size", emptyIfZero(st.FontSize), func(v string) error { return d.setStyleField(key, "font_size", v) }, "")
	field("Text color", textOfColor(st.TextColor), func(v string) error { return d.setStyleField(key, "text_color", v) }, "")
	boxes := make([]string, 0, len(st.Boxes))
	for b := range st.Boxes {
		boxes = append(boxes, b)
	}
	sort.Strings(boxes)
	for _, bn := range boxes {
		b := st.Boxes[bn]
		hr := line()
		u.Text(image.Rect(hr.Min.X, hr.Min.Y, hr.Max.X-30, hr.Max.Y), "box "+bn, u.Theme.Accent)
		if u.Button(image.Rect(hr.Max.X-26, hr.Min.Y, hr.Max.X, hr.Max.Y), "×", true) {
			d.deleteBox(key, bn)
			return
		}
		for _, f := range boxFields {
			f, bn := f, bn
			field("  "+f, boxFieldText(b, f), func(v string) error { return d.setBoxField(key, bn, f, v) }, "")
		}
	}
	ar := line()
	ab := image.Rect(ar.Min.X, ar.Min.Y, ar.Min.X+110, ar.Max.Y)
	if u.Button(ab, "+ Box ▾", true) {
		var opts []pickOpt
		for _, n := range uispec.BoxNames() {
			if st.Boxes[n] == nil {
				opts = append(opts, pickOpt{n, n, nil})
			}
		}
		s.openPick(ab, "Box (state or part)", "", opts, func(n string) { d.addBox(key, n) })
	}
	u.Text(image.Rect(ab.Max.X+8, ar.Min.Y, ar.Max.X, ar.Max.Y), u.FitText("fields left empty are inherited; pad: l t r b; shadow: color dx dy blur spread", float64(ar.Dx()-130)), u.Theme.TextDim)
}

func emptyIfZero(v float64) string {
	if v == 0 {
		return ""
	}
	return fmtNum(v)
}

func (s *Studio) activateThemePanel() {
	if s.dock != nil {
		s.dock.Root.Activate(panelTheme)
	}
}

// parseFontSize reads the size field of a font: a number (vector font size) or
// xN (whole-number scale of a pixel font). Garbage is an error, never a zero.
func parseFontSize(f uispec.FontDef, v string) (uispec.FontDef, error) {
	v = strings.TrimSpace(v)
	if len(v) > 1 && (v[0] == 'x' || v[0] == 'X') {
		n, err := parseInt(v[1:])
		if err != nil || n < 1 || n > 16 {
			return f, errors.New("a pixel font scale is x1 to x16")
		}
		f.Scale, f.Size = n, 0
		return f, nil
	}
	x, err := parseNum(v)
	if err != nil {
		return f, errors.New("a font size is a number (4 to 256) or xN for a pixel font")
	}
	f.Size, f.Scale = x, 0
	return f, nil
}

// saveThemeCmd saves the open theme and says so (the Save button and Ctrl+S).
func (s *Studio) saveThemeCmd() {
	d := &s.themeEd
	if !d.dirty() {
		return
	}
	if err := s.saveThemeDoc(); err != nil {
		d.err = err.Error()
		s.Logf("Theme not saved: %v", err)
		return
	}
	d.err = ""
	s.Logf("Saved %s", d.rel)
}
