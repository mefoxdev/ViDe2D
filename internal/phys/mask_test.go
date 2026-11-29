package phys

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"math/rand"
	"strings"
	"testing"
)

func maskFrom(rows ...string) ([]byte, int, int) {
	var pix []byte
	for _, r := range rows {
		for _, c := range r {
			if c == '#' {
				pix = append(pix, 1)
			} else {
				pix = append(pix, 0)
			}
		}
	}
	return pix, len(rows[0]), len(rows)
}

// union paints the rectangles and fails if two of them overlap.
func union(t *testing.T, rects []Rect, w, h int) []byte {
	t.Helper()
	out := make([]byte, w*h)
	for _, r := range rects {
		if r.W < 1 || r.H < 1 || r.X < 0 || r.Y < 0 || r.X+r.W > w || r.Y+r.H > h {
			t.Fatalf("rect %+v outside %dx%d", r, w, h)
		}
		for y := r.Y; y < r.Y+r.H; y++ {
			for x := r.X; x < r.X+r.W; x++ {
				if out[y*w+x] != 0 {
					t.Fatalf("rects overlap at %d,%d", x, y)
				}
				out[y*w+x] = 1
			}
		}
	}
	return out
}

func TestBakeExact(t *testing.T) {
	pix, w, h := maskFrom(
		"..####..",
		".######.",
		"########",
		"########",
		".######.",
		"..#..#..",
		"........",
	)
	r, err := Bake(pix, w, h)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(union(t, r, w, h), pix) {
		t.Fatal("union of rects differs from the mask")
	}
	r2, _ := Bake(pix, w, h)
	if len(r) != len(r2) {
		t.Fatal("not deterministic")
	}
	if len(r) > 8 {
		t.Fatalf("merging is poor: %d rects", len(r))
	}
}

func TestBakeSolidIsOneRect(t *testing.T) {
	pix := bytes.Repeat([]byte{1}, 30*20)
	r, err := Bake(pix, 30, 20)
	if err != nil || len(r) != 1 || r[0] != (Rect{0, 0, 30, 20}) {
		t.Fatalf("%v %v", r, err)
	}
	if r, _ := Bake(make([]byte, 9), 3, 3); len(r) != 0 {
		t.Fatal("empty mask baked to rects")
	}
}

func TestBakeRandomExact(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	for i := 0; i < 200; i++ {
		w, h := 1+rng.Intn(20), 1+rng.Intn(20)
		pix := make([]byte, w*h)
		for j := range pix {
			if rng.Intn(100) < 40+i/5 {
				pix[j] = 1
			}
		}
		r, err := Bake(pix, w, h)
		if err == ErrTooManyRects {
			continue
		}
		if err != nil || !bytes.Equal(union(t, r, w, h), pix) {
			t.Fatalf("case %d: %v", i, err)
		}
	}
}

func TestBakeLimit(t *testing.T) {
	// a checkerboard needs one rect per solid pixel
	w, h := 40, 40
	pix := make([]byte, w*h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if (x+y)%2 == 0 {
				pix[y*w+x] = 1
			}
		}
	}
	if _, err := Bake(pix, w, h); err != ErrTooManyRects {
		t.Fatalf("err = %v", err)
	}
	// 16x16 checkerboard has exactly 128 rects: fine
	w, h = 16, 16
	pix = make([]byte, w*h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if (x+y)%2 == 0 {
				pix[y*w+x] = 1
			}
		}
	}
	if r, err := Bake(pix, w, h); err != nil || len(r) != 128 {
		t.Fatalf("%d %v", len(r), err)
	}
}

func TestMaskCodec(t *testing.T) {
	pix, w, h := maskFrom("#.#", ".#.", "###")
	s, err := EncodeMask(pix, w, h)
	if err != nil {
		t.Fatal(err)
	}
	back, err := DecodeMask(s, w, h)
	if err != nil || !bytes.Equal(back, pix) {
		t.Fatalf("%v %v", back, err)
	}
	if _, err := DecodeMask(s, w+1, h); err == nil {
		t.Fatal("wrong size accepted")
	}
	if _, err := EncodeMask([]byte{2}, 1, 1); err == nil {
		t.Fatal("pixel value 2 accepted")
	}
	if _, err := EncodeMask(pix, 0, 3); err == nil {
		t.Fatal("zero width accepted")
	}
	if _, err := EncodeMask(nil, MaxMaskSide+1, 1); err == nil {
		t.Fatal("oversize accepted")
	}
}

func zb64(data []byte) string {
	var buf bytes.Buffer
	zw := zlib.NewWriter(&buf)
	zw.Write(data)
	zw.Close()
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

func TestMaskCorrupt(t *testing.T) {
	good := zb64([]byte{1, 0, 1, 0})
	cases := map[string]string{
		"not base64": "!!!",
		"newline":    good[:4] + "\n" + good[4:],
		"not zlib":   base64.StdEncoding.EncodeToString([]byte("hello world")),
		"short":      zb64([]byte{1, 0, 1}),
		"long":       zb64([]byte{1, 0, 1, 0, 1}),
		"bad value":  zb64([]byte{1, 0, 2, 0}),
		"trailing":   base64.StdEncoding.EncodeToString(append(mustRaw(good), 0)),
		"truncated":  good[:len(good)-8],
		"empty":      "",
		"no padding": strings.TrimRight(good, "="),
	}
	for name, s := range cases {
		if _, err := DecodeMask(s, 2, 2); err == nil && name != "no padding" {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := DecodeMask(good, 2, 2); err != nil {
		t.Fatal(err)
	}
	if _, err := DecodeMask(strings.TrimRight(good, "="), 2, 2); err == nil && strings.HasSuffix(good, "=") {
		t.Error("missing padding accepted")
	}
}

func mustRaw(s string) []byte {
	b, _ := base64.StdEncoding.DecodeString(s)
	return b
}

func TestMaskBomb(t *testing.T) {
	// 64 MB of zeros compress to a few dozen KB: declared as 4x4 it must be
	// refused without inflating it
	bomb := zb64(make([]byte, 64<<20))
	if _, err := DecodeMask(bomb, 4, 4); err == nil {
		t.Fatal("bomb accepted")
	}
	// the same data for a maximal mask is still the wrong length
	if _, err := DecodeMask(bomb, MaxMaskSide, MaxMaskSide); err == nil {
		t.Fatal("bomb accepted for a big mask")
	}
	// a long encoded string for a tiny mask is refused before decoding
	if _, err := DecodeMask(strings.Repeat("AAAA", 1<<20), 2, 2); err == nil {
		t.Fatal("huge string accepted")
	}
}

func TestMaxMask(t *testing.T) {
	pix := make([]byte, MaxMaskSide*MaxMaskSide)
	s, err := EncodeMask(pix, MaxMaskSide, MaxMaskSide)
	if err != nil {
		t.Fatal(err)
	}
	r, err := BakeMask(s, MaxMaskSide, MaxMaskSide)
	if err != nil || len(r) != 0 {
		t.Fatal(err)
	}
}

func FuzzDecodeMask(f *testing.F) {
	pix, w, h := maskFrom("#.#", ".#.", "###")
	s, _ := EncodeMask(pix, w, h)
	f.Add(s, w, h)
	f.Add("", 1, 1)
	f.Add("eJwDAAAAAAE=", 1, 1)
	f.Add(zb64(make([]byte, 100000)), 3, 3)
	f.Fuzz(func(t *testing.T, s string, w, h int) {
		if w < -2 || w > 70 || h < -2 || h > 70 {
			return
		}
		pix, err := DecodeMask(s, w, h)
		if err != nil {
			return
		}
		if len(pix) != w*h {
			t.Fatal("wrong length")
		}
		rects, err := Bake(pix, w, h)
		if err != nil {
			return
		}
		if !bytes.Equal(union(t, rects, w, h), pix) {
			t.Fatal("bake is not exact")
		}
		enc, err := EncodeMask(pix, w, h)
		if err != nil {
			t.Fatal(err)
		}
		if p2, err := DecodeMask(enc, w, h); err != nil || !bytes.Equal(p2, pix) {
			t.Fatal("not stable")
		}
	})
}

func TestBakeCacheHoldsManyMasks(t *testing.T) {
	const n = 400 // more than the old fixed bound of 128 entries
	encs := make([]string, n)
	first := make([][]Rect, n)
	for i := range encs {
		pix := make([]byte, 16*16)
		pix[i%256], pix[(i*7+3)%256] = 1, 1
		pix[(i/256)*17%256] = 1
		enc, err := EncodeMask(pix, 16, 16)
		if err != nil {
			t.Fatal(err)
		}
		encs[i] = enc + "" // distinct content, distinct strings
		r, err := BakeMask(enc, 16, 16)
		if err != nil || len(r) == 0 {
			t.Fatal(err)
		}
		first[i] = r
	}
	for i := range encs {
		r, _ := BakeMask(encs[i], 16, 16)
		if &r[0] != &first[i][0] {
			t.Fatalf("mask %d was baked again: the cache dropped it", i)
		}
	}
	if bakeCacheLen() < n/2 {
		t.Fatalf("cache holds %d", bakeCacheLen())
	}
}
