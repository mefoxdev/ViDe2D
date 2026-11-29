package studio

import (
	"image"
	"image/color"
	"path"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/vide2d/vide-studio/internal/ui"
)

// The context menu of a theme file in the Project panel: Open, Rename and
// Delete. Both refuse while a scene or node of an open document uses the theme
// (themeUsers). Delete asks to be clicked twice.

type projCtxState struct {
	open, fresh bool
	at          image.Point
	rel         string
	renaming    bool
	name        string
	armed       bool // Delete was clicked once
}

const projCtxNameID = "projctx-rename"

func (s *Studio) projContextMenu() {
	u, c := s.ui, &s.projCtx
	if !c.open {
		return
	}
	w, h := 220, 3*menuRowH+8
	if c.renaming {
		h = 2*menuRowH + 12
	}
	box := image.Rect(c.at.X, c.at.Y, c.at.X+w, c.at.Y+h)
	if box.Max.X > s.w-4 {
		box = box.Add(image.Pt(s.w-4-box.Max.X, 0))
	}
	if box.Max.Y > s.h-4 {
		box = box.Add(image.Pt(0, s.h-4-box.Max.Y))
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) || ((u.Pressed || u.RightPressed) && !c.fresh && !u.Hover(box)) {
		*c = projCtxState{}
		return
	}
	u.Emit(func(d *ebiten.Image) {
		ui.FillRect(d, box, color.RGBA{0x2e, 0x32, 0x3c, 0xff})
		ui.StrokeRect(d, box, u.Theme.Accent)
	})
	if c.renaming {
		u.Text(image.Rect(box.Min.X+8, box.Min.Y+4, box.Max.X-4, box.Min.Y+4+menuRowH), "New name, then Enter:", u.Theme.TextDim)
		fr := image.Rect(box.Min.X+8, box.Min.Y+4+menuRowH, box.Max.X-8, box.Min.Y+4+menuRowH+26)
		if v, ok := u.Field(projCtxNameID, fr, c.name, false); ok {
			if to, err := s.renameThemeFile(c.rel, v); err != nil {
				s.Logf("Cannot rename %s: %v", path.Base(c.rel), err)
			} else if to != c.rel {
				s.Logf("Renamed %s to %s", c.rel, to)
			}
			*c = projCtxState{}
		} else if !u.Focused() && !c.fresh {
			*c = projCtxState{} // Escape in the field
		}
		return
	}
	del := "Delete…"
	if c.armed {
		del = "Click again to delete"
	}
	entries := []struct {
		label string
		act   func()
	}{
		{"Open in Theme panel", func() { s.openTheme(c.rel); *c = projCtxState{} }},
		{"Rename…", func() {
			c.renaming, c.name, c.fresh = true, strings.TrimSuffix(path.Base(c.rel), ".vide.json"), true
			u.FocusField(projCtxNameID, c.name)
		}},
		{del, func() {
			if !c.armed {
				c.armed = true
				return
			}
			if err := s.deleteThemeFile(c.rel); err != nil {
				s.Logf("Cannot delete %s: %v", c.rel, err)
			} else {
				s.Logf("Deleted %s", c.rel)
			}
			*c = projCtxState{}
		}},
	}
	y := box.Min.Y + 4
	for _, e := range entries {
		r := image.Rect(box.Min.X+2, y, box.Max.X-2, y+menuRowH)
		y += menuRowH
		hover := u.Hover(r)
		if hover {
			u.Fill(r, u.Theme.ButtonHover)
		}
		u.Text(image.Rect(r.Min.X+8, r.Min.Y, r.Max.X-4, r.Max.Y), e.label, u.Theme.Text)
		if hover && u.Pressed && !c.fresh {
			e.act()
			return
		}
	}
}
