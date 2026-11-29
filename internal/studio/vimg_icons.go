package studio

import (
	"image"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/vide2d/vide-studio/internal/vimg"
)

// Icons for the tool grid: 14x14 pixel bitmaps drawn in code (no icon font).
// They are built once from a few primitives, kept as white-on-transparent
// images and drawn at 2x with nearest-neighbor, tinted by the button state.

const vimgIconSize = 14

type iconPainter struct {
	px [vimgIconSize][vimgIconSize]bool
}

func (p *iconPainter) set(x, y int) {
	if x >= 0 && y >= 0 && x < vimgIconSize && y < vimgIconSize {
		p.px[y][x] = true
	}
}
func (p *iconPainter) line(x0, y0, x1, y1 int) { vimg.Line(x0, y0, x1, y1, p.set) }
func (p *iconPainter) rect(x0, y0, x1, y1 int, filled bool) {
	if filled {
		vimg.FillRect(x0, y0, x1, y1, p.set)
	} else {
		vimg.Rect(x0, y0, x1, y1, p.set)
	}
}
func (p *iconPainter) oval(x0, y0, x1, y1 int, filled bool) {
	if filled {
		vimg.FillEllipse(x0, y0, x1, y1, p.set)
	} else {
		vimg.Ellipse(x0, y0, x1, y1, p.set)
	}
}

// dashed draws the outline of a rectangle as short dashes (a selection).
func (p *iconPainter) dashedRect(x0, y0, x1, y1 int) {
	vimg.Rect(x0, y0, x1, y1, func(x, y int) {
		if (x+y)%3 != 2 {
			p.set(x, y)
		}
	})
}
func (p *iconPainter) dashedOval(x0, y0, x1, y1 int) {
	vimg.Ellipse(x0, y0, x1, y1, func(x, y int) {
		if (x+y)%3 != 2 {
			p.set(x, y)
		}
	})
}

type vimgIcon int

const (
	iconClearSel vimgIcon = iota + vimgIcon(numVimgTools)
	iconCrop
	iconFilled
	iconCenter
	numVimgIcons
)

func buildIcon(i vimgIcon) *iconPainter {
	p := &iconPainter{}
	switch i {
	case vimgIcon(toolPencil):
		p.line(11, 1, 12, 2)
		p.line(10, 2, 11, 3)
		p.line(9, 3, 10, 4)
		p.line(8, 4, 9, 5)
		p.line(2, 10, 8, 4)
		p.line(3, 11, 9, 5)
		p.line(2, 11, 1, 12)
		p.set(1, 12)
		p.set(2, 12)
		p.set(1, 11)
		p.line(10, 1, 12, 3)
	case vimgIcon(toolEraser):
		p.line(7, 2, 12, 7)
		p.line(2, 7, 7, 2)
		p.line(2, 7, 6, 11)
		p.line(6, 11, 12, 7)
		p.line(4, 5, 9, 10)
		p.line(2, 12, 11, 12)
	case vimgIcon(toolFill):
		p.line(3, 6, 7, 2)
		p.line(7, 2, 11, 6)
		p.line(11, 6, 7, 10)
		p.line(7, 10, 3, 6)
		p.line(2, 6, 12, 6)
		p.line(4, 5, 3, 3)
		p.line(3, 3, 5, 1)
		p.rect(12, 8, 12, 10, true)
		p.set(11, 11)
		p.set(13, 11)
		p.rect(11, 12, 13, 12, true)
	case vimgIcon(toolPick):
		p.line(12, 1, 13, 2)
		p.line(10, 2, 12, 4)
		p.line(9, 3, 11, 5)
		p.line(9, 5, 4, 10)
		p.line(8, 6, 3, 11)
		p.line(4, 10, 2, 12)
		p.set(2, 12)
		p.set(1, 12)
	case vimgIcon(toolLine):
		p.line(1, 12, 12, 1)
		p.line(2, 12, 12, 2)
	case vimgIcon(toolRect):
		p.rect(2, 3, 11, 10, false)
		p.rect(3, 4, 10, 9, false)
	case vimgIcon(toolEllipse):
		p.oval(1, 2, 12, 11, false)
		p.oval(2, 3, 11, 10, false)
	case vimgIcon(toolSelRect):
		p.dashedRect(1, 2, 12, 11)
		p.dashedRect(2, 3, 11, 10)
	case vimgIcon(toolSelEllipse):
		p.dashedOval(0, 1, 13, 12)
		p.dashedOval(1, 2, 12, 11)
	case vimgIcon(toolWand):
		p.line(2, 12, 9, 5)
		p.line(3, 12, 10, 5)
		p.line(10, 0, 10, 4)
		p.line(8, 2, 12, 2)
		p.line(12, 6, 12, 8)
		p.line(11, 7, 13, 7)
		p.set(5, 2)
		p.set(4, 3)
		p.set(5, 3)
		p.set(6, 3)
		p.set(5, 4)
	case vimgIcon(toolSelColor):
		p.dashedRect(1, 1, 12, 12)
		p.rect(3, 3, 5, 5, true)
		p.rect(8, 3, 10, 5, true)
		p.rect(3, 8, 5, 10, true)
		p.rect(8, 8, 10, 10, true)
	case vimgIcon(toolMoveSel):
		p.line(7, 0, 7, 13)
		p.line(0, 7, 13, 7)
		p.line(7, 0, 5, 2)
		p.line(7, 0, 9, 2)
		p.line(7, 13, 5, 11)
		p.line(7, 13, 9, 11)
		p.line(0, 7, 2, 5)
		p.line(0, 7, 2, 9)
		p.line(13, 7, 11, 5)
		p.line(13, 7, 11, 9)
	case vimgIcon(toolPan):
		p.rect(3, 7, 10, 12, true)
		p.rect(3, 3, 4, 7, true)
		p.rect(5, 1, 6, 7, true)
		p.rect(7, 1, 8, 7, true)
		p.rect(9, 3, 10, 7, true)
		p.rect(0, 7, 2, 8, true)
	case vimgIcon(toolZoom):
		p.oval(1, 1, 9, 9, false)
		p.oval(2, 2, 8, 8, false)
		p.line(8, 8, 12, 12)
		p.line(9, 8, 12, 11)
		p.line(5, 3, 5, 7)
		p.line(3, 5, 7, 5)
	case iconClearSel:
		p.dashedRect(1, 1, 12, 12)
		p.line(4, 4, 9, 9)
		p.line(9, 4, 4, 9)
	case iconCrop:
		p.line(3, 0, 3, 10)
		p.line(3, 10, 13, 10)
		p.line(0, 3, 10, 3)
		p.line(10, 3, 10, 13)
	case iconFilled:
		p.rect(2, 2, 11, 11, true)
	case iconCenter:
		p.oval(3, 3, 10, 10, false)
		p.line(6, 0, 6, 4)
		p.line(7, 9, 7, 13)
		p.line(0, 6, 4, 6)
		p.line(9, 7, 13, 7)
	}
	return p
}

// vimgIcons caches the GPU images of the icons.
type vimgIcons struct{ img [numVimgIcons]*ebiten.Image }

func (c *vimgIcons) get(i vimgIcon) *ebiten.Image {
	if c.img[i] == nil {
		p := buildIcon(i)
		rgba := image.NewRGBA(image.Rect(0, 0, vimgIconSize, vimgIconSize))
		for y := 0; y < vimgIconSize; y++ {
			for x := 0; x < vimgIconSize; x++ {
				if p.px[y][x] {
					rgba.SetRGBA(x, y, color.RGBA{255, 255, 255, 255})
				}
			}
		}
		c.img[i] = ebiten.NewImageFromImage(rgba)
	}
	return c.img[i]
}

// draw draws icon i at 2x inside r, in color col.
func (c *vimgIcons) draw(dst *ebiten.Image, i vimgIcon, r image.Rectangle, col color.RGBA) {
	op := &ebiten.DrawImageOptions{Filter: ebiten.FilterNearest}
	op.GeoM.Scale(2, 2)
	op.GeoM.Translate(float64(r.Min.X+(r.Dx()-2*vimgIconSize)/2), float64(r.Min.Y+(r.Dy()-2*vimgIconSize)/2))
	op.ColorScale.ScaleWithColor(col)
	dst.DrawImage(c.get(i), op)
}
