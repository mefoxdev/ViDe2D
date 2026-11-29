package studio

import (
	"image"
	"strconv"

	"github.com/mefoxdev/vide-formats/project"
	"github.com/mefoxdev/vide-formats/projfs"
)

// Scene-level UI settings in the inspector of a scene's root: the theme
// document of the scene and the UI scale (docs/ui.md, section 10).

// uiScaleChoices are the UI scales the studio offers: 0 is automatic (the
// monitor's device scale factor).
var uiScaleChoices = []float64{0, 1, 1.5, 2}

func uiScaleLabel(v float64) string {
	if v == 0 {
		return "auto"
	}
	return strconv.FormatFloat(v, 'f', -1, 64) + "×"
}

// validThemePath reports whether rel can be the theme of a scene.
func validThemePath(rel string) bool {
	return rel == "" || project.ValidThemeRef(rel)
}

// setSceneTheme sets the theme of the scene ("" = the built-in theme).
func (s *Studio) setSceneTheme(rel string) error {
	if !validThemePath(rel) {
		return errBadThemePath
	}
	s.scene.Theme = rel
	s.dirty = true
	s.touchShapes()
	return nil
}

// setSceneUIScale sets ui_scale (0 = auto; otherwise 0.5 to 8).
func (s *Studio) setSceneUIScale(v float64) error {
	if v != 0 && (v < 0.5 || v > 8) {
		return errBadUIScale
	}
	s.scene.UIScale = v
	s.dirty = true
	s.touchShapes()
	return nil
}

func (s *Studio) sceneUISettings(line func() image.Rectangle) {
	u := s.ui
	tr := line()
	u.Text(image.Rect(tr.Min.X, tr.Min.Y, tr.Min.X+60, tr.Max.Y), "Theme", u.Theme.TextDim)
	label := s.scene.Theme
	if label == "" {
		label = "(built-in)"
	}
	b := image.Rect(tr.Min.X+62, tr.Min.Y, tr.Max.X, tr.Max.Y)
	if u.Button(b, u.FitText(label, float64(b.Dx()-30))+"  ▾", true) {
		opts := []pickOpt{{"(built-in)", "", nil}}
		for _, f := range projfs.Files(s.proj.top, projfs.KindTheme) {
			opts = append(opts, pickOpt{f.Path, f.Path, nil})
		}
		s.openPick(b, "Theme of the scene", s.scene.Theme, opts, func(v string) {
			if err := s.setSceneTheme(v); err != nil {
				s.Logf("Theme: %v", err)
			}
		})
	}
	sr := line()
	u.Text(image.Rect(sr.Min.X, sr.Min.Y, sr.Min.X+60, sr.Max.Y), "UI scale", u.Theme.TextDim)
	b = image.Rect(sr.Min.X+62, sr.Min.Y, sr.Max.X, sr.Max.Y)
	if u.Button(b, uiScaleLabel(s.scene.UIScale)+"  ▾", true) {
		var opts []pickOpt
		for _, v := range uiScaleChoices {
			opts = append(opts, pickOpt{uiScaleLabel(v), strconv.FormatFloat(v, 'f', -1, 64), nil})
		}
		s.openPick(b, "UI scale", strconv.FormatFloat(s.scene.UIScale, 'f', -1, 64), opts, func(v string) {
			x, _ := strconv.ParseFloat(v, 64)
			if err := s.setSceneUIScale(x); err != nil {
				s.Logf("UI scale: %v", err)
			}
		})
	}
}
