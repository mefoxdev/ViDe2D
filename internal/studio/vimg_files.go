package studio

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/vide2d/vide-studio/internal/assets"
	"github.com/vide2d/vide-studio/internal/projfs"
	"github.com/vide2d/vide-studio/internal/vimg"
)

// This file: opening, saving, exporting, creating and converting Vimg
// documents, all through the project folder (projfs), and the Save / Discard /
// Cancel question that guards every switch away from a modified image.

const vimgNewDir = "assets"

// ---- files ----

// vimgPath reports whether rel is a valid project-relative .vimg path.
func vimgPath(rel string) bool { return assets.ValidRelPath(rel, vimg.Ext) }

// readVimg loads a document through the project folder.
func (s *Studio) readVimg(rel string) (*vimg.Doc, error) {
	if !vimgPath(rel) {
		return nil, fmt.Errorf("not a valid .vimg path %q", rel)
	}
	data, err := projfs.ReadFile(s.proj.dir, rel, vimg.MaxFileBytes)
	if err != nil {
		return nil, err
	}
	return vimg.Unmarshal(data)
}

// vimgGuard runs a switch that would replace the open image. If the image has
// unsaved changes nothing is saved or dropped silently: the panel asks (Save /
// Discard / Cancel) and runs the action after the answer. It reports whether
// the action ran at once.
func (s *Studio) vimgGuard(what string, run func()) bool {
	v := &s.vimg
	v.finishStroke() // an open stroke is part of the image
	if !v.dirty() || v.force {
		run()
		return true
	}
	v.pending = &vimgPending{what: what, run: run}
	s.showVimg()
	s.Logf("%s has unsaved changes: choose Save, Discard or Cancel in the Vimg panel before %s.", v.rel, what)
	return false
}

// vimgAnswer resolves the pending question: 's' save, 'd' discard, anything
// else cancel.
func (s *Studio) vimgAnswer(choice rune) {
	v := &s.vimg
	p := v.pending
	if p == nil {
		return
	}
	v.pending = nil
	switch choice {
	case 's':
		if !s.saveVimg() {
			s.Logf("Not %s: the open image could not be saved.", p.what)
			return
		}
	case 'd':
	default:
		return
	}
	v.force = true
	p.run()
	s.vimg.force = false
}

// openVimg opens a .vimg document in the Vimg panel and brings the panel
// forward. If the open image has unsaved changes the user is asked first. It
// reports whether the document was opened at once.
func (s *Studio) openVimg(rel string) bool {
	v := &s.vimg
	if v.open() && v.rel == rel {
		s.showVimg()
		return true
	}
	d, err := s.readVimg(rel)
	if err != nil {
		s.Logf("Cannot open %s: %v", rel, err)
		return false
	}
	return s.vimgGuard("opening "+rel, func() {
		old := s.vimg
		s.vimg = newVimgState(rel, d, &old)
		s.vimg.focus = true
		s.showVimg()
	})
}

func (s *Studio) showVimg() {
	if s.dock != nil {
		s.dock.Root.Activate(panelVimg)
	}
}

// saveVimg writes the document atomically through the project folder.
func (s *Studio) saveVimg() bool {
	v := &s.vimg
	if !v.open() {
		return false
	}
	v.finishStroke() // what is on the canvas is what gets saved
	data, err := vimg.Marshal(v.ed.Doc)
	if err != nil {
		s.Logf("Cannot save %s: %v", v.rel, err)
		return false
	}
	if err := projfs.WriteFile(s.proj.dir, v.rel, data); err != nil {
		s.Logf("Save failed: %v", err)
		return false
	}
	v.ed.Hist.MarkSaved()
	s.Logf("Saved %s (%d KB)", v.rel, (len(data)+1023)/1024)
	if s.tex != nil {
		s.texChanged() // the project preview and sprites show the new frame 0
	}
	return true
}

// exportVimgPNG writes <name>.png next to the document: frame 0, or the sheet
// of all frames in a row when the sheet option is on.
func (s *Studio) exportVimgPNG() bool {
	v := &s.vimg
	if !v.open() {
		return false
	}
	v.finishStroke()
	var data []byte
	var err error
	what := "frame 0"
	if v.sheet {
		data, err = v.ed.Doc.ExportSheet()
		what = fmt.Sprintf("sheet of %d frames", len(v.ed.Doc.Frames))
	} else {
		data, err = v.ed.Doc.ExportPNG(0)
	}
	if err != nil {
		s.Logf("Export failed: %v", err)
		return false
	}
	out, err := s.writeExport(v.rel, data)
	if err != nil {
		s.Logf("Export failed: %v", err)
		return false
	}
	s.Logf("Exported %s (%s) to %s", v.rel, what, out)
	if s.tex != nil {
		s.texChanged()
	}
	return true
}

// writeExport writes the exported PNG next to the document. A PNG the user
// already has is never overwritten: the first export goes to <name>.png if
// that name is free, otherwise to <name>2.png, <name>3.png, ... (exclusive
// create). Later exports of the same document in this session overwrite the
// file that export made, and only that one.
func (s *Studio) writeExport(rel string, data []byte) (string, error) {
	if s.vimgOut == nil {
		s.vimgOut = map[string]string{}
	}
	if out, ok := s.vimgOut[rel]; ok {
		return out, projfs.WriteFile(s.proj.dir, out, data)
	}
	stem := strings.TrimSuffix(rel, path.Ext(rel))
	for i := 1; i < 1000; i++ {
		out := stem + ".png"
		if i > 1 {
			out = fmt.Sprintf("%s%d.png", stem, i)
		}
		err := projfs.CreateNew(s.proj.dir, out, data)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		s.vimgOut[rel] = out
		return out, nil
	}
	return "", errors.New("too many PNG files with this name")
}

// freeVimgName returns an unused project-relative path dir/stem.vimg,
// dir/stem2.vimg, ...
func (s *Studio) freeVimgName(dir, stem string) (string, error) {
	for i := 1; i < 1000; i++ {
		rel := stem + vimg.Ext
		if i > 1 {
			rel = fmt.Sprintf("%s%d%s", stem, i, vimg.Ext)
		}
		if dir != "" {
			rel = dir + "/" + rel
		}
		if _, err := projfs.SafeFile(s.proj.dir, rel); errors.Is(err, fs.ErrNotExist) {
			return rel, nil
		} else if err == nil {
			continue
		} else if projfs.NoLinks(s.proj.dir, rel) != nil {
			return "", err
		}
	}
	return "", errors.New("too many images with this name")
}

// createVimg writes a new document exclusively (never over an existing file)
// and opens it.
func (s *Studio) createVimg(rel string, d *vimg.Doc) error {
	data, err := vimg.Marshal(d)
	if err != nil {
		return err
	}
	if err := projfs.CreateNew(s.proj.dir, rel, data); err != nil {
		return err
	}
	s.refreshProject()
	if !s.openVimg(rel) && s.vimg.rel != rel && s.vimg.pending == nil {
		return fmt.Errorf("created %s but cannot open it", rel)
	}
	return nil
}

// newVimgFile creates assets/sprite.vimg (or sprite2, ...) with the given size.
func (s *Studio) newVimgFile(w, h int) error {
	if s.proj.dir == "" {
		return errors.New("this project has no folder, so images cannot be created")
	}
	if s.vimg.dirty() && !s.vimg.force {
		s.vimgGuard("creating a new image", func() {
			if err := s.newVimgFile(w, h); err != nil {
				s.Logf("Vimg: cannot create the image: %v", err)
			}
		})
		return nil
	}
	d, err := vimg.New(w, h)
	if err != nil {
		return err
	}
	rel, err := s.freeVimgName(vimgNewDir, "sprite")
	if err != nil {
		return err
	}
	if err := s.createVimg(rel, d); err != nil {
		return err
	}
	s.Logf("Created %s (%d×%d)", rel, w, h)
	return nil
}

// convertPNG makes a new .vimg (one layer, one frame) from a project PNG,
// next to it, and opens it. The PNG itself is not touched.
func (s *Studio) convertPNG(rel string) error {
	if s.vimg.dirty() && !s.vimg.force {
		s.vimgGuard("converting "+rel, func() {
			if err := s.convertPNG(rel); err != nil {
				s.Logf("Cannot convert %s: %v", rel, err)
			}
		})
		return nil
	}
	img, err := assets.Decode(s.proj.dir, rel)
	if err != nil {
		return err
	}
	d, err := vimg.FromImage(img)
	if err != nil {
		return err
	}
	dir, stem := path.Dir(rel), strings.TrimSuffix(path.Base(rel), path.Ext(rel))
	if dir == "." {
		dir = ""
	}
	out, err := s.freeVimgName(dir, stem)
	if err != nil {
		return err
	}
	if err := s.createVimg(out, d); err != nil {
		return err
	}
	s.Logf("Converted %s to %s (the PNG was not modified; Export PNG will not overwrite it but write a new file)", rel, out)
	return nil
}
