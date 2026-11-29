package studio

import (
	"fmt"
	"image"
	"image/color"
	"sort"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/mefoxdev/vide-formats/projfs"
	"github.com/mefoxdev/vide-formats/scene"
	"github.com/vide2d/vide-studio/internal/ui"
	"github.com/mefoxdev/vide-formats/uispec"
)

// The inspector of UI nodes (docs/ui.md): the fields of ui_fields.go in
// groups, with the controls of the studio: text fields (validated by the
// format's own rules, the reason is shown under the group), yes/no toggles,
// pick lists (a popup) for enums, colors, textures, fonts, variants and themes,
// and a row-per-item editor for lists.

// uiInspState is the state of the UI part of the inspector.
type uiInspState struct {
	err      string // the last refused edit, shown in red under its row
	errNode  int    // ... of this node
	errField string // ... of this field (its JSON name)
	pick     pickState
	rects    map[string]image.Rectangle // the text fields drawn this frame (see flushPendingEdit)
	itemIDs  map[int][]int              // stable ids of the item rows of a node (a row keeps its id when others are removed)
	nextItem int
	themes   map[string]*uispec.Theme // parsed theme documents by path (nil: unreadable)
}

// pickOpt is one choice of a pick list.
type pickOpt struct {
	Label string
	Value string
	Col   *color.RGBA // a swatch before the label
}

// pickState is the pick-list popup: it lists choices below an anchor and calls
// apply with the chosen value. It is a modal (modalUI draws it last).
type pickState struct {
	open, fresh bool
	anchor      image.Rectangle
	title       string
	opts        []pickOpt
	cur         string
	scroll      int
	apply       func(value string)
}

// openPick opens the pick list.
func (s *Studio) openPick(anchor image.Rectangle, title, cur string, opts []pickOpt, apply func(string)) {
	s.uiInsp.pick = pickState{open: true, fresh: true, anchor: anchor, title: title, cur: cur, opts: opts, apply: apply}
}

const pickRowH, pickMaxRows = 22, 14

// pickPopup draws and handles the pick list.
func (s *Studio) pickPopup() {
	u, p := s.ui, &s.uiInsp.pick
	w := 220
	for i, o := range p.opts {
		if i >= 200 { // thousands of images: the width follows the first ones, the rest is cut
			break
		}
		w = max(w, int(u.TextWidth(o.Label))+44)
	}
	w = min(w, 420)
	rows := min(len(p.opts), pickMaxRows)
	h := rows*pickRowH + 8
	if p.title != "" {
		h += pickRowH
	}
	a := p.anchor
	box := image.Rect(a.Min.X, a.Max.Y+2, a.Min.X+w, a.Max.Y+2+h)
	if box.Max.Y > s.h-4 {
		box = image.Rect(a.Min.X, a.Min.Y-2-h, a.Min.X+w, a.Min.Y-2)
	}
	if box.Max.X > s.w-4 {
		box = box.Add(image.Pt(s.w-4-box.Max.X, 0))
	}
	if box.Min.Y < 0 {
		box = box.Add(image.Pt(0, -box.Min.Y))
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) || (u.Pressed && !p.fresh && !u.Hover(box)) {
		p.open = false
		return
	}
	if u.Hover(box) && u.Wheel != 0 {
		p.scroll -= int(u.Wheel * 3)
	}
	p.scroll = min(max(p.scroll, 0), max(0, len(p.opts)-rows))
	u.Emit(func(d *ebiten.Image) {
		ui.FillRect(d, box, color.RGBA{0x2e, 0x32, 0x3c, 0xff})
		ui.StrokeRect(d, box, u.Theme.Accent)
	})
	y := box.Min.Y + 4
	if p.title != "" {
		u.Text(image.Rect(box.Min.X+8, y, box.Max.X, y+pickRowH), p.title, u.Theme.TextDim)
		y += pickRowH
	}
	for i := p.scroll; i < p.scroll+rows; i++ {
		o := p.opts[i]
		r := image.Rect(box.Min.X+2, y, box.Max.X-2, y+pickRowH)
		y += pickRowH
		hover := u.Hover(r)
		switch {
		case hover:
			u.Fill(r, u.Theme.ButtonHover)
		case o.Value == p.cur:
			u.Fill(r, color.RGBA{0x2f, 0x4a, 0x6e, 0xff})
		}
		x := r.Min.X + 8
		if o.Col != nil {
			u.Fill(image.Rect(x, r.Min.Y+4, x+14, r.Max.Y-4), *o.Col)
			x += 20
		}
		u.Text(image.Rect(x, r.Min.Y, r.Max.X-4, r.Max.Y), u.FitText(o.Label, float64(r.Max.X-x-8)), u.Theme.Text)
		if hover && u.Pressed && !p.fresh {
			p.open = false
			p.apply(o.Value)
			return
		}
	}
}

// ---- themes seen by the inspector ----

// loadTheme returns the parsed theme document rel, or nil if it cannot be read
// (the result is remembered until the next project refresh or theme save).
func (s *Studio) loadTheme(rel string) *uispec.Theme {
	if rel == "" || s.proj.dir == "" {
		return nil
	}
	if t, ok := s.uiInsp.themes[rel]; ok {
		return t
	}
	if s.uiInsp.themes == nil {
		s.uiInsp.themes = map[string]*uispec.Theme{}
	}
	var t *uispec.Theme
	if data, err := projfs.ReadFile(s.proj.dir, rel, projfs.MaxDocBytes); err == nil {
		t, _ = uispec.ParseTheme(data)
	}
	s.uiInsp.themes[rel] = t
	return t
}

// themeOf returns the theme document that applies to n: its own, the nearest
// ancestor's, the scene's; nil for the built-in theme.
func (s *Studio) themeOf(n *scene.Node) *uispec.Theme {
	for p := n; p != nil; p = p.Parent {
		if p.UI != nil && p.UI.Theme != "" {
			return s.loadTheme(p.UI.Theme)
		}
	}
	return s.loadTheme(s.scene.Theme)
}

// variantsOf lists the style variants of a kind in the theme that applies
// ("primary" for the style "Button.primary"), sorted.
func (s *Studio) variantsOf(n *scene.Node) []string {
	seen := map[string]bool{}
	add := func(t *uispec.Theme) {
		if t == nil {
			return
		}
		for key := range t.Styles {
			if base, v, ok := strings.Cut(key, "."); ok && base == string(n.Kind) {
				seen[v] = true
			}
		}
	}
	add(uispec.DefaultTheme())
	add(s.themeOf(n))
	out := make([]string, 0, len(seen))
	for v := range seen {
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}

// fontNamesOf lists the font names the theme that applies defines.
func (s *Studio) fontNamesOf(n *scene.Node) []string {
	seen := map[string]bool{}
	for _, t := range []*uispec.Theme{uispec.DefaultTheme(), s.themeOf(n)} {
		if t != nil {
			for name := range t.Fonts {
				seen[name] = true
			}
		}
	}
	out := make([]string, 0, len(seen))
	for v := range seen {
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}

// pickOptions returns the choices of a pick field for the node.
func (s *Studio) pickOptions(n *scene.Node, pick string) []pickOpt {
	var opts []pickOpt
	switch pick {
	case "texture", "icon":
		opts = append(opts, pickOpt{"(none)", "", nil})
		for _, f := range projfs.Files(s.proj.top, projfs.KindImage) {
			opts = append(opts, pickOpt{f.Path, f.Path, nil})
		}
	case "font":
		opts = append(opts, pickOpt{"(from the style)", "", nil})
		for _, f := range s.fontNamesOf(n) {
			opts = append(opts, pickOpt{f, f, nil})
		}
	case "variant":
		opts = append(opts, pickOpt{"(none)", "", nil})
		for _, v := range s.variantsOf(n) {
			opts = append(opts, pickOpt{string(n.Kind) + "." + v, v, nil})
		}
	case "theme":
		opts = append(opts, pickOpt{"(inherit)", "", nil})
		for _, f := range projfs.Files(s.proj.top, projfs.KindTheme) {
			opts = append(opts, pickOpt{f.Path, f.Path, nil})
		}
	}
	return opts
}

// colorOptions are the colors the color swatch offers.
func colorOptions() []pickOpt {
	opts := []pickOpt{{"(from the theme)", "", nil}}
	cols := append([]color.RGBA{{0xff, 0xff, 0xff, 0xff}, {0, 0, 0, 0xff}}, palette...)
	for i := range cols {
		c := cols[i]
		opts = append(opts, pickOpt{uispec.FormatColor(c), uispec.FormatColor(c), &c})
	}
	return opts
}

// ---- the fields ----

// uiApply sets a field of n's props; a refused edit is shown under the fields.
func (s *Studio) uiApply(n *scene.Node, f uiField, v []string) bool {
	np, err := applyUIField(n.Kind, n.UI, f, v)
	if err != nil {
		s.uiInsp.err, s.uiInsp.errNode, s.uiInsp.errField = err.Error(), n.ID, f.JSON
		s.Logf("%s: %s: %v", n.Name, f.Label, err)
		return false
	}
	*n.UI = *np
	s.uiInsp.err = ""
	s.dirty = true
	s.touchShapes() // also tells the UI preview the document changed
	return true
}

// uiInspector draws the UI part of the inspector of n (a UI node): fields in
// groups for what the kind has. line gives the next row.
func (s *Studio) uiInspector(n *scene.Node, line func() image.Rectangle) {
	u := s.ui
	if n.UI == nil {
		p := uispec.Defaults(uispec.Kind(n.Kind))
		n.UI = &p
	}
	if s.uiInsp.errNode != n.ID { // another node: the old reason does not belong here
		s.uiInsp.err = ""
	}
	byGroup := uiFieldGroups(n.Kind)
	for _, g := range uiGroupNames {
		list := byGroup[g]
		if len(list) == 0 {
			continue
		}
		hr := line()
		u.Fill(image.Rect(hr.Min.X, hr.Max.Y-1, hr.Max.X, hr.Max.Y), u.Theme.Border)
		u.Text(hr, strings.ToUpper(g), u.Theme.TextDim)
		if g == gLayout && n.Parent != nil && scene.IsUIKind(n.Parent.Kind) && n.Kind != scene.KindCanvas && !usesAnchors(n.Parent) {
			u.Text(line(), u.FitText("parent "+string(n.Parent.Kind)+" places it: anchors are ignored", float64(hr.Dx())), u.Theme.TextDim)
		}
		for _, f := range list {
			s.uiFieldRow(n, f, line)
			if s.uiInsp.err != "" && s.uiInsp.errNode == n.ID && s.uiInsp.errField == f.JSON {
				s.errLines(line) // the reason, right under the row that was refused
			}
		}
	}
}

func (s *Studio) errLines(line func() image.Rectangle) {
	u := s.ui
	r := line()
	for i, l := range wrapText(u, s.uiInsp.err, float64(r.Dx())) {
		if i > 0 {
			r = line()
		}
		u.Text(r, l, colDropBad)
	}
}

var fieldGroupCache = map[scene.Kind]map[string][]uiField{}

// uiFieldGroups returns the fields of a kind by group (cached: the table never changes).
func uiFieldGroups(k scene.Kind) map[string][]uiField {
	if g, ok := fieldGroupCache[k]; ok {
		return g
	}
	g := map[string][]uiField{}
	for _, f := range uiFieldsFor(k) {
		g[f.Group] = append(g[f.Group], f)
	}
	fieldGroupCache[k] = g
	return g
}

// uiField is a text field of the UI inspector; the rectangle is remembered so
// that a click elsewhere can commit the edit before the selection changes.
func (s *Studio) uiField(id string, r image.Rectangle, val string, numeric bool) (string, bool) {
	if s.uiInsp.rects == nil {
		s.uiInsp.rects = map[string]image.Rectangle{}
	}
	s.uiInsp.rects[id] = r
	return s.ui.Field(id, r, val, numeric)
}

// flushPendingEdit commits the text being edited in a UI inspector field when
// the user clicks outside it. It runs before the panels of a frame: the tree or
// the preview may change the selection in this very frame, and the field of the
// old node would then not be drawn and its text would be lost.
func (s *Studio) flushPendingEdit() {
	u := s.ui
	prev := s.uiInsp.rects
	s.uiInsp.rects = map[string]image.Rectangle{}
	id := u.FocusedField()
	if id == "" || !u.Pressed || !strings.HasPrefix(id, "ui") {
		return
	}
	if r, ok := prev[id]; !ok || image.Pt(u.MX, u.MY).In(r) {
		return
	}
	buf, ok := u.FieldBuffer(id)
	if !ok {
		return
	}
	s.commitUIField(id, buf)
}

// commitUIField applies text typed into the UI inspector field id
// ("ui<node>.<json>.<k>") to the node it belongs to.
func (s *Studio) commitUIField(id, text string) {
	parts := strings.Split(strings.TrimPrefix(id, "ui"), ".")
	if len(parts) != 3 {
		return
	}
	var nodeID, k int
	if _, err := fmt.Sscan(parts[0], &nodeID); err != nil {
		return
	}
	if _, err := fmt.Sscan(parts[2], &k); err != nil {
		return
	}
	var n *scene.Node
	s.scene.Root.Walk(func(c *scene.Node, _ int) {
		if c.ID == nodeID {
			n = c
		}
	})
	if n == nil || n.UI == nil {
		return
	}
	for _, f := range uiFieldsFor(n.Kind) {
		if f.JSON != parts[1] {
			continue
		}
		vals := f.get(n.UI)
		switch f.Kind {
		case fkItems:
			idx := indexOfInt(s.uiInsp.itemIDs[n.ID], k)
			if idx < 0 || idx >= len(vals) {
				return
			}
			vals[idx] = unescapeLines(text)
		case fkNums, fkInts, fkStrs:
			if k >= len(vals) {
				return
			}
			vals[k] = text
		default:
			vals = []string{text}
		}
		if cur := f.get(n.UI); !equalStrings(cur, vals) {
			s.uiApply(n, f, vals)
		}
		return
	}
}

func indexOfInt(a []int, v int) int {
	for i, x := range a {
		if x == v {
			return i
		}
	}
	return -1
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// itemIDsOf returns the stable row ids of the items of n, in step with the list.
func (s *Studio) itemIDsOf(n *scene.Node) []int {
	if s.uiInsp.itemIDs == nil {
		s.uiInsp.itemIDs = map[int][]int{}
	}
	ids := s.uiInsp.itemIDs[n.ID]
	for len(ids) < len(n.UI.Items) { // the list grew outside the editor (load, script)
		s.uiInsp.nextItem++
		ids = append(ids, s.uiInsp.nextItem)
	}
	ids = ids[:len(n.UI.Items)]
	s.uiInsp.itemIDs[n.ID] = ids
	return ids
}

// usesAnchors reports whether children of a node of this kind are placed by
// their anchors and offsets (Canvas and Panel) and not by the parent.
func usesAnchors(p *scene.Node) bool { return p.Kind == scene.KindCanvas || p.Kind == scene.KindPanel }

func (s *Studio) uiFieldRow(n *scene.Node, f uiField, line func() image.Rectangle) {
	u := s.ui
	p := n.UI
	vals := f.get(p)
	id := func(i int) string { return fmt.Sprintf("ui%d.%s.%d", n.ID, f.JSON, i) }

	if f.Kind == fkItems {
		s.uiItemsEditor(n, f, line)
		return
	}
	if f.JSON == "anchors" {
		r := line()
		u.Text(image.Rect(r.Min.X, r.Min.Y, r.Min.X+84, r.Max.Y), "Preset", u.Theme.TextDim)
		label := anchorPresetOf(p)
		if label == "" {
			label = "custom"
		}
		b := image.Rect(r.Min.X+86, r.Min.Y, r.Max.X, r.Max.Y)
		if u.Button(b, label+"  ▾", true) {
			opts := make([]pickOpt, len(anchorPresets))
			for i, a := range anchorPresets {
				opts[i] = pickOpt{a.Name, a.Name, nil}
			}
			s.openPick(b, "Anchor preset", label, opts, func(name string) {
				np := *p
				np.Items = append([]string(nil), p.Items...)
				if applyAnchorPreset(&np, name) && validateUIProps(n.Kind, &np) == nil {
					*p = np
					s.dirty = true
					s.touchShapes()
				}
			})
		}
	}
	r := line()
	if r.Min.X < 0 && !strings.HasPrefix(u.FocusedField(), fmt.Sprintf("ui%d.%s.", n.ID, f.JSON)) {
		return // off screen: only a row being edited is kept alive
	}
	lab := image.Rect(r.Min.X, r.Min.Y, r.Min.X+84, r.Max.Y)
	ctl := image.Rect(r.Min.X+86, r.Min.Y, r.Max.X, r.Max.Y)
	u.Text(lab, f.Label, u.Theme.TextDim)

	switch f.Kind {
	case fkBool:
		cur := vals[0] == "true"
		label := map[bool]string{true: "yes", false: "no"}[cur]
		if u.Toggle(image.Rect(ctl.Min.X, ctl.Min.Y, ctl.Min.X+56, ctl.Max.Y), label, cur) {
			s.uiApply(n, f, []string{map[bool]string{true: "false", false: "true"}[cur]})
		}
	case fkNum, fkInt, fkText:
		if v, ok := s.uiField(id(0), ctl, vals[0], f.Kind == fkInt); ok && v != vals[0] {
			s.uiApply(n, f, []string{v})
		}
	case fkEnum:
		cur := vals[0]
		shown := cur
		if shown == "" {
			shown = "(default)"
		}
		if u.Button(ctl, shown+"  ▾", true) {
			opts := make([]pickOpt, len(f.Enum))
			for i, e := range f.Enum {
				opts[i] = pickOpt{e, e, nil}
				if e == "" {
					opts[i].Label = "(default)"
				}
			}
			s.openPick(ctl, f.Label, cur, opts, func(v string) { s.uiApply(n, f, []string{v}) })
		}
	case fkColor:
		hex := image.Rect(ctl.Min.X, ctl.Min.Y, ctl.Max.X-30, ctl.Max.Y)
		sw := image.Rect(ctl.Max.X-26, ctl.Min.Y, ctl.Max.X, ctl.Max.Y)
		if v, ok := s.uiField(id(0), hex, vals[0], false); ok && v != vals[0] {
			s.uiApply(n, f, []string{v})
		}
		c, _ := parseColorText(vals[0])
		u.Emit(func(d *ebiten.Image) {
			if c != nil {
				ui.FillRect(d, sw, *c)
			} else {
				checker(d.SubImage(sw).(*ebiten.Image), sw)
			}
			ui.StrokeRect(d, sw, u.Theme.Border)
		})
		if u.Hover(sw) && u.Pressed {
			s.openPick(sw, f.Label, vals[0], colorOptions(), func(v string) { s.uiApply(n, f, []string{v}) })
		}
	case fkPick:
		fld := image.Rect(ctl.Min.X, ctl.Min.Y, ctl.Max.X-28, ctl.Max.Y)
		if v, ok := s.uiField(id(0), fld, vals[0], false); ok && v != vals[0] {
			s.uiApply(n, f, []string{v})
		}
		b := image.Rect(ctl.Max.X-24, ctl.Min.Y, ctl.Max.X, ctl.Max.Y)
		if u.Button(b, "…", true) {
			s.openPick(b, f.Label, vals[0], s.pickOptions(n, f.Pick), func(v string) { s.uiApply(n, f, []string{v}) })
		}
	case fkNums, fkInts, fkStrs:
		w := ctl.Dx() / f.N
		for i := 0; i < f.N; i++ {
			cell := image.Rect(ctl.Min.X+i*w, ctl.Min.Y, ctl.Min.X+(i+1)*w-2, ctl.Max.Y)
			if v, ok := s.uiField(id(i), cell, vals[i], false); ok && v != vals[i] {
				nv := append([]string(nil), vals...)
				nv[i] = v
				s.uiApply(n, f, nv)
			}
		}
	}
	if f.Hint != "" {
		u.Text(line(), u.FitText(f.Hint, float64(r.Dx())), u.Theme.TextDim)
	}
}

// itemsHint is the syntax hint under the items of a kind.
func itemsHint(k scene.Kind) string {
	switch k {
	case scene.KindMenu:
		return `"-" separator, "!" disabled, "[x] " / "[ ] " check, \t shortcut: Save\tCtrl+S`
	case scene.KindItemList:
		return `\n separates title, subtitle and icon path of an item`
	case scene.KindTabContainer:
		return "tab titles (empty: the names of the pages)"
	}
	return `one entry per row; \n and \t are line break and tab`
}

// uiItemsEditor edits Items: one text field per entry, × deletes, + adds. A row
// keeps its field id when other rows are removed, and rows that are off screen
// are not built (except the one being edited).
func (s *Studio) uiItemsEditor(n *scene.Node, f uiField, line func() image.Rectangle) {
	u := s.ui
	items := n.UI.Items
	ids := s.itemIDsOf(n)
	r := line()
	u.Text(image.Rect(r.Min.X, r.Min.Y, r.Min.X+84, r.Max.Y), fmt.Sprintf("Items (%d)", len(items)), u.Theme.TextDim)
	if u.Button(image.Rect(r.Max.X-60, r.Min.Y, r.Max.X, r.Max.Y), "+ Add", len(items) < uispec.MaxItems) {
		if s.uiApply(n, f, append(append([]string(nil), items...), fmt.Sprintf("Item %d", len(items)+1))) {
			s.uiInsp.nextItem++
			s.uiInsp.itemIDs[n.ID] = append(ids, s.uiInsp.nextItem)
		}
		return
	}
	u.Text(line(), u.FitText(itemsHint(n.Kind), float64(r.Dx())), u.Theme.TextDim)
	focus := u.FocusedField()
	for i := range items {
		rr := line()
		fid := fmt.Sprintf("ui%d.items.%d", n.ID, ids[i])
		if rr.Min.X < 0 && focus != fid {
			continue
		}
		fld := image.Rect(rr.Min.X, rr.Min.Y, rr.Max.X-26, rr.Max.Y)
		if v, ok := s.uiField(fid, fld, escapeLines(items[i]), false); ok && unescapeLines(v) != items[i] {
			nv := append([]string(nil), items...)
			nv[i] = unescapeLines(v)
			s.uiApply(n, f, nv)
			return
		}
		if u.Button(image.Rect(rr.Max.X-24, rr.Min.Y, rr.Max.X, rr.Max.Y), "×", true) {
			nv := append(append([]string(nil), items[:i]...), items[i+1:]...)
			if s.uiApply(n, f, nv) {
				s.uiInsp.itemIDs[n.ID] = append(append([]int(nil), ids[:i]...), ids[i+1:]...)
			}
			return
		}
	}
}
