package studio

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strconv"
	"strings"

	"github.com/mefoxdev/vide-formats/project"
	"github.com/mefoxdev/vide-formats/projfs"
	"github.com/mefoxdev/vide-formats/scene"
	"github.com/mefoxdev/vide-formats/uispec"
)

// The theme editor model (docs/ui.md, section 6): a theme document opened for
// editing, and the operations on it. Every operation works on a copy of the
// theme, validates the copy with uispec's own rules and keeps it only if it is
// valid, so the open theme is always one that can be saved and loaded again;
// each returns the reason when it refuses. The panel (theme_ui.go) only calls
// these.

// themeDoc is the open theme document.
type themeDoc struct {
	rel   string // project-relative path of the document; "" when nothing is open
	th    *uispec.Theme
	saved []byte // the serialized theme as last saved or loaded
	ver   int    // bumped by every change: the sample preview redraws when it differs
	err   string // the last refused edit, shown in the panel
	style string // the style selected in the list ("" none)

	scroll int
	fresh  bool // the panel has not drawn this document yet

	dirtyVer int  // the version dirtyVal was computed for
	dirtyOK  bool // dirtyVal is valid
	dirtyVal bool
	// allowRecreate: the file was deleted behind the studio's back and the user
	// has been told; the next Save writes it again.
	allowRecreate bool
}

func (d *themeDoc) open() bool { return d.rel != "" && d.th != nil }

func (d *themeDoc) data() []byte {
	b, err := uispec.MarshalTheme(d.th)
	if err != nil {
		return nil
	}
	return b
}

// dirty reports whether the theme differs from what is saved. The comparison
// serializes the theme, so the answer is kept until the next edit.
func (d *themeDoc) dirty() bool {
	if !d.open() {
		return false
	}
	if !d.dirtyOK || d.dirtyVer != d.ver {
		d.dirtyVal, d.dirtyVer, d.dirtyOK = !bytes.Equal(d.data(), d.saved), d.ver, true
	}
	return d.dirtyVal
}

// edit applies fn to a copy of the theme and keeps the copy if it validates.
func (d *themeDoc) edit(fn func(t *uispec.Theme) error) error {
	if !d.open() {
		return errors.New("no theme is open")
	}
	b, err := uispec.MarshalTheme(d.th)
	if err != nil {
		return err
	}
	cp, err := uispec.ParseTheme(b) // a deep copy
	if err != nil {
		return err
	}
	if err := fn(cp); err != nil {
		d.err = err.Error()
		return err
	}
	if err := cp.Validate(); err != nil {
		d.err = err.Error()
		return err
	}
	d.th, d.ver, d.err = cp, d.ver+1, ""
	return nil
}

// ---- colors ----

// colorOfText reads a theme color: "#rrggbb[aa]" or "$name".
func colorOfText(s string) (uispec.Color, error) {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "$") {
		if len(s) < 2 {
			return uispec.Color{}, errors.New("a reference is written $name")
		}
		return uispec.Ref(s[1:]), nil
	}
	if !strings.HasPrefix(s, "#") {
		s = "#" + s
	}
	c, err := uispec.ParseColor(s)
	if err != nil {
		return uispec.Color{}, errors.New("a color is #rrggbb, #rrggbbaa or $name of a color of the theme")
	}
	return uispec.Color{RGBA: c}, nil
}

// textOfColor is the inverse of colorOfText ("" for none).
func textOfColor(c *uispec.Color) string {
	switch {
	case c == nil:
		return ""
	case c.Ref != "":
		return "$" + c.Ref
	}
	return uispec.FormatColor(c.RGBA)
}

// optColor reads a theme color that may be empty (nil: take it from the base).
func optColor(s string) (*uispec.Color, error) {
	if strings.TrimSpace(s) == "" {
		return nil, nil
	}
	c, err := colorOfText(s)
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func (d *themeDoc) setColor(name, value string) error {
	c, err := colorOfText(value)
	if err != nil {
		d.err = err.Error()
		return err
	}
	if c.Ref != "" {
		d.err = "the colors table holds literals (#rrggbb), not references"
		return errors.New(d.err)
	}
	return d.edit(func(t *uispec.Theme) error {
		if t.Colors == nil {
			t.Colors = map[string]uispec.Color{}
		}
		t.Colors[name] = c
		return nil
	})
}

// addColor adds a color with a unique name ("color", "color2", ...) and returns the name.
func (d *themeDoc) addColor(hex string) (string, error) {
	name := ""
	err := d.edit(func(t *uispec.Theme) error {
		name = uniqueKey("color", func(k string) bool { _, ok := t.Colors[k]; return ok })
		c, err := colorOfText(hex)
		if err != nil {
			return err
		}
		if t.Colors == nil {
			t.Colors = map[string]uispec.Color{}
		}
		t.Colors[name] = c
		return nil
	})
	return name, err
}

// renameColor renames a color and every reference to it in the theme.
func (d *themeDoc) renameColor(from, to string) error {
	to = strings.TrimSpace(to)
	return d.edit(func(t *uispec.Theme) error {
		if to == from {
			return nil
		}
		if _, ok := t.Colors[from]; !ok {
			return fmt.Errorf("no color %q", from)
		}
		if _, ok := t.Colors[to]; ok {
			return fmt.Errorf("there is already a color %q", to)
		}
		t.Colors[to] = t.Colors[from]
		delete(t.Colors, from)
		retarget := func(c *uispec.Color) {
			if c != nil && c.Ref == from {
				c.Ref = to
			}
		}
		for _, st := range t.Styles {
			retarget(st.TextColor)
			for _, b := range st.Boxes {
				retarget(b.Bg)
				retarget(b.Border)
				retarget(b.Text)
				if b.Shadow != nil {
					retarget(&b.Shadow.Color)
				}
			}
		}
		return nil
	})
}

// deleteColor removes a color; it is refused (with the place that uses it)
// when a style still refers to it.
func (d *themeDoc) deleteColor(name string) error {
	return d.edit(func(t *uispec.Theme) error {
		if _, ok := t.Colors[name]; !ok {
			return fmt.Errorf("no color %q", name)
		}
		delete(t.Colors, name)
		return nil // Validate reports a style that still uses it
	})
}

// ---- fonts ----

func (d *themeDoc) setFont(name string, f uispec.FontDef) error {
	return d.edit(func(t *uispec.Theme) error {
		if t.Fonts == nil {
			t.Fonts = map[string]uispec.FontDef{}
		}
		t.Fonts[name] = f
		return nil
	})
}

func (d *themeDoc) addFont() (string, error) {
	name := ""
	err := d.edit(func(t *uispec.Theme) error {
		name = uniqueKey("font", func(k string) bool { _, ok := t.Fonts[k]; return ok })
		if t.Fonts == nil {
			t.Fonts = map[string]uispec.FontDef{}
		}
		t.Fonts[name] = uispec.FontDef{}
		return nil
	})
	return name, err
}

func (d *themeDoc) deleteFont(name string) error {
	return d.edit(func(t *uispec.Theme) error {
		delete(t.Fonts, name)
		if t.DefaultFont == name {
			t.DefaultFont = ""
		}
		return nil
	})
}

func (d *themeDoc) setDefaultFont(name string) error {
	return d.edit(func(t *uispec.Theme) error { t.DefaultFont = name; return nil })
}

// fontFileKind says what a font file is by its name (vector or pixel font).
func fontFileKind(file string) string {
	switch {
	case file == "":
		return "built-in"
	case strings.HasSuffix(strings.ToLower(file), ".pxfont.json"):
		return "pixel font"
	}
	return "vector font"
}

// ---- styles ----

// uniqueKey returns base, base2, base3... the first one taken reports false for.
func uniqueKey(base string, taken func(string) bool) string {
	if !taken(base) {
		return base
	}
	for i := 2; ; i++ {
		if k := base + strconv.Itoa(i); !taken(k) {
			return k
		}
	}
}

// styleKeys lists the style names of the theme, kinds first, sorted.
func styleKeys(t *uispec.Theme) []string {
	keys := make([]string, 0, len(t.Styles))
	for k := range t.Styles {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func (d *themeDoc) addStyle(key string) error {
	key = strings.TrimSpace(key)
	return d.edit(func(t *uispec.Theme) error {
		if !uispec.ValidStyleKey(key) {
			return fmt.Errorf("%q is not a style name: use a node kind (Button) or a kind with a variant (Button.primary)", key)
		}
		if _, ok := t.Styles[key]; ok {
			return fmt.Errorf("there is already a style %s", key)
		}
		if t.Styles == nil {
			t.Styles = map[string]*uispec.Style{}
		}
		t.Styles[key] = &uispec.Style{}
		return nil
	})
}

func (d *themeDoc) deleteStyle(key string) error {
	return d.edit(func(t *uispec.Theme) error {
		if _, ok := t.Styles[key]; !ok {
			return fmt.Errorf("no style %s", key)
		}
		delete(t.Styles, key)
		return nil
	})
}

func (d *themeDoc) renameStyle(from, to string) error {
	to = strings.TrimSpace(to)
	return d.edit(func(t *uispec.Theme) error {
		if to == from {
			return nil
		}
		if !uispec.ValidStyleKey(to) {
			return fmt.Errorf("%q is not a style name", to)
		}
		if _, ok := t.Styles[to]; ok {
			return fmt.Errorf("there is already a style %s", to)
		}
		st, ok := t.Styles[from]
		if !ok {
			return fmt.Errorf("no style %s", from)
		}
		t.Styles[to] = st
		delete(t.Styles, from)
		return nil
	})
}

// setStyleText sets font, font_size or text_color of a style from text.
func (d *themeDoc) setStyleField(key, field, value string) error {
	return d.edit(func(t *uispec.Theme) error {
		st := t.Styles[key]
		if st == nil {
			return fmt.Errorf("no style %s", key)
		}
		switch field {
		case "font":
			st.Font = strings.TrimSpace(value)
		case "font_size":
			v, err := parseNum(emptyZero(value))
			if err != nil {
				return err
			}
			st.FontSize = v
		case "text_color":
			c, err := optColor(value)
			if err != nil {
				return err
			}
			st.TextColor = c
		default:
			return fmt.Errorf("unknown field %s", field)
		}
		return nil
	})
}

func emptyZero(s string) string {
	if strings.TrimSpace(s) == "" {
		return "0"
	}
	return s
}

// addBox adds an (empty) box of the style: a state or a part of the widget.
func (d *themeDoc) addBox(key, box string) error {
	return d.edit(func(t *uispec.Theme) error {
		st := t.Styles[key]
		if st == nil {
			return fmt.Errorf("no style %s", key)
		}
		if st.Boxes == nil {
			st.Boxes = map[string]*uispec.Box{}
		}
		if _, ok := st.Boxes[box]; ok {
			return fmt.Errorf("style %s already has the box %s", key, box)
		}
		st.Boxes[box] = &uispec.Box{}
		return nil // Validate checks the box name
	})
}

func (d *themeDoc) deleteBox(key, box string) error {
	return d.edit(func(t *uispec.Theme) error {
		if st := t.Styles[key]; st != nil {
			delete(st.Boxes, box)
		}
		return nil
	})
}

// setBoxField sets one field of a box from text: bg, border, text (colors,
// empty = inherit), border_w, radius (numbers, empty = inherit), pad (four
// numbers separated by spaces or commas, empty = inherit), image (a project
// path), patch (four whole numbers) and shadow ("color dx dy blur spread",
// empty = none).
func (d *themeDoc) setBoxField(key, box, field, value string) error {
	return d.edit(func(t *uispec.Theme) error {
		st := t.Styles[key]
		if st == nil || st.Boxes[box] == nil {
			return fmt.Errorf("no box %s.%s", key, box)
		}
		b := st.Boxes[box]
		value = strings.TrimSpace(value)
		switch field {
		case "bg", "border", "text":
			c, err := optColor(value)
			if err != nil {
				return err
			}
			switch field {
			case "bg":
				b.Bg = c
			case "border":
				b.Border = c
			default:
				b.Text = c
			}
		case "border_w", "radius":
			var p *float64
			if value != "" {
				v, err := parseNum(value)
				if err != nil {
					return err
				}
				p = &v
			}
			if field == "border_w" {
				b.BorderW = p
			} else {
				b.Radius = p
			}
		case "pad":
			if value == "" {
				b.Pad = nil
				return nil
			}
			v, err := parseNums(value, 4)
			if err != nil {
				return err
			}
			b.Pad = &[4]float64{v[0], v[1], v[2], v[3]}
		case "patch":
			if value == "" {
				b.Patch = nil
				return nil
			}
			v, err := parseNums(value, 4)
			if err != nil {
				return err
			}
			var p [4]int
			for i := range p {
				if v[i] != float64(int(v[i])) {
					return errors.New("patch margins are whole numbers")
				}
				p[i] = int(v[i])
			}
			b.Patch = &p
		case "image":
			b.Image = value
		case "shadow":
			if value == "" {
				b.Shadow = nil
				return nil
			}
			f := strings.Fields(strings.ReplaceAll(value, ",", " "))
			if len(f) != 5 {
				return errors.New("a shadow is: color dx dy blur spread")
			}
			c, err := colorOfText(f[0])
			if err != nil {
				return err
			}
			var n [4]float64
			for i := range n {
				if n[i], err = parseNum(f[i+1]); err != nil {
					return err
				}
			}
			b.Shadow = &uispec.Shadow{Color: c, DX: n[0], DY: n[1], Blur: n[2], Spread: n[3]}
		default:
			return fmt.Errorf("unknown box field %s", field)
		}
		return nil
	})
}

// parseNums reads exactly n numbers separated by spaces or commas.
func parseNums(s string, n int) ([]float64, error) {
	f := strings.Fields(strings.ReplaceAll(s, ",", " "))
	if len(f) != n {
		return nil, fmt.Errorf("expected %d numbers separated by spaces", n)
	}
	out := make([]float64, n)
	for i, x := range f {
		v, err := parseNum(x)
		if err != nil {
			return nil, err
		}
		out[i] = v
	}
	return out, nil
}

// boxFieldText is the text of a box field for its text field.
func boxFieldText(b *uispec.Box, field string) string {
	nums := func(v ...float64) string {
		parts := make([]string, len(v))
		for i, x := range v {
			parts[i] = fmtNum(x)
		}
		return strings.Join(parts, " ")
	}
	switch field {
	case "bg":
		return textOfColor(b.Bg)
	case "border":
		return textOfColor(b.Border)
	case "text":
		return textOfColor(b.Text)
	case "border_w":
		if b.BorderW != nil {
			return fmtNum(*b.BorderW)
		}
	case "radius":
		if b.Radius != nil {
			return fmtNum(*b.Radius)
		}
	case "pad":
		if b.Pad != nil {
			return nums(b.Pad[:]...)
		}
	case "patch":
		if b.Patch != nil {
			return nums(float64(b.Patch[0]), float64(b.Patch[1]), float64(b.Patch[2]), float64(b.Patch[3]))
		}
	case "image":
		return b.Image
	case "shadow":
		if b.Shadow != nil {
			return textOfColor(&b.Shadow.Color) + " " + nums(b.Shadow.DX, b.Shadow.DY, b.Shadow.Blur, b.Shadow.Spread)
		}
	}
	return ""
}

// boxFields are the fields of a box, in display order.
var boxFields = []string{"bg", "border", "border_w", "radius", "pad", "shadow", "text", "image", "patch"}

// ---- documents ----

// themePath is the project path of a theme named name ("" if the name gives no file name).
func themePath(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	stem := safeFileName(name)
	return path.Join(uispec.ThemesDir, stem+projfs.DocExt)
}

// loadThemeDoc reads a theme document for editing.
func (s *Studio) loadThemeDoc(rel string) (*themeDoc, error) {
	if !validThemePath(rel) || rel == "" {
		return nil, errBadThemePath
	}
	data, err := projfs.ReadFile(s.proj.dir, rel, projfs.MaxDocBytes)
	if err != nil {
		return nil, err
	}
	th, err := uispec.ParseTheme(data)
	if err != nil {
		return nil, err
	}
	d := &themeDoc{rel: rel, th: th, fresh: true}
	d.saved = d.data()
	return d, nil
}

// createTheme makes a new theme document from the built-in theme (a starting
// point to change) in game/themes. It refuses a name that is taken, and never
// overwrites a file. It returns the project path.
func (s *Studio) createTheme(name string) (string, error) {
	rel := themePath(name)
	if rel == "" {
		return "", errors.New("enter a name for the theme")
	}
	if s.proj.dir == "" {
		return "", errors.New("this project has no folder, so documents cannot be created")
	}
	if abs := projfs.Resolve(s.proj.dir, rel); abs != "" && projfs.IsRegular(abs) {
		return "", fmt.Errorf("%s already exists", rel)
	}
	if err := projfs.CreateNew(s.proj.dir, rel, append(uispec.DefaultThemeJSON(), '\n')); err != nil { // exclusive: never overwrites
		if errors.Is(err, fs.ErrExist) {
			return "", fmt.Errorf("%s already exists", rel)
		}
		return "", err
	}
	s.refreshProject()
	return rel, nil
}

// saveThemeDoc writes the open theme (validated, atomically by projfs).
func (s *Studio) saveThemeDoc() error {
	d := &s.themeEd
	if !d.open() {
		return errors.New("no theme is open")
	}
	if err := d.th.Validate(); err != nil {
		return err
	}
	data, err := uispec.MarshalTheme(d.th)
	if err != nil {
		return err
	}
	if _, err := uispec.ParseTheme(data); err != nil { // what is written must read back
		return err
	}
	if abs := projfs.Resolve(s.proj.dir, d.rel); abs == "" || !projfs.IsRegular(abs) {
		if !d.allowRecreate {
			d.allowRecreate = true
			return fmt.Errorf("%s was deleted or moved outside the studio: press Save again to create it anew", d.rel)
		}
	}
	d.allowRecreate = false
	if err := projfs.WriteFile(s.proj.dir, d.rel, append(data, '\n')); err != nil {
		return err
	}
	d.saved, d.dirtyOK = data, false
	delete(s.uiInsp.themes, d.rel)
	s.uiVer++ // scenes using the theme look different in the UI view
	return nil
}

// ---- who uses a theme ----

// effectiveTheme is the theme path that applies to node n of scene sc: its own
// or the nearest ancestor's, else the scene's.
func effectiveTheme(sc *scene.Scene, n *scene.Node) string {
	for p := n; p != nil; p = p.Parent {
		if p.UI != nil && p.UI.Theme != "" {
			return p.UI.Theme
		}
	}
	return sc.Theme
}

// openScenes returns the scenes of all open documents (the current one first).
func (s *Studio) openScenes() []*scene.Scene {
	out := []*scene.Scene{s.scene}
	for i, d := range s.docs {
		if i != s.cur && d.scene != nil {
			out = append(out, d.scene)
		}
	}
	return out
}

// themeUsers lists (at most max, plus a count of the rest) the places in the
// open documents that name the theme rel. Documents that are not open are not
// searched: the message says so.
func (s *Studio) themeUsers(rel string, max int) []string {
	var users []string
	for _, sc := range s.openScenes() {
		if sc.Theme == rel {
			users = append(users, sc.Root.Name+" (scene theme)")
		}
		sc.Root.Walk(func(n *scene.Node, _ int) {
			if n.UI != nil && n.UI.Theme == rel {
				users = append(users, n.Name+" ("+string(n.Kind)+")")
			}
		})
	}
	return capUsers(users, max)
}

// variantUsers lists nodes of the open documents that use the variant style key
// ("Button.primary") of the theme rel.
func (s *Studio) variantUsers(rel, key string, max int) []string {
	kind, variant, ok := cutKey(key)
	if !ok {
		return nil
	}
	var users []string
	for _, sc := range s.openScenes() {
		sc.Root.Walk(func(n *scene.Node, _ int) {
			if n.UI != nil && string(n.Kind) == kind && n.UI.Variant == variant && effectiveTheme(sc, n) == rel {
				users = append(users, n.Name)
			}
		})
	}
	return capUsers(users, max)
}

func capUsers(users []string, max int) []string {
	if len(users) > max {
		rest := len(users) - max
		users = append(users[:max:max], fmt.Sprintf("and %d more", rest))
	}
	return users
}

// usersError is the refusal text for a theme or style that is still used.
func usersError(what string, users []string) error {
	return fmt.Errorf("%s is used by %s (documents that are not open were not searched)", what, strings.Join(users, ", "))
}

// deleteStyleChecked deletes a style of the open theme unless a node uses it as its variant.
func (s *Studio) deleteStyleChecked(key string) error {
	d := &s.themeEd
	if u := s.variantUsers(d.rel, key, 5); len(u) > 0 {
		d.err = usersError("style "+key, u).Error()
		return errors.New(d.err)
	}
	return d.deleteStyle(key)
}

// renameStyleChecked renames a style of the open theme unless a node uses it as its variant.
func (s *Studio) renameStyleChecked(from, to string) error {
	d := &s.themeEd
	if u := s.variantUsers(d.rel, from, 5); len(u) > 0 {
		d.err = usersError("style "+from, u).Error()
		return errors.New(d.err)
	}
	return d.renameStyle(from, to)
}

// deleteThemeFile removes a theme document from the project; refused while a
// scene or node uses it or the open copy has unsaved edits.
func (s *Studio) deleteThemeFile(rel string) error {
	if !project.ValidThemeRef(rel) {
		return errBadThemePath
	}
	if u := s.themeUsers(rel, 5); len(u) > 0 {
		return usersError(rel, u)
	}
	if s.themeEd.open() && s.themeEd.rel == rel && s.themeEd.dirty() {
		return fmt.Errorf("%s is open with unsaved changes: save or revert it first", rel)
	}
	r, err := projfs.OpenDir(s.proj.dir)
	if err != nil {
		return err
	}
	defer r.Close()
	if err := r.Remove(rel); err != nil {
		return err
	}
	if s.themeEd.rel == rel {
		s.themeEd = themeDoc{}
	}
	s.refreshProject()
	return nil
}

// renameThemeFile renames a theme document (same folder rules as a new one);
// refused while it is used, and never replaces a file.
func (s *Studio) renameThemeFile(rel, name string) (string, error) {
	if !project.ValidThemeRef(rel) {
		return "", errBadThemePath
	}
	to := themePath(name)
	if to == "" {
		return "", errors.New("enter a name for the theme")
	}
	if to == rel {
		return rel, nil
	}
	if u := s.themeUsers(rel, 5); len(u) > 0 {
		return "", usersError(rel, u)
	}
	if s.themeEd.open() && s.themeEd.rel == rel && s.themeEd.dirty() {
		return "", fmt.Errorf("%s is open with unsaved changes: save or revert it first", rel)
	}
	r, err := projfs.OpenDir(s.proj.dir)
	if err != nil {
		return "", err
	}
	defer r.Close()
	if err := r.Rename(rel, to); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return "", fmt.Errorf("%s already exists", to)
		}
		return "", err
	}
	if s.themeEd.rel == rel {
		s.themeEd.rel = to
	}
	s.refreshProject()
	return to, nil
}
