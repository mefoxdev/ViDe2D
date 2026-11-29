package vimg

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func TestNewDocument(t *testing.T) {
	d, err := New(2, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Palette) != 71 {
		t.Fatalf("palette of %d colors, want 71", len(d.Palette))
	}
	first := []string{"#00000000", "#000000ff", "#ffffffff", "#ff4040ff"}
	for i, want := range first {
		w, _ := ParseColor(want)
		if d.Palette[i] != w {
			t.Fatalf("palette[%d] = %v", i, d.Palette[i])
		}
	}
	seen := map[color.NRGBA]bool{}
	for _, c := range d.Palette {
		if seen[c] {
			t.Fatalf("duplicate palette color %v", c)
		}
		seen[c] = true
	}
	if len(d.Frames) != 1 || len(d.Frames[0].Layers) != 1 || !bytes.Equal(d.Frames[0].Layers[0].Pix, make([]byte, 4)) {
		t.Fatal("one frame, one layer filled with index 0 expected")
	}
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, sz := range [][2]int{{0, 1}, {1, 0}, {-1, 5}, {4097, 1}, {1, 4097}, {1025, 1025}, {4096, 4096}} {
		if _, err := New(sz[0], sz[1]); err == nil {
			t.Errorf("New(%v) accepted", sz)
		}
	}
	for _, sz := range [][2]int{{1, 1}, {1024, 1024}, {4096, 256}, {256, 4096}} {
		if _, err := New(sz[0], sz[1]); err != nil {
			t.Errorf("New(%v): %v", sz, err)
		}
	}
}

func TestParseColor(t *testing.T) {
	good := map[string]color.NRGBA{"#ff0000": {255, 0, 0, 255}, "#00FF0080": {0, 255, 0, 128}, "#010203": {1, 2, 3, 255}}
	for in, want := range good {
		if c, err := ParseColor(in); err != nil || c != want {
			t.Errorf("%s: %v %v", in, c, err)
		}
	}
	for _, in := range []string{"", "#", "ff0000", "#ff00", "#ff00000", "#gg0000", "#+f0000", "# f0000", "#ff0000000", "red", "#１２３４５６"} {
		if _, err := ParseColor(in); err == nil {
			t.Errorf("%q accepted", in)
		}
	}
	c := color.NRGBA{1, 2, 3, 4}
	if back, err := ParseColor(FormatColor(c)); err != nil || back != c {
		t.Fatal("format round trip")
	}
}

func sampleDoc(t *testing.T) *Doc {
	e := newEd(t, 5, 4)
	e.AddLayer(0, 1, "Top")
	e.AddFrame(1)
	e.AddFrame(2)
	e.SetLayerOpacity(0, 1, 77)
	e.SetLayerVisible(0, 0, false)
	drawOn(t, e, 0, 0, nil, func(s *Stroke) { s.Set(0, 0, cRed); s.Set(4, 3, 9) })
	drawOn(t, e, 2, 0, nil, func(s *Stroke) { s.Shape(ShapeRect, true, 1, 1, 3, 2, 5) })
	e.AddAnim(Anim{"walk", 250, []int{0, 1, 2, 1}})
	e.AddAnim(Anim{"idle", 1, []int{2}})
	e.AddColor(nrgba(1, 2, 3, 4))
	return e.Doc
}

func TestRoundTrip(t *testing.T) {
	d := sampleDoc(t)
	data, err := Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	back, err := Unmarshal(data)
	if err != nil {
		t.Fatal(err)
	}
	if back.W != d.W || back.H != d.H || !reflect.DeepEqual(back.Palette, d.Palette) || !reflect.DeepEqual(back.Anims, d.Anims) {
		t.Fatal("header mismatch")
	}
	if len(back.Frames) != len(d.Frames) {
		t.Fatal("frames")
	}
	for fi, f := range d.Frames {
		b := back.Frames[fi]
		if f.Name != b.Name || len(f.Layers) != len(b.Layers) {
			t.Fatalf("frame %d", fi)
		}
		for li, l := range f.Layers {
			o := b.Layers[li]
			if l.Name != o.Name || l.Visible != o.Visible || l.Opacity != o.Opacity || !bytes.Equal(l.Pix, o.Pix) {
				t.Fatalf("frame %d layer %d differs", fi, li)
			}
		}
	}
	again, _ := Marshal(back)
	if !bytes.Equal(data, again) {
		t.Fatal("Marshal is not stable")
	}
	if !strings.Contains(string(data), `"version":2`) || !strings.Contains(string(data), `"frame_duration_ms":250`) {
		t.Fatalf("format: %s", data[:200])
	}
}

func TestHandWrittenMinimalDoc(t *testing.T) {
	d, err := Unmarshal([]byte(jsonString(minimalJSON())))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(d.Frames[0].Layers[0].Pix, []byte{0, 1, 1, 0}) || d.Palette[1] != (color.NRGBA{255, 0x40, 0x40, 255}) {
		t.Fatal("content")
	}
	img := d.Flatten(0)
	if img.NRGBAAt(1, 0) != (color.NRGBA{255, 0x40, 0x40, 255}) || img.NRGBAAt(0, 0) != (color.NRGBA{}) {
		t.Fatal("flatten")
	}
}

func TestUnmarshalRejects(t *testing.T) {
	mod := func(f func(m map[string]any)) string {
		m := minimalJSON()
		f(m)
		return jsonString(m)
	}
	layer := func(m map[string]any) map[string]any {
		return m["frames"].([]any)[0].(map[string]any)["layers"].([]any)[0].(map[string]any)
	}
	frame := func(m map[string]any) map[string]any { return m["frames"].([]any)[0].(map[string]any) }
	anim := func(name string, ms int, frames ...int) map[string]any {
		fs := make([]any, len(frames))
		for i, f := range frames {
			fs[i] = f
		}
		return map[string]any{"name": name, "frame_duration_ms": ms, "frames": fs}
	}
	cases := map[string]string{
		"empty":            ``,
		"garbage":          `not json`,
		"array":            `[]`,
		"no version":       mod(func(m map[string]any) { delete(m, "version") }),
		"version 0":        mod(func(m map[string]any) { m["version"] = 0 }),
		"version 1 (RGBA)": mod(func(m map[string]any) { m["version"] = 1 }),
		"newer version":    mod(func(m map[string]any) { m["version"] = 3 }),
		"width 0":          mod(func(m map[string]any) { m["width"] = 0 }),
		"width huge":       mod(func(m map[string]any) { m["width"] = 4097 }),
		"too many pixels":  mod(func(m map[string]any) { m["width"], m["height"] = 1025, 1025 }),
		"height neg":       mod(func(m map[string]any) { m["height"] = -1 }),
		"unknown field":    mod(func(m map[string]any) { m["extra"] = 1 }),
		"static layers":    mod(func(m map[string]any) { m["layers"] = []any{} }),
		"composite":        mod(func(m map[string]any) { m["composite"] = nil }),
		"bad color":        mod(func(m map[string]any) { m["palette"] = []any{"red"} }),
		"short color":      mod(func(m map[string]any) { m["palette"] = []any{"#fff"} }),
		"empty palette":    mod(func(m map[string]any) { m["palette"] = []any{} }),
		"index over":       mod(func(m map[string]any) { layer(m)["pixels"] = zlibB64([]byte{0, 1, 2, 0}) }),
		"index 255":        mod(func(m map[string]any) { layer(m)["pixels"] = zlibB64([]byte{0, 1, 255, 0}) }),
		"no frames":        mod(func(m map[string]any) { m["frames"] = []any{} }),
		"no layers":        mod(func(m map[string]any) { frame(m)["layers"] = []any{} }),
		"bad opacity":      mod(func(m map[string]any) { layer(m)["opacity"] = 256 }),
		"neg opacity":      mod(func(m map[string]any) { layer(m)["opacity"] = -1 }),
		"empty name":       mod(func(m map[string]any) { layer(m)["name"] = "" }),
		"long name":        mod(func(m map[string]any) { layer(m)["name"] = strings.Repeat("x", 65) }),
		"ctrl name":        mod(func(m map[string]any) { layer(m)["name"] = "a\x01b" }),
		"frame name":       mod(func(m map[string]any) { frame(m)["name"] = "" }),
		"duration 0":       mod(func(m map[string]any) { m["animations"] = []any{anim("a", 0, 0)} }),
		"duration big":     mod(func(m map[string]any) { m["animations"] = []any{anim("a", 60001, 0)} }),
		"anim no steps":    mod(func(m map[string]any) { m["animations"] = []any{anim("a", 10)} }),
		"anim bad ref":     mod(func(m map[string]any) { m["animations"] = []any{anim("a", 10, 0, 1)} }),
		"anim neg ref":     mod(func(m map[string]any) { m["animations"] = []any{anim("a", 10, -1)} }),
		"anim dup":         mod(func(m map[string]any) { m["animations"] = []any{anim("a", 10, 0), anim("a", 10, 0)} }),
		"bad base64":       mod(func(m map[string]any) { layer(m)["pixels"] = "!!!" }),
		"not zlib":         mod(func(m map[string]any) { layer(m)["pixels"] = base64Of("hello world") }),
		"trailing data":    jsonString(minimalJSON()) + `{}`,
		"trailing garbage": jsonString(minimalJSON()) + `x`,
	}
	if _, err := Unmarshal([]byte(jsonString(minimalJSON()))); err != nil {
		t.Fatalf("valid doc rejected: %v", err)
	}
	for name, s := range cases {
		if _, err := Unmarshal([]byte(s)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// anim with a valid ref and repeats is fine
	if _, err := Unmarshal([]byte(mod(func(m map[string]any) { m["animations"] = []any{anim("a", 10, 0, 0, 0)} }))); err != nil {
		t.Errorf("repeats rejected: %v", err)
	}
	pal := make([]any, MaxPalette+1)
	for i := range pal {
		pal[i] = "#000000"
	}
	if _, err := Unmarshal([]byte(mod(func(m map[string]any) { m["palette"] = pal }))); err == nil {
		t.Error("palette over the limit accepted")
	}
	steps := make([]int, MaxAnimSteps+1)
	if _, err := Unmarshal([]byte(mod(func(m map[string]any) { m["animations"] = []any{anim("a", 10, steps...)} }))); err == nil {
		t.Error("4097 steps accepted")
	}
	if _, err := Unmarshal(make([]byte, MaxFileBytes+1)); err == nil {
		t.Error("oversized file accepted")
	}
}

func base64Of(s string) string { return zlibB64([]byte(s))[:8] }

func TestCountLimits(t *testing.T) {
	m := minimalJSON()
	fr := m["frames"].([]any)[0].(map[string]any)
	ly := fr["layers"].([]any)[0]
	layers := make([]any, MaxLayers+1)
	for i := range layers {
		layers[i] = ly
	}
	fr["layers"] = layers
	if _, err := Unmarshal([]byte(jsonString(m))); err == nil {
		t.Error("65 layers accepted")
	}
	fr["layers"] = layers[:MaxLayers]
	if _, err := Unmarshal([]byte(jsonString(m))); err != nil {
		t.Errorf("64 layers rejected: %v", err)
	}
	m = minimalJSON()
	fr = m["frames"].([]any)[0].(map[string]any)
	frames := make([]any, MaxFrames+1)
	for i := range frames {
		frames[i] = fr
	}
	m["frames"] = frames
	if _, err := Unmarshal([]byte(jsonString(m))); err == nil {
		t.Error("257 frames accepted")
	}
	m["frames"] = frames[:MaxFrames]
	if _, err := Unmarshal([]byte(jsonString(m))); err != nil {
		t.Errorf("256 frames rejected: %v", err)
	}
	m = minimalJSON()
	anims := make([]any, MaxAnims+1)
	for i := range anims {
		anims[i] = map[string]any{"name": strings.Repeat("a", 1) + string(rune('A'+i%26)) + strings.Repeat("b", i/26), "frame_duration_ms": 1, "frames": []any{0}}
	}
	m["animations"] = anims
	if _, err := Unmarshal([]byte(jsonString(m))); err == nil {
		t.Error("257 animations accepted")
	}
}

func TestDecompressionBomb(t *testing.T) {
	set := func(px string) []byte {
		m := minimalJSON()
		m["frames"].([]any)[0].(map[string]any)["layers"].([]any)[0].(map[string]any)["pixels"] = px
		return []byte(jsonString(m))
	}
	if _, err := Unmarshal(set(zlibB64(make([]byte, 64<<20)))); err == nil {
		t.Fatal("bomb accepted")
	}
	if _, err := Unmarshal(set(zlibB64(make([]byte, 3)))); err == nil {
		t.Fatal("short layer accepted")
	}
	if _, err := Unmarshal(set(zlibB64(make([]byte, 5)))); err == nil {
		t.Fatal("long layer accepted")
	}
	if _, err := Unmarshal(set(zlibB64(make([]byte, 4)))); err != nil {
		t.Fatal(err)
	}
	// the declared total exceeds the data limit: refused before decoding anything
	m := minimalJSON()
	m["width"], m["height"] = 1024, 1024
	px := zlibB64(make([]byte, 1<<20))
	var layers []any
	for i := 0; i < 9; i++ {
		layers = append(layers, map[string]any{"name": "L", "visible": true, "opacity": 255, "pixels": px})
	}
	m["frames"].([]any)[0].(map[string]any)["layers"] = layers
	if _, err := Unmarshal([]byte(jsonString(m))); err == nil || !strings.Contains(err.Error(), "MiB") {
		t.Fatalf("9 MiB of indices accepted: %v", err)
	}
	m["frames"].([]any)[0].(map[string]any)["layers"] = layers[:8]
	if _, err := Unmarshal([]byte(jsonString(m))); err != nil {
		t.Fatalf("exactly 8 MiB rejected: %v", err)
	}
	// oversized encoded string refused by length before decoding
	huge := strings.Repeat("A", 4<<20)
	if _, err := Unmarshal(set(huge)); err == nil {
		t.Fatal("huge encoded string accepted")
	}
}

func TestMarshalRefusesInvalid(t *testing.T) {
	d, _ := New(2, 2)
	d.Frames[0].Layers[0].Opacity = 300
	if _, err := Marshal(d); err == nil {
		t.Fatal("invalid doc marshaled")
	}
	d, _ = New(2, 2)
	d.Frames[0].Layers[0].Pix[0] = 200
	if _, err := Marshal(d); err == nil {
		t.Fatal("bad palette index marshaled")
	}
}

func TestFileSizeStaysUnderLimit(t *testing.T) {
	// the worst case allowed by the data limit: 8 MiB of incompressible indices
	d, _ := New(1024, 1024)
	e := NewEditor(d)
	x := uint32(7)
	for i := 0; i < 7; i++ {
		e.AddLayer(0, i+1, "L")
	}
	for _, l := range d.Frames[0].Layers {
		for i := range l.Pix {
			x = x*1664525 + 1013904223
			l.Pix[i] = byte(x>>24) % 71
		}
	}
	data, err := Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) > MaxFileBytes {
		t.Fatalf("%d bytes", len(data))
	}
	if _, err := Unmarshal(data); err != nil {
		t.Fatal(err)
	}
}

func TestFromImage(t *testing.T) {
	src := image.NewNRGBA(image.Rect(5, 5, 8, 7))
	src.SetNRGBA(6, 6, color.NRGBA{10, 20, 30, 255})
	src.SetNRGBA(7, 5, color.NRGBA{10, 20, 30, 255})
	src.SetNRGBA(5, 6, color.NRGBA{99, 0, 0, 0}) // transparent with junk rgb
	d, err := FromImage(src)
	if err != nil || d.W != 3 || d.H != 2 {
		t.Fatal("FromImage", err)
	}
	if d.Palette[0] != (color.NRGBA{}) {
		t.Fatalf("the transparent color must come first: %v", d.Palette[0])
	}
	if d.ColorAt(0, 0, 1, 1) != (color.NRGBA{10, 20, 30, 255}) || d.ColorAt(0, 0, 0, 1).A != 0 {
		t.Fatal("pixels")
	}
	if len(d.Palette) <= 3 || len(d.Palette) > MaxPalette {
		t.Fatalf("palette of %d: the default colors should follow", len(d.Palette))
	}
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
	// too many colors for a palette
	many := image.NewNRGBA(image.Rect(0, 0, 300, 1))
	for x := 0; x < 300; x++ {
		many.SetNRGBA(x, 0, color.NRGBA{uint8(x), uint8(x >> 8), 5, 255})
	}
	if _, err := FromImage(many); err == nil {
		t.Fatal("300 colors accepted")
	}
	if _, err := FromImage(image.NewRGBA(image.Rect(0, 0, 5000, 10))); err == nil {
		t.Fatal("too large")
	}
}

func TestAnimFrame(t *testing.T) {
	e := newEd(t, 1, 1)
	e.AddFrame(1)
	e.AddFrame(2)
	e.AddAnim(Anim{"a", 100, []int{0, 2, 2, 1}})
	d := e.Doc
	for ms, want := range map[int]int{0: 0, 99: 0, 100: 2, 250: 2, 299: 2, 300: 1, 399: 1, 400: 0, 1000: 2, -5: 0} {
		if got := d.AnimFrame(0, ms); got != want {
			t.Errorf("AnimFrame(%d)=%d want %d", ms, got, want)
		}
	}
	if d.AnimFrame(5, 0) != 0 || d.Anims[0].TotalMs() != 400 {
		t.Fatal("bad index / total")
	}
}

func allocated(f func()) uint64 {
	var a, b runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&a)
	f()
	runtime.ReadMemStats(&b)
	return b.TotalAlloc - a.TotalAlloc
}

// A file full of tiny entries must fail early, without building them all.
func TestHugeListsFailWithLittleAllocation(t *testing.T) {
	px := zlibB64([]byte{0, 1, 1, 0})
	layer := `{"name":"L","visible":true,"opacity":255,"pixels":"` + px + `"}`
	frame := `{"name":"F","layers":[` + layer + `]}`
	head := `{"version":2,"width":2,"height":2,`
	rep := func(item string, n int) string { return "[" + strings.Repeat(item+",", n) + item + "]" }
	const n = 1_500_000
	cases := map[string]string{
		"palette":     head + `"palette":` + rep(`"#000000"`, n) + `,"frames":[` + frame + `],"animations":[]}`,
		"empty items": head + `"palette":["#000000"],"frames":` + rep(`{}`, n) + `,"animations":[]}`,
		"frames":      head + `"palette":["#000000"],"frames":` + rep(frame, 20000) + `,"animations":[]}`,
		"layers":      head + `"palette":["#000000"],"frames":[{"name":"F","layers":` + rep(layer, 50000) + `}],"animations":[]}`,
		"animations": head + `"palette":["#000000"],"frames":[` + frame + `],"animations":` +
			rep(`{"name":"a","frame_duration_ms":1,"frames":[0]}`, 200000) + `}`,
		"steps": head + `"palette":["#000000"],"frames":[` + frame + `],"animations":[{"name":"a","frame_duration_ms":1,"frames":` + rep("0", 3_000_000) + `}]}`,
	}
	for name, doc := range cases {
		if len(doc) > MaxFileBytes {
			t.Fatalf("%s: test file is %d bytes", name, len(doc))
		}
		data := []byte(doc)
		var err error
		mem := allocated(func() { _, err = Unmarshal(data) })
		if err == nil {
			t.Errorf("%s: accepted", name)
		}
		if mem > uint64(8*len(data))+20<<20 { // a few copies of the file, never the decoded entries
			t.Errorf("%s: %d MB allocated for a %d MB file", name, mem>>20, len(data)>>20)
		}
	}
}

func TestFieldNamesAreCaseSensitiveAndRequired(t *testing.T) {
	good := jsonString(minimalJSON())
	if _, err := Unmarshal([]byte(good)); err != nil {
		t.Fatal(err)
	}
	for _, from := range []string{`"width"`, `"palette"`, `"frames"`, `"name":"F"`, `"visible"`, `"pixels"`, `"animations"`} {
		to := strings.Replace(from, from[1:2], strings.ToUpper(from[1:2]), 1)
		if bad := strings.Replace(good, from, to, 1); bad == good {
			t.Fatalf("test setup: %s not found", from)
		} else if _, err := Unmarshal([]byte(bad)); err == nil {
			t.Errorf("%s accepted as %s", from, to)
		}
	}
	for _, drop := range []string{"visible", "opacity", "name", "pixels"} {
		m := minimalJSON()
		delete(m["frames"].([]any)[0].(map[string]any)["layers"].([]any)[0].(map[string]any), drop)
		if _, err := Unmarshal([]byte(jsonString(m))); err == nil {
			t.Errorf("layer without %s accepted", drop)
		}
	}
	for _, drop := range []string{"animations", "palette", "frames", "width"} {
		m := minimalJSON()
		delete(m, drop)
		if _, err := Unmarshal([]byte(jsonString(m))); err == nil {
			t.Errorf("document without %s accepted", drop)
		}
	}
	if _, err := Unmarshal([]byte(strings.Replace(good, `"width":2`, `"width":2,"width":2`, 1))); err == nil {
		t.Error("repeated field accepted")
	}
}

func TestPixelStringStrictness(t *testing.T) {
	set := func(px string) []byte {
		m := minimalJSON()
		m["frames"].([]any)[0].(map[string]any)["layers"].([]any)[0].(map[string]any)["pixels"] = px
		return []byte(jsonString(m))
	}
	good := zlibB64([]byte{0, 1, 1, 0})
	if _, err := Unmarshal(set(good)); err != nil {
		t.Fatal(err)
	}
	// bytes after the end of the zlib stream
	raw, _ := base64.StdEncoding.DecodeString(good)
	if _, err := Unmarshal(set(base64.StdEncoding.EncodeToString(append(raw, 1, 2, 3)))); err == nil {
		t.Error("trailing bytes after the zlib stream accepted")
	}
	// line breaks inside the base64
	if _, err := Unmarshal(set(good[:8] + "\r\n" + good[8:])); err == nil {
		t.Error("CRLF in base64 accepted")
	}
	if _, err := Unmarshal(set(good[:8] + "\n" + good[8:])); err == nil {
		t.Error("LF in base64 accepted")
	}
	// non-zero padding bits
	if len(good)%4 == 0 && strings.HasSuffix(good, "=") {
		alt := []byte(good)
		i := len(alt) - 2
		for _, c := range "BCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/" {
			alt[i] = byte(c)
			if string(alt) != good {
				if _, err := base64.StdEncoding.DecodeString(string(alt)); err == nil {
					if _, err := Unmarshal(set(string(alt))); err == nil {
						t.Errorf("non-canonical base64 %q accepted", alt)
					}
					break
				}
			}
		}
	}
}
