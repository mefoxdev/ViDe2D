package studio

import (
	"fmt"
	"image"
	"image/color"
	"strconv"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/vide2d/vide-studio/internal/ui"
	"github.com/vide2d/vide-studio/internal/vimg"
)

// ---- side column: preview, palette with color picker, layers ----

const (
	pickerSquare = 150
	pickerBarW   = 20
)

func (s *Studio) vimgSide(r image.Rectangle) {
	u, v := s.ui, &s.vimg
	d := v.ed.Doc
	u.Fill(r, u.Theme.Panel)
	u.Fill(image.Rect(r.Min.X, r.Min.Y, r.Min.X+1, r.Max.Y), u.Theme.Border)
	if u.Hover(r) && u.Wheel != 0 && !u.Shift && !ebiten.IsKeyPressed(ebiten.KeyControl) {
		v.sideScroll -= int(u.Wheel * 40)
	}
	col := newVimgCol(r, v.sideScroll)
	title := func(t string) {
		if rr, ok := col.next(18); ok {
			u.Text(rr, t, u.Theme.TextDim)
		}
	}

	// preview
	what := "all frames"
	if v.animSel >= 0 && v.animSel < len(d.Anims) {
		what = d.Anims[v.animSel].Name
	}
	title(fmt.Sprintf("Preview: %s, frame %d", what, v.previewFrame()))
	if box, ok := col.next(vimgPreviewH); ok {
		img := v.tex.prev.get(d, v.previewFrame())
		k := max(min(box.Dx()/d.W, box.Dy()/d.H), 1)
		pr := image.Rect(0, 0, d.W*k, d.H*k).Add(image.Pt(box.Min.X+(box.Dx()-d.W*k)/2, box.Min.Y+(box.Dy()-d.H*k)/2))
		tile := v.tex.checker()
		u.Emit(func(dst *ebiten.Image) {
			ui.FillRect(dst, box, color.RGBA{0x16, 0x17, 0x1c, 0xff})
			vis := pr.Intersect(box)
			if vis.Empty() {
				return
			}
			clip := dst.SubImage(vis).(*ebiten.Image)
			for ty := pr.Min.Y; ty < vis.Max.Y; ty += vimgCheckTile {
				for tx := pr.Min.X; tx < vis.Max.X; tx += vimgCheckTile {
					op := &ebiten.DrawImageOptions{}
					op.GeoM.Translate(float64(tx), float64(ty))
					clip.DrawImage(tile, op)
				}
			}
			op := &ebiten.DrawImageOptions{Filter: ebiten.FilterNearest}
			op.GeoM.Scale(float64(k), float64(k))
			op.GeoM.Translate(float64(pr.Min.X), float64(pr.Min.Y))
			clip.DrawImage(img, op)
			ui.StrokeRect(dst.SubImage(box).(*ebiten.Image), box, u.Theme.Border)
		})
	}

	s.vimgPalette(col, title)

	// layers of the current frame
	col.y += 6
	title(fmt.Sprintf("Layers of frame %d (top first)", v.frame))
	ls := v.layers()
	for i := len(ls) - 1; i >= 0; i-- {
		rr, ok := col.next(vimgRowH)
		if !ok {
			continue
		}
		l := ls[i]
		eye := image.Rect(rr.Min.X+4, rr.Min.Y+5, rr.Min.X+18, rr.Min.Y+19)
		hover := u.Hover(rr)
		if hover && u.Pressed {
			if u.Hover(eye) {
				s.vimgFail(v.ed.SetLayerVisible(v.frame, i, !l.Visible))
			} else {
				v.selectLayer(i)
			}
		}
		sel, visible, name := i == v.layer, l.Visible, l.Name
		if l.Opacity < 255 {
			name += fmt.Sprintf("  %d", l.Opacity)
		}
		name = u.FitText(name, float64(rr.Dx()-30))
		u.Emit(func(dst *ebiten.Image) {
			switch {
			case sel:
				ui.FillRect(dst, rr, color.RGBA{0x2f, 0x4a, 0x6e, 0xff})
			case hover:
				ui.FillRect(dst, rr, u.Theme.PanelHead)
			}
			if visible {
				ui.FillRect(dst, eye, u.Theme.Accent)
			} else {
				ui.StrokeRect(dst, eye, u.Theme.TextDim)
			}
			tc := u.Theme.Text
			if !visible {
				tc = u.Theme.TextDim
			}
			u.DrawText(dst, name, float64(rr.Min.X+24), float64(rr.Min.Y+(rr.Dy()-ui.FontSize)/2-1), tc)
		})
	}
	if rr, ok := col.next(vimgBtnH); ok {
		x := rr.Min.X
		b := func(label string, en bool) bool {
			br := image.Rect(x, rr.Min.Y, x+46, rr.Max.Y)
			x += 49
			return u.Button(br, label, en)
		}
		if b("Add", len(ls) < vimg.MaxLayers) {
			s.addLayer()
		}
		if b("Del", len(ls) > 1) {
			s.deleteLayer()
		}
		if b("Up", v.layer < len(ls)-1) {
			if err := v.ed.MoveLayer(v.frame, v.layer, v.layer+1); err == nil {
				v.layer++
			}
		}
		if b("Down", v.layer > 0) {
			if err := v.ed.MoveLayer(v.frame, v.layer, v.layer-1); err == nil {
				v.layer--
			}
		}
	}
	cur := v.layers()[v.layer]
	if rr, ok := col.next(vimgFieldH); ok {
		u.Text(image.Rect(rr.Min.X, rr.Min.Y, rr.Min.X+46, rr.Max.Y), "Name", u.Theme.TextDim)
		id := fmt.Sprintf("vimg.lname.%d.%d", v.frame, v.layer)
		if t, ok := u.Field(id, image.Rect(rr.Min.X+48, rr.Min.Y, rr.Max.X, rr.Max.Y), cur.Name, false); ok {
			s.vimgFail(v.ed.RenameLayer(v.frame, v.layer, strings.TrimSpace(t)))
		}
	}
	if rr, ok := col.next(vimgFieldH); ok {
		u.Text(image.Rect(rr.Min.X, rr.Min.Y, rr.Min.X+60, rr.Max.Y), "Opacity", u.Theme.TextDim)
		id := fmt.Sprintf("vimg.lop.%d.%d", v.frame, v.layer)
		if t, ok := u.Field(id, image.Rect(rr.Min.X+62, rr.Min.Y, rr.Min.X+62+56, rr.Max.Y), strconv.Itoa(cur.Opacity), true); ok {
			if n, err := strconv.Atoi(strings.TrimSpace(t)); err == nil {
				s.vimgFail(v.ed.SetLayerOpacity(v.frame, v.layer, min(max(n, 0), 255)))
			}
		}
		u.Text(image.Rect(rr.Min.X+124, rr.Min.Y, rr.Max.X, rr.Max.Y), "0..255", u.Theme.TextDim)
	}
	v.sideScroll = col.finish(u, v.sideScroll)
}

// vimgPalette draws the current color, the HSV + alpha picker and the palette.
func (s *Studio) vimgPalette(col *vimgCol, title func(string)) {
	u, v := s.ui, &s.vimg
	d := v.ed.Doc
	title(fmt.Sprintf("Color (index %d), palette %d/%d", v.color, len(d.Palette), vimg.MaxPalette))

	// hex field with the picker's preview swatch
	if rr, ok := col.next(vimgFieldH); ok {
		sw := image.Rect(rr.Min.X, rr.Min.Y, rr.Min.X+26, rr.Max.Y)
		pc := v.picker.RGBA()
		u.Emit(func(dst *ebiten.Image) { vimgSwatchDraw(dst, sw, pc, false) })
		u.Text(image.Rect(sw.Max.X+6, rr.Min.Y, sw.Max.X+34, rr.Max.Y), "Hex", u.Theme.TextDim)
		if t, ok := u.Field("vimg.hex", image.Rect(sw.Max.X+38, rr.Min.Y, sw.Max.X+38+110, rr.Max.Y), v.pickerHex, false); ok {
			v.setHex(t)
			s.vimgFail(v.commitPicker())
		}
	}
	// saturation/value square, hue bar
	if rr, ok := col.next(pickerSquare); ok {
		sq := image.Rect(rr.Min.X, rr.Min.Y, rr.Min.X+pickerSquare, rr.Min.Y+pickerSquare)
		hb := image.Rect(sq.Max.X+8, sq.Min.Y, sq.Max.X+8+pickerBarW, sq.Max.Y)
		if u.Pressed && v.pickerDrag == 0 {
			switch {
			case u.Hover(sq):
				v.pickerDrag = 1
			case u.Hover(hb):
				v.pickerDrag = 2
			}
		}
		fx := float64(u.MX-sq.Min.X) / pickerSquare
		fy := float64(u.MY-sq.Min.Y) / pickerSquare
		switch v.pickerDrag {
		case 1:
			if u.Down {
				v.picker.SetSV(fx, fy)
				v.syncHex()
			}
		case 2:
			if u.Down {
				v.picker.SetHue(fy)
				v.syncHex()
			}
		}
		if v.pickerDrag != 0 && v.pickerDrag != 3 && !u.Down {
			v.pickerDrag = 0
			s.vimgFail(v.commitPicker())
		}
		sv := v.tex.svSquare(v.picker.H)
		hue := v.tex.hueBar()
		ps, pvv, ph := v.picker.S, v.picker.V, v.picker.H
		u.Emit(func(dst *ebiten.Image) {
			op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
			op.GeoM.Scale(float64(sq.Dx())/pickerRes, float64(sq.Dy())/pickerRes)
			op.GeoM.Translate(float64(sq.Min.X), float64(sq.Min.Y))
			dst.DrawImage(sv, op)
			mx, my := sq.Min.X+int(ps*float64(sq.Dx()-1)), sq.Min.Y+int((1-pvv)*float64(sq.Dy()-1))
			ui.StrokeRect(dst, image.Rect(mx-4, my-4, mx+5, my+5), color.RGBA{0, 0, 0, 255})
			ui.StrokeRect(dst, image.Rect(mx-3, my-3, mx+4, my+4), color.RGBA{255, 255, 255, 255})
			op = &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
			op.GeoM.Scale(float64(hb.Dx()), float64(hb.Dy())/64)
			op.GeoM.Translate(float64(hb.Min.X), float64(hb.Min.Y))
			dst.DrawImage(hue, op)
			y := hb.Min.Y + int(ph*float64(hb.Dy()-1))
			ui.FillRect(dst, image.Rect(hb.Min.X-2, y-1, hb.Max.X+2, y+2), color.RGBA{0, 0, 0, 255})
			ui.FillRect(dst, image.Rect(hb.Min.X-2, y, hb.Max.X+2, y+1), color.RGBA{255, 255, 255, 255})
		})
	}
	// alpha slider
	if rr, ok := col.next(vimgFieldH); ok {
		tr := image.Rect(rr.Min.X+44, rr.Min.Y+4, rr.Max.X-4, rr.Max.Y-4)
		if u.Pressed && v.pickerDrag == 0 && u.Hover(rr) {
			v.pickerDrag = 3
		}
		if v.pickerDrag == 3 {
			if u.Down {
				a := float64(u.MX-tr.Min.X) / float64(max(tr.Dx(), 1))
				v.picker.Alpha = uint8(min(max(a, 0), 1)*255 + 0.5)
				v.syncHex()
			} else {
				v.pickerDrag = 0
				s.vimgFail(v.commitPicker())
			}
		}
		u.Text(image.Rect(rr.Min.X, rr.Min.Y, rr.Min.X+44, rr.Max.Y), fmt.Sprintf("A %d", v.picker.Alpha), u.Theme.TextDim)
		a := int(v.picker.Alpha)
		pc := v.picker.RGBA()
		u.Emit(func(dst *ebiten.Image) {
			ui.FillRect(dst, tr, color.RGBA{0x16, 0x17, 0x1c, 0xff})
			w := tr.Dx() * a / 255
			ui.FillRect(dst, image.Rect(tr.Min.X, tr.Min.Y, tr.Min.X+w, tr.Max.Y), color.RGBA{pc.R, pc.G, pc.B, 0xff})
			ui.FillRect(dst, image.Rect(tr.Min.X+w-1, rr.Min.Y+1, tr.Min.X+w+2, rr.Max.Y-1), color.RGBA{255, 255, 255, 255})
			ui.StrokeRect(dst, tr, u.Theme.Border)
		})
	}
	// set / remove the selected palette entry
	if rr, ok := col.next(vimgBtnH); ok {
		if u.Button(image.Rect(rr.Min.X, rr.Min.Y, rr.Min.X+100, rr.Max.Y), "Set entry", true) {
			s.vimgFail(v.ed.SetColor(v.color, v.picker.RGBA()))
			v.cancelPicker()
		}
		if u.Hover(image.Rect(rr.Min.X, rr.Min.Y, rr.Min.X+100, rr.Max.Y)) {
			v.tip = "Set entry: gives the selected palette entry the picker's color; every pixel using the index changes with it."
		}
		if u.Button(image.Rect(rr.Min.X+106, rr.Min.Y, rr.Min.X+170, rr.Max.Y), "Remove", len(d.Palette) > 1) {
			s.vimgFail(v.ed.RemoveColor(v.color))
			v.clamp()
			v.cancelPicker()
		}
	}
	// palette swatches
	cols := max((col.view.Dx()-18)/(vimgSwatch+2), 1)
	for i, c := range d.Palette {
		cx, cy := i%cols, i/cols
		sw := image.Rect(col.view.Min.X+6+cx*(vimgSwatch+2), col.y+cy*(vimgSwatch+2), col.view.Min.X+6+cx*(vimgSwatch+2)+vimgSwatch, col.y+cy*(vimgSwatch+2)+vimgSwatch)
		if !col.visible(sw) {
			continue
		}
		if u.Hover(sw) {
			v.tip = fmt.Sprintf("%d: %s", i, vimg.FormatColor(c))
			if u.Pressed {
				v.selectColor(i)
			}
		}
		sel := i == v.color
		u.Emit(func(dst *ebiten.Image) {
			vimgSwatchDraw(dst, sw, c, sel)
		})
	}
	col.y += ((len(d.Palette)+cols-1)/cols)*(vimgSwatch+2) + 4
}

// vimgSwatchDraw draws a color over a checkerboard, so alpha is visible.
func vimgSwatchDraw(dst *ebiten.Image, sw image.Rectangle, c color.NRGBA, selected bool) {
	ui.FillRect(dst, sw, vimgCheckA)
	h := sw.Dx() / 2
	ui.FillRect(dst, image.Rect(sw.Min.X+h, sw.Min.Y, sw.Max.X, sw.Min.Y+h), vimgCheckB)
	ui.FillRect(dst, image.Rect(sw.Min.X, sw.Min.Y+h, sw.Min.X+h, sw.Max.Y), vimgCheckB)
	a := uint32(c.A)
	ui.FillRect(dst, sw, color.RGBA{uint8(uint32(c.R) * a / 255), uint8(uint32(c.G) * a / 255), uint8(uint32(c.B) * a / 255), c.A})
	if selected {
		ui.StrokeRect(dst, sw.Inset(-1), color.RGBA{0xff, 0xff, 0xff, 0xff})
	}
}

func (s *Studio) vimgTogglePlay() {
	v := &s.vimg
	if v.playing {
		v.playing = false
		return
	}
	v.playAnim, v.playAnimName = v.animSel, v.animSelName
	v.togglePlay(time.Now())
}
