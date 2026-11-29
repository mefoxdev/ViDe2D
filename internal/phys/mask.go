package phys

import (
	"bytes"
	"compress/zlib"
	"container/list"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
)

// Rect is a whole-pixel rectangle.
type Rect struct{ X, Y, W, H int }

// A mask is w*h bytes, row by row from the top-left, one byte per pixel: 0 is
// empty, 1 is solid (MaskPixelOn). On disk it is the standard base64 (with
// padding) of a zlib stream of exactly w*h bytes, like the pixel layers of
// .vimg (docs/physics.md, section "Mask").

// EncodeMask encodes a mask. It checks the size and the pixel values.
func EncodeMask(pix []byte, w, h int) (string, error) {
	if err := checkMaskSize(w, h); err != nil {
		return "", err
	}
	if len(pix) != w*h {
		return "", fmt.Errorf("mask has %d bytes, %dx%d needs %d", len(pix), w, h, w*h)
	}
	for _, p := range pix {
		if p > MaskPixelOn {
			return "", errors.New("mask pixels must be 0 or 1")
		}
	}
	var buf bytes.Buffer
	zw, _ := zlib.NewWriterLevel(&buf, zlib.BestCompression)
	zw.Write(pix)
	if err := zw.Close(); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}

func checkMaskSize(w, h int) error {
	if w < 1 || h < 1 || w > MaxMaskSide || h > MaxMaskSide {
		return fmt.Errorf("mask size %dx%d is out of range (1..%d)", w, h, MaxMaskSide)
	}
	return nil
}

// DecodeMask decodes a mask of exactly w*h pixels. A stream that is shorter,
// longer, corrupt or holds a value other than 0 and 1 is rejected, and at most
// w*h+1 bytes are ever inflated, so a decompression bomb costs nothing. The
// encoded length is bounded before anything is decoded.
func DecodeMask(s string, w, h int) ([]byte, error) {
	if err := checkMaskSize(w, h); err != nil {
		return nil, err
	}
	want := w * h
	if base64.StdEncoding.DecodedLen(len(s)) > want+want/2+1024 {
		return nil, errors.New("mask data is too large")
	}
	if strings.ContainsAny(s, "\r\n") {
		return nil, errors.New("bad base64 in mask: line breaks are not allowed")
	}
	raw, err := base64.StdEncoding.Strict().DecodeString(s)
	if err != nil {
		return nil, fmt.Errorf("bad base64 in mask: %w", err)
	}
	rd := bytes.NewReader(raw)
	zr, err := zlib.NewReader(rd)
	if err != nil {
		return nil, fmt.Errorf("bad zlib data in mask: %w", err)
	}
	defer zr.Close()
	out := make([]byte, want)
	if _, err := io.ReadFull(zr, out); err != nil {
		return nil, errors.New("mask data is too short or corrupt")
	}
	var extra [1]byte
	if n, err := zr.Read(extra[:]); n != 0 || err != io.EOF {
		return nil, errors.New("mask data is too long or corrupt")
	}
	if rd.Len() != 0 {
		return nil, errors.New("mask data has bytes after the end of the zlib stream")
	}
	for _, p := range out {
		if p > MaskPixelOn {
			return nil, errors.New("mask pixels must be 0 or 1")
		}
	}
	return out, nil
}

// ErrTooManyRects is returned by Bake when a mask needs more than MaxRects
// rectangles.
var ErrTooManyRects = fmt.Errorf("the mask needs more than %d rectangles: simplify it (fewer, larger solid blocks)", MaxRects)

// Bake turns a mask into rectangles: scanning row by row, each solid pixel not
// yet covered starts a run to the right, which grows downward as long as the
// same columns are solid and uncovered in the next row. The result is
// deterministic, the rectangles do not overlap and their union is exactly the
// set of solid pixels. It fails with ErrTooManyRects past MaxRects.
func Bake(pix []byte, w, h int) ([]Rect, error) {
	if err := checkMaskSize(w, h); err != nil {
		return nil, err
	}
	if len(pix) != w*h {
		return nil, fmt.Errorf("mask has %d bytes, %dx%d needs %d", len(pix), w, h, w*h)
	}
	used := make([]bool, w*h)
	var out []Rect
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := y*w + x
			if pix[i] == 0 || used[i] {
				continue
			}
			rw := 1
			for x+rw < w && pix[i+rw] != 0 && !used[i+rw] {
				rw++
			}
			rh := 1
		grow:
			for y+rh < h {
				row := (y+rh)*w + x
				for k := 0; k < rw; k++ {
					if pix[row+k] == 0 || used[row+k] {
						break grow
					}
				}
				rh++
			}
			for yy := 0; yy < rh; yy++ {
				for xx := 0; xx < rw; xx++ {
					used[(y+yy)*w+x+xx] = true
				}
			}
			if len(out) >= MaxRects {
				return nil, ErrTooManyRects
			}
			out = append(out, Rect{x, y, rw, rh})
		}
	}
	return out, nil
}

// bake cache: studios draw collision shapes, the runtime asks once per node;
// decoding is cheap but not free. A small LRU bounded by the total size of the
// remembered masks (so that a few huge masks and many small ones both fit), not
// by a count that a project with many masks would overflow every frame.
type bakeKey struct {
	data string
	w, h int
}

type bakeVal struct {
	key   bakeKey
	rects []Rect
	err   error
	size  int
}

var (
	bakeMu    sync.Mutex
	bakeLRU   = list.New() // front = most recently used; values are *bakeVal
	bakeIndex = map[bakeKey]*list.Element{}
	bakeBytes int
)

const (
	bakeCacheBytes   = 32 << 20 // total size of the remembered masks and rectangles
	bakeCacheEntries = 4096
)

func bakeSize(k bakeKey, rects []Rect) int { return len(k.data) + len(rects)*32 + 64 }

// BakeMask decodes and bakes an encoded mask, remembering the answer. The
// returned slice must not be modified.
func BakeMask(data string, w, h int) ([]Rect, error) {
	k := bakeKey{data, w, h}
	bakeMu.Lock()
	if e, ok := bakeIndex[k]; ok {
		bakeLRU.MoveToFront(e)
		v := e.Value.(*bakeVal)
		bakeMu.Unlock()
		return v.rects, v.err
	}
	bakeMu.Unlock()
	v := &bakeVal{key: k}
	if pix, err := DecodeMask(data, w, h); err != nil {
		v.err = err
	} else {
		v.rects, v.err = Bake(pix, w, h)
	}
	v.size = bakeSize(k, v.rects)
	if v.size > bakeCacheBytes/4 {
		return v.rects, v.err // too big to be worth keeping
	}
	bakeMu.Lock()
	defer bakeMu.Unlock()
	if _, ok := bakeIndex[k]; ok {
		return v.rects, v.err
	}
	bakeIndex[k] = bakeLRU.PushFront(v)
	bakeBytes += v.size
	for (bakeBytes > bakeCacheBytes || bakeLRU.Len() > bakeCacheEntries) && bakeLRU.Len() > 1 {
		old := bakeLRU.Back()
		ov := old.Value.(*bakeVal)
		bakeLRU.Remove(old)
		delete(bakeIndex, ov.key)
		bakeBytes -= ov.size
	}
	return v.rects, v.err
}

// bakeCacheLen reports the number of remembered masks (for tests).
func bakeCacheLen() int {
	bakeMu.Lock()
	defer bakeMu.Unlock()
	return bakeLRU.Len()
}
