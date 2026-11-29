package studio

import (
	"fmt"
	"image"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/mefoxdev/vide-formats/assets"
	"github.com/mefoxdev/vide-formats/projfs"
	"github.com/mefoxdev/vide-formats/vimg"
	"github.com/mefoxdev/vide-formats/vtune"
	"github.com/vide2d/vide-studio/internal/ui"
)

// The Assets panel only views assets made by the other vide-tools: .vimg
// images (frames and animations) and .vtune songs. Editing happens in Vimg
// and Vtune, which Studio launches as separate programs.

const (
	assetKindNone  = ""
	assetKindImage = "vimg"
	assetKindSong  = "vtune"
)

type assetView struct {
	rel   string
	kind  string
	err   string
	doc   *vimg.Doc
	frame []*ebiten.Image // flattened frames, uploaded lazily
	song  *vtune.Song
	start time.Time
	anim  int
}

func isVimgPath(rel string) bool  { return strings.HasSuffix(strings.ToLower(rel), vimg.Ext) }
func isVtunePath(rel string) bool { return strings.HasSuffix(strings.ToLower(rel), vtune.Ext) }

// openAsset loads a .vimg or .vtune file into the Assets panel and shows it.
func (s *Studio) openAsset(rel string) {
	v := &s.assets
	*v = assetView{rel: rel, start: time.Now()}
	var max int64
	switch {
	case isVimgPath(rel):
		v.kind, max = assetKindImage, vimg.MaxFileBytes
	case isVtunePath(rel):
		v.kind, max = assetKindSong, vtune.MaxFileBytes
	default:
		s.Logf("%s is not a .vimg or .vtune asset.", rel)
		*v = assetView{}
		return
	}
	if !assets.ValidRelPath(rel, filepath.Ext(rel)) {
		v.err = "not a valid project path"
	} else if data, err := projfs.ReadFile(s.proj.dir, rel, max); err != nil {
		v.err = err.Error()
	} else if v.kind == assetKindImage {
		if v.doc, err = vimg.Unmarshal(data); err != nil {
			v.err = err.Error()
		} else {
			v.frame = make([]*ebiten.Image, len(v.doc.Frames))
		}
	} else if v.song, err = vtune.Unmarshal(data); err != nil {
		v.err = err.Error()
	}
	s.dock.Root.Activate(panelAssets)
}

func (v *assetView) frameImage(i int) *ebiten.Image {
	if i < 0 || i >= len(v.frame) {
		return nil
	}
	if v.frame[i] == nil {
		v.frame[i] = ebiten.NewImageFromImage(v.doc.Flatten(i))
	}
	return v.frame[i]
}

// openExternal starts the editor that owns the asset (vimg or vtune) on the
// asset's file. The program must be on PATH.
func (s *Studio) openExternal(rel string) {
	tool := "vimg"
	if isVtunePath(rel) {
		tool = "vtune"
	}
	bin, err := exec.LookPath(tool)
	if err != nil {
		s.Logf("%s is not installed (not found on PATH): install it to edit %s.", tool, rel)
		return
	}
	file := filepath.Join(s.proj.dir, filepath.FromSlash(rel))
	if err := exec.Command(bin, file).Start(); err != nil {
		s.Logf("Cannot start %s: %v", tool, err)
		return
	}
	s.Logf("Opened %s in %s.", rel, tool)
}

// assetsPanel draws the viewer into r.
func (s *Studio) assetsPanel(r image.Rectangle) {
	u, v := s.ui, &s.assets
	u.Fill(r, u.Theme.Panel)
	line := func(i int) image.Rectangle {
		y := r.Min.Y + 8 + i*ui.LineHeight
		return image.Rect(r.Min.X+10, y, r.Max.X-10, y+ui.LineHeight)
	}
	if v.kind == assetKindNone {
		u.Text(line(0), "Select a .vimg or .vtune in the Project panel and double-click it.", u.Theme.TextDim)
		return
	}
	u.Text(line(0), u.FitText(v.rel, float64(r.Dx()-20)), u.Theme.Text)
	if v.err != "" {
		u.Text(line(1), u.FitText("Cannot read: "+v.err, float64(r.Dx()-20)), u.Theme.TextDim)
		return
	}
	tool := "Vimg"
	if v.kind == assetKindSong {
		tool = "Vtune"
	}
	if u.Button(image.Rect(r.Max.X-150, r.Min.Y+6, r.Max.X-10, r.Min.Y+6+24), "Open in "+tool, true) {
		s.openExternal(v.rel)
	}
	if v.kind == assetKindSong {
		sg := v.song
		u.Text(line(1), fmt.Sprintf("%q, %d BPM, %d channels, %d patterns, order length %d", sg.Title, sg.BPM, len(sg.Channels), len(sg.Patterns), len(sg.Order)), u.Theme.TextDim)
		for i, c := range sg.Channels {
			if 2+i >= (r.Dy()-16)/ui.LineHeight {
				break
			}
			u.Text(line(2+i), fmt.Sprintf("%d. %s: %s, volume %d", i+1, c.Name, c.Wave, c.Volume), u.Theme.TextDim)
		}
		return
	}
	d := v.doc
	info := fmt.Sprintf("%d×%d, %d colors, %d frames, %d animations", d.W, d.H, len(d.Palette), len(d.Frames), len(d.Anims))
	u.Text(line(1), u.FitText(info, float64(r.Dx()-20)), u.Theme.TextDim)

	// Preview: the first animation if there is one, else the first frame.
	fi := 0
	if len(d.Anims) > 0 {
		a := d.Anims[v.anim%len(d.Anims)]
		fi = d.AnimFrame(v.anim%len(d.Anims), int(time.Since(v.start)/time.Millisecond))
		u.Text(line(2), fmt.Sprintf("Animation %q (click to switch)", a.Name), u.Theme.TextDim)
		if u.Pressed && u.Hover(r) {
			v.anim++
			v.start = time.Now()
		}
	}
	area := image.Rect(r.Min.X+10, line(3).Min.Y, r.Max.X-10, r.Max.Y-10)
	img := v.frameImage(fi)
	if img == nil || area.Dx() < d.W || area.Dy() < d.H {
		return
	}
	scale := min(area.Dx()/d.W, area.Dy()/d.H) // whole-number scale: pixels stay square
	w, h := d.W*scale, d.H*scale
	at := image.Pt(area.Min.X+(area.Dx()-w)/2, area.Min.Y+(area.Dy()-h)/2)
	u.Emit(func(dst *ebiten.Image) {
		var op ebiten.DrawImageOptions
		op.GeoM.Scale(float64(scale), float64(scale))
		op.GeoM.Translate(float64(at.X), float64(at.Y))
		dst.DrawImage(img, &op)
	})
}
