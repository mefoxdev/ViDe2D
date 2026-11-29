package studio

import (
	"fmt"
	"image"
	"image/color"
	"strconv"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/vide2d/vide-studio/internal/ui"
	"github.com/vide2d/vide-studio/internal/vimg"
)

// ---- timeline (frames) and animations ----

func (s *Studio) vimgTimeline(l vimgLayout) {
	u, v := s.ui, &s.vimg
	d := v.ed.Doc
	u.Fill(l.timeline, u.Theme.Panel)
	u.Fill(image.Rect(l.timeline.Min.X, l.timeline.Min.Y, l.timeline.Max.X, l.timeline.Min.Y+1), u.Theme.Border)
	u.Fill(image.Rect(l.anims.Min.X, l.anims.Min.Y, l.anims.Min.X+1, l.anims.Max.Y), u.Theme.Border)

	x, y := l.frames.Min.X+6, l.frames.Min.Y+5
	b := func(label string, w int, en bool) bool {
		br := image.Rect(x, y, x+w, y+vimgBtnH)
		x += w + 4
		return u.Button(br, label, en)
	}
	if b("+ Frame", 66, len(d.Frames) < vimg.MaxFrames) {
		s.addFrame()
	}
	if b("Dup", 44, len(d.Frames) < vimg.MaxFrames) {
		s.dupFrame()
	}
	if b("Del", 44, len(d.Frames) > 1) {
		s.deleteFrame()
	}
	label := "Play"
	if v.playing {
		label = "Pause"
	}
	if b(label, 56, true) {
		s.vimgTogglePlay()
	}
	x += 6
	if t, ok := u.Field(fmt.Sprintf("vimg.fname.%d", v.frame), image.Rect(x, y, x+130, y+vimgBtnH), d.Frames[v.frame].Name, false); ok {
		s.vimgFail(v.ed.RenameFrame(v.frame, strings.TrimSpace(t)))
	}
	x += 138
	if x < l.frames.Max.X-60 {
		u.Text(image.Rect(x, y, l.frames.Max.X-4, y+vimgBtnH),
			u.FitText(fmt.Sprintf("frame %d of %d, %d layers", v.frame, len(d.Frames), len(d.Frames[v.frame].Layers)), float64(l.frames.Max.X-4-x)), u.Theme.TextDim)
	}

	// frame strip
	strip := image.Rect(l.frames.Min.X+4, y+vimgBtnH+6, l.frames.Max.X-4, l.frames.Max.Y-4)
	total := len(d.Frames) * (vimgCell + 4)
	if u.Hover(strip) && u.Wheel != 0 {
		v.frameScroll -= int(u.Wheel * 60)
	}
	if sx := v.frame * (vimgCell + 4); sx < v.frameScroll {
		v.frameScroll = sx
	} else if sx+vimgCell+4 > v.frameScroll+strip.Dx() {
		v.frameScroll = sx + vimgCell + 4 - strip.Dx()
	}
	v.frameScroll = min(max(v.frameScroll, 0), max(0, total-strip.Dx()))
	pf := -1
	if v.playing || v.playMs > 0 {
		pf = v.previewFrame()
	}
	var inAnim map[int]bool
	if v.animSel >= 0 && v.animSel < len(d.Anims) {
		inAnim = map[int]bool{}
		for _, f := range d.Anims[v.animSel].Frames {
			inAnim[f] = true
		}
	}
	for i, f := range d.Frames {
		cell := image.Rect(strip.Min.X+i*(vimgCell+4)-v.frameScroll, strip.Min.Y, strip.Min.X+i*(vimgCell+4)-v.frameScroll+vimgCell, strip.Min.Y+vimgCell)
		if cell.Max.X <= strip.Min.X || cell.Min.X >= strip.Max.X {
			continue
		}
		hover := u.Hover(cell) && u.Hover(strip)
		if hover && u.Pressed {
			v.stopPlay()
			v.selectFrame(i)
		}
		sel, play, ina := i == v.frame, i == pf, inAnim[i]
		lbl1, lbl2 := strconv.Itoa(i), u.FitText(f.Name, float64(vimgCell-8))
		u.Emit(func(dst *ebiten.Image) {
			sub := dst.SubImage(strip).(*ebiten.Image)
			fill := u.Theme.Bg
			if hover {
				fill = u.Theme.PanelHead
			}
			ui.FillRect(sub, cell, fill)
			bc := u.Theme.Border
			if sel {
				bc = u.Theme.Accent
			}
			ui.StrokeRect(sub, cell, bc)
			if sel {
				ui.StrokeRect(sub, cell.Inset(1), bc)
			}
			if play {
				ui.FillRect(sub, image.Rect(cell.Min.X, cell.Max.Y-4, cell.Max.X, cell.Max.Y), color.RGBA{0x5c, 0xc9, 0x6b, 0xff})
			} else if ina {
				ui.FillRect(sub, image.Rect(cell.Min.X, cell.Max.Y-4, cell.Max.X, cell.Max.Y), color.RGBA{0xe5, 0xa2, 0x4b, 0xff})
			}
			u.DrawText(sub, lbl1, float64(cell.Min.X+6), float64(cell.Min.Y+4), u.Theme.Text)
			u.DrawText(sub, lbl2, float64(cell.Min.X+4), float64(cell.Min.Y+24), u.Theme.TextDim)
		})
	}
	s.vimgAnims(l.anims)
}

func (s *Studio) vimgAnims(r image.Rectangle) {
	u, v := s.ui, &s.vimg
	d := v.ed.Doc
	x0 := r.Min.X + 8
	u.Text(image.Rect(x0, r.Min.Y+2, r.Max.X, r.Min.Y+20), fmt.Sprintf("Animations (%d/%d)", len(d.Anims), vimg.MaxAnims), u.Theme.TextDim)
	list := image.Rect(x0, r.Min.Y+22, r.Max.X-8, r.Min.Y+22+vimgAnimRows*vimgAnimRowH)
	if u.Hover(list) && u.Wheel != 0 {
		v.animScroll -= int(u.Wheel)
	}
	v.animScroll = min(max(v.animScroll, 0), max(0, len(d.Anims)-vimgAnimRows))
	for k := 0; k < vimgAnimRows; k++ {
		i := v.animScroll + k
		if i >= len(d.Anims) {
			break
		}
		a := d.Anims[i]
		row := image.Rect(list.Min.X, list.Min.Y+k*vimgAnimRowH, list.Max.X, list.Min.Y+(k+1)*vimgAnimRowH)
		hover := u.Hover(row)
		if hover && u.Pressed {
			v.selectAnim(i)
		}
		sel := i == v.animSel
		txt := u.FitText(fmt.Sprintf("%s  %d ms, %d steps", a.Name, a.DurationMs, len(a.Frames)), float64(row.Dx()-10))
		u.Emit(func(dst *ebiten.Image) {
			switch {
			case sel:
				ui.FillRect(dst, row, color.RGBA{0x2f, 0x4a, 0x6e, 0xff})
			case hover:
				ui.FillRect(dst, row, u.Theme.PanelHead)
			}
			u.DrawText(dst, txt, float64(row.Min.X+6), float64(row.Min.Y+(row.Dy()-ui.FontSize)/2-1), u.Theme.Text)
		})
	}
	if v.animFormFor == -2 {
		v.animName, v.animMs, v.animSeq, v.animFormFor = "anim", vimg.DefaultMs, "0", -1
	}
	y := list.Max.Y + 6
	if t, ok := u.Field("vimg.an.name", image.Rect(x0, y, x0+120, y+vimgFieldH), v.animName, false); ok {
		v.animName = strings.TrimSpace(t)
	}
	u.Text(image.Rect(x0+126, y, x0+150, y+vimgFieldH), "ms", u.Theme.TextDim)
	if t, ok := u.Field("vimg.an.ms", image.Rect(x0+150, y, x0+206, y+vimgFieldH), strconv.Itoa(v.animMs), true); ok {
		if n, err := strconv.Atoi(strings.TrimSpace(t)); err == nil {
			v.animMs = n
		}
	}
	if u.Button(image.Rect(x0+212, y, x0+292, y+vimgFieldH), "All frames", true) {
		fs := make([]int, len(d.Frames))
		for i := range fs {
			fs[i] = i
		}
		v.animSeq = formatSeq(fs)
	}
	y += vimgFieldH + 4
	u.Text(image.Rect(x0, y, x0+34, y+vimgFieldH), "steps", u.Theme.TextDim)
	if t, ok := u.Field("vimg.an.seq", image.Rect(x0+38, y, r.Max.X-8, y+vimgFieldH), v.animSeq, false); ok {
		v.animSeq = t
	}
	y += vimgFieldH + 4
	form := func() (vimg.Anim, bool) {
		seq, err := parseSeq(v.animSeq)
		if err != nil {
			s.Logf("Vimg: animation steps: %v", err)
			return vimg.Anim{}, false
		}
		return vimg.Anim{Name: v.animName, DurationMs: v.animMs, Frames: seq}, true
	}
	x := x0
	b := func(label string, w int, en bool) bool {
		br := image.Rect(x, y, x+w, y+vimgBtnH)
		x += w + 4
		return u.Button(br, label, en)
	}
	if b("Add", 50, len(d.Anims) < vimg.MaxAnims) {
		if v.animName == "" {
			v.animName = fmt.Sprintf("anim%d", len(d.Anims)+1)
		}
		if a, ok := form(); ok {
			if err := v.ed.AddAnim(a); err != nil {
				s.vimgFail(err)
			} else {
				v.selectAnim(len(d.Anims) - 1)
			}
		}
	}
	if b("Update", 62, v.animSel >= 0) {
		if a, ok := form(); ok {
			if err := v.ed.UpdateAnim(v.animSel, a); err != nil {
				s.vimgFail(err)
			} else {
				v.selectAnim(v.animSel)
			}
		}
	}
	if b("Del", 44, v.animSel >= 0) {
		s.vimgFail(v.ed.RemoveAnim(v.animSel))
		v.animSel = -1
		v.stopPlay()
		v.clamp()
	}
	if b("New from all", 100, len(d.Anims) < vimg.MaxAnims) {
		fs := make([]int, len(d.Frames))
		for i := range fs {
			fs[i] = i
		}
		a := vimg.Anim{Name: fmt.Sprintf("Animation %d", len(d.Anims)+1), DurationMs: vimg.DefaultMs, Frames: fs}
		if err := v.ed.AddAnim(a); err != nil {
			s.vimgFail(err)
		} else {
			v.selectAnim(len(d.Anims) - 1)
		}
	}
}
