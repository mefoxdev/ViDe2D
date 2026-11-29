package assets

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vide2d/vide-studio/internal/vimg"
)

func writePNG(t *testing.T, p string, w, h int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	img.Set(0, 0, color.RGBA{255, 0, 0, 255})
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

func TestValidPath(t *testing.T) {
	good := []string{"a.png", "dir/a.png", "A.PNG", "a.vimg", "dir/hero.vimg", "A.VIMG"}
	bad := []string{"", "../a.png", "/a.png", "a/../b.png", "a\\b.png", "a.txt", "./a.png", "a//b.png", "dir/", "a.png\x00", "../a.vimg", "/a.vimg", "a/../b.vimg", "a\\b.vimg", "a.vimg\x00", "a.vimg/", "a.svg"}
	for _, p := range good {
		if !ValidPath(p) {
			t.Errorf("%q should be valid", p)
		}
	}
	for _, p := range bad {
		if ValidPath(p) {
			t.Errorf("%q should be invalid", p)
		}
	}
}

func TestDecode(t *testing.T) {
	root := t.TempDir()
	writePNG(t, filepath.Join(root, "hero.png"), 16, 24)
	writePNG(t, filepath.Join(root, "tiles", "grass.png"), 8, 8)
	os.WriteFile(filepath.Join(root, "broken.png"), []byte("not a png"), 0o644)
	writePNG(t, filepath.Join(root, "huge.png"), MaxSide+1, 1)

	img, err := Decode(root, "hero.png")
	if err != nil || img.Bounds().Dx() != 16 || img.Bounds().Dy() != 24 {
		t.Fatalf("decode: %v", err)
	}
	if img, err := Decode(root, "tiles/grass.png"); err != nil || img.Bounds().Dx() != 8 {
		t.Fatalf("nested decode: %v", err)
	}
	for _, bad := range []string{"../x.png", "broken.png", "huge.png", "missing.png", "/etc/passwd"} {
		if _, err := Decode(root, bad); err == nil {
			t.Errorf("Decode(%q) should fail", bad)
		}
	}
}

func TestSymlinkSkipped(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	writePNG(t, filepath.Join(outside, "secret.png"), 4, 4)
	if err := os.Symlink(filepath.Join(outside, "secret.png"), filepath.Join(root, "link.png")); err != nil {
		t.Skip("symlinks unavailable")
	}
	if _, err := Decode(root, "link.png"); err == nil {
		t.Fatal("symlink decoded")
	}
}

func TestDecodeRefusesLinks(t *testing.T) {
	root, out := t.TempDir(), t.TempDir()
	writePNG(t, filepath.Join(root, "a.png"), 2, 2)
	writePNG(t, filepath.Join(out, "o.png"), 2, 2)
	if _, err := Decode(root, "a.png"); err != nil {
		t.Fatal(err)
	}
	if os.Symlink(out, filepath.Join(root, "lnk")) != nil || os.Symlink(filepath.Join(root, "a.png"), filepath.Join(root, "b.png")) != nil {
		t.Skip("no symlinks")
	}
	for _, rel := range []string{"lnk/o.png", "b.png", "none.png"} {
		if _, err := Decode(root, rel); err == nil {
			t.Errorf("%s accepted", rel)
		}
	}
}

func writeVimg(t *testing.T, p string, w, h int) {
	t.Helper()
	d, err := vimg.New(w, h)
	if err != nil {
		t.Fatal(err)
	}
	e := vimg.NewEditor(d)
	e.AddFrame(1)
	s, _ := e.BeginStroke(0, 0, nil)
	s.Set(1, 1, 3) // red of the default palette
	s.Commit()
	s, _ = e.BeginStroke(1, 0, nil)
	s.Set(0, 0, 2)
	s.Commit()
	data, err := vimg.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestDecodeVimg(t *testing.T) {
	root := t.TempDir()
	writeVimg(t, filepath.Join(root, "a", "hero.vimg"), 4, 3)
	img, err := Decode(root, "a/hero.vimg")
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 4 || b.Dy() != 3 {
		t.Fatalf("size %v", b)
	}
	if r, g, b, a := img.At(1, 1).RGBA(); r != 0xffff || g>>8 != 0x40 || b>>8 != 0x40 || a != 0xffff {
		t.Fatal("frame 0 pixel missing")
	}
	if _, _, _, a := img.At(0, 0).RGBA(); a != 0 {
		t.Fatal("frame 1 leaked into the texture")
	}
	os.WriteFile(filepath.Join(root, "bad.vimg"), []byte("not json"), 0o644)
	os.WriteFile(filepath.Join(root, "big.vimg"), []byte(strings.Repeat(" ", vimg.MaxFileBytes+1)), 0o644)
	for _, bad := range []string{"bad.vimg", "big.vimg", "none.vimg", "../x.vimg", "a/hero.vimg/../../etc"} {
		if _, err := Decode(root, bad); err == nil {
			t.Errorf("Decode(%q) succeeded", bad)
		}
	}
	// links are refused like for PNG
	out := t.TempDir()
	writeVimg(t, filepath.Join(out, "s.vimg"), 2, 2)
	if os.Symlink(filepath.Join(out, "s.vimg"), filepath.Join(root, "link.vimg")) == nil {
		if _, err := Decode(root, "link.vimg"); err == nil {
			t.Fatal("followed a symlink")
		}
	}
}
