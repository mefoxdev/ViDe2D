package vimg

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"encoding/json"
	"image/color"
	"testing"
)

func jsonString(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}

func zlibB64(b []byte) string {
	var buf bytes.Buffer
	w := zlib.NewWriter(&buf)
	w.Write(b)
	w.Close()
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

// Palette indices of the default palette used by the tests.
const (
	cClear = 0
	cBlack = 1
	cWhite = 2
	cRed   = 3
)

func newEd(t testing.TB, w, h int) *Editor {
	t.Helper()
	d, err := New(w, h)
	if err != nil {
		t.Fatal(err)
	}
	return NewEditor(d)
}

// draw runs f on a stroke of (frame 0, layer 0) and commits it.
func draw(t testing.TB, e *Editor, f func(s *Stroke)) {
	t.Helper()
	drawOn(t, e, 0, 0, nil, f)
}

func drawOn(t testing.TB, e *Editor, frame, layer int, sel *Selection, f func(s *Stroke)) {
	t.Helper()
	s, err := e.BeginStroke(frame, layer, sel)
	if err != nil {
		t.Fatal(err)
	}
	f(s)
	s.Commit()
}

func pixels(e *Editor, frame, layer int) []byte { return e.Doc.Frames[frame].Layers[layer].Pix }

func nrgba(r, g, b, a uint8) color.NRGBA { return color.NRGBA{r, g, b, a} }

// minimalJSON is a hand-written valid 2x2 document.
func minimalJSON() map[string]any {
	return map[string]any{
		"version": Version, "width": 2, "height": 2,
		"palette": []any{"#00000000", "#FF4040"},
		"frames": []any{map[string]any{"name": "F", "layers": []any{
			map[string]any{"name": "L", "visible": true, "opacity": 255, "pixels": zlibB64([]byte{0, 1, 1, 0})},
		}}},
		"animations": []any{},
	}
}
