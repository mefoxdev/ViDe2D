package vimg

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// File format (JSON, UTF-8), version 2:
//
//	{
//	  "version": 2,
//	  "width": 16, "height": 16,
//	  "palette": ["#00000000", "#000000", "#ff4040", ...],      // 1..256
//	  "frames": [
//	    {"name": "Frame 1", "layers": [                          // bottom first
//	      {"name": "Layer 1", "visible": true, "opacity": 255,
//	       "pixels": "<base64 of zlib of width*height palette indices>"}
//	    ]}
//	  ],
//	  "animations": [{"name": "walk", "frame_duration_ms": 100, "frames": [0, 1, 0]}]
//	}
//
// Every frame has its own full set of layers. pixels is the standard base64
// (with padding) of a zlib stream of exactly width*height bytes, one palette
// index per pixel, row by row from the top left.

// The JSON structs below decode with their own UnmarshalJSON so that nothing
// is built before it is known to be within the limits: lists are capped while
// they are read (capList), and field names must match exactly (encoding/json
// alone accepts any letter case).

type limit interface{ Limit() int }

type (
	lPalette struct{}
	lFrames  struct{}
	lLayers  struct{}
	lAnims   struct{}
	lSteps   struct{}
)

func (lPalette) Limit() int { return MaxPalette }
func (lFrames) Limit() int  { return MaxFrames }
func (lLayers) Limit() int  { return MaxLayers }
func (lAnims) Limit() int   { return MaxAnims }
func (lSteps) Limit() int   { return MaxAnimSteps }

// capList is a JSON array that fails as soon as it has more than L.Limit()
// entries, before the rest is decoded.
type capList[T any, L limit] struct{ V []T }

func (c capList[T, L]) MarshalJSON() ([]byte, error) {
	if c.V == nil {
		return []byte("[]"), nil
	}
	return json.Marshal(c.V)
}

func (c *capList[T, L]) UnmarshalJSON(data []byte) error {
	var l L
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	if tok == nil { // null
		return nil
	}
	if d, ok := tok.(json.Delim); !ok || d != '[' {
		return fmt.Errorf("expected a list")
	}
	for dec.More() {
		if len(c.V) >= l.Limit() {
			return fmt.Errorf("more than %d entries", l.Limit())
		}
		var e T
		if err := dec.Decode(&e); err != nil {
			return err
		}
		c.V = append(c.V, e)
	}
	_, err = dec.Token()
	return err
}

// exactKeys checks that the JSON object has exactly the given keys, spelled
// exactly (each once), without decoding the values.
func exactKeys(data []byte, keys ...string) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return fmt.Errorf("expected an object")
	}
	seen := map[string]bool{}
	for dec.More() {
		kt, err := dec.Token()
		if err != nil {
			return err
		}
		k, _ := kt.(string)
		known := false
		for _, w := range keys {
			known = known || w == k
		}
		if !known || seen[k] {
			return fmt.Errorf("unknown or repeated field %q", k)
		}
		seen[k] = true
		var skip json.RawMessage
		if err := dec.Decode(&skip); err != nil {
			return err
		}
	}
	for _, w := range keys {
		if !seen[w] {
			return fmt.Errorf("missing field %q", w)
		}
	}
	return nil
}

func decodeStrict(data []byte, v any, keys ...string) error {
	if err := exactKeys(data, keys...); err != nil {
		return err
	}
	return json.Unmarshal(data, v) // the keys are exact, so nothing unknown can be there
}

type jsonDoc struct {
	Version    int                         `json:"version"`
	Width      int                         `json:"width"`
	Height     int                         `json:"height"`
	Palette    capList[string, lPalette]   `json:"palette"`
	Frames     capList[jsonFrame, lFrames] `json:"frames"`
	Animations capList[jsonAnim, lAnims]   `json:"animations"`
}

type jsonFrame struct {
	Name   string                      `json:"name"`
	Layers capList[jsonLayer, lLayers] `json:"layers"`
}

type jsonLayer struct {
	Name    string `json:"name"`
	Visible bool   `json:"visible"`
	Opacity int    `json:"opacity"`
	Pixels  string `json:"pixels"`
}

type jsonAnim struct {
	Name       string               `json:"name"`
	DurationMs int                  `json:"frame_duration_ms"`
	Frames     capList[int, lSteps] `json:"frames"`
}

func (j *jsonDoc) UnmarshalJSON(b []byte) error {
	type plain jsonDoc
	return decodeStrict(b, (*plain)(j), "version", "width", "height", "palette", "frames", "animations")
}
func (j *jsonFrame) UnmarshalJSON(b []byte) error {
	type plain jsonFrame
	return decodeStrict(b, (*plain)(j), "name", "layers")
}
func (j *jsonLayer) UnmarshalJSON(b []byte) error {
	type plain jsonLayer
	return decodeStrict(b, (*plain)(j), "name", "visible", "opacity", "pixels")
}
func (j *jsonAnim) UnmarshalJSON(b []byte) error {
	type plain jsonAnim
	return decodeStrict(b, (*plain)(j), "name", "frame_duration_ms", "frames")
}

// Marshal serializes the document after validating it. It fails if the result
// would be larger than MaxFileBytes.
func Marshal(d *Doc) ([]byte, error) {
	if err := d.Validate(); err != nil {
		return nil, err
	}
	j := jsonDoc{Version: Version, Width: d.W, Height: d.H}
	j.Palette.V = make([]string, len(d.Palette))
	j.Frames.V = make([]jsonFrame, len(d.Frames))
	j.Animations.V = make([]jsonAnim, len(d.Anims))
	for i, c := range d.Palette {
		j.Palette.V[i] = FormatColor(c)
	}
	for i, a := range d.Anims {
		ja := jsonAnim{Name: a.Name, DurationMs: a.DurationMs}
		ja.Frames.V = append([]int{}, a.Frames...)
		j.Animations.V[i] = ja
	}
	for i, f := range d.Frames {
		jf := jsonFrame{Name: f.Name}
		jf.Layers.V = make([]jsonLayer, len(f.Layers))
		for k, l := range f.Layers {
			var buf bytes.Buffer
			zw := zlib.NewWriter(&buf)
			zw.Write(l.Pix)
			if err := zw.Close(); err != nil {
				return nil, err
			}
			jf.Layers.V[k] = jsonLayer{l.Name, l.Visible, l.Opacity, base64.StdEncoding.EncodeToString(buf.Bytes())}
		}
		j.Frames.V[i] = jf
	}
	data, err := json.Marshal(&j)
	if err != nil {
		return nil, err
	}
	if len(data) > MaxFileBytes {
		return nil, fmt.Errorf("%w: the file would be %d MB but the limit is %d MB; delete frames or layers, or make the canvas smaller", ErrFileTooBig, len(data)>>20, MaxFileBytes>>20)
	}
	return data, nil
}

// Unmarshal parses and fully validates a .vimg file. Unknown fields, trailing
// data, a wrong version, bad sizes and counts, corrupt or oversized
// (decompression bomb) pixel data and out-of-range palette indices are all
// errors. Sizes and counts are checked before any pixel buffer is allocated.
func Unmarshal(data []byte) (*Doc, error) {
	if len(data) > MaxFileBytes {
		return nil, fmt.Errorf("vimg: file larger than %d MB", MaxFileBytes>>20)
	}
	var head struct {
		Version *int `json:"version"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return nil, fmt.Errorf("vimg: not a valid .vimg file: %w", err)
	}
	if head.Version == nil {
		return nil, fmt.Errorf("vimg: missing version")
	}
	if *head.Version > Version {
		return nil, fmt.Errorf("vimg: file version %d is newer than supported (%d)", *head.Version, Version)
	}
	if *head.Version != Version {
		return nil, fmt.Errorf("vimg: unsupported version %d (this program reads version %d; version 1 was the earlier RGBA draft)", *head.Version, Version)
	}
	var j jsonDoc
	if !json.Valid(data) { // also refuses data after the document
		return nil, fmt.Errorf("vimg: invalid file: not exactly one JSON document")
	}
	if err := j.UnmarshalJSON(data); err != nil {
		return nil, fmt.Errorf("vimg: invalid file: %w", err)
	}
	if err := checkSize(j.Width, j.Height); err != nil {
		return nil, err
	}
	if len(j.Palette.V) < 1 || len(j.Palette.V) > MaxPalette || len(j.Frames.V) < 1 || len(j.Frames.V) > MaxFrames ||
		len(j.Animations.V) > MaxAnims {
		return nil, fmt.Errorf("vimg: wrong number of palette colors, frames or animations")
	}
	d := &Doc{W: j.Width, H: j.Height}
	n := d.PixelCount()
	layers := 0
	for _, f := range j.Frames.V {
		if len(f.Layers.V) < 1 || len(f.Layers.V) > MaxLayers {
			return nil, fmt.Errorf("vimg: frame %q has %d layers (1..%d)", f.Name, len(f.Layers.V), MaxLayers)
		}
		layers += len(f.Layers.V)
	}
	if layers*n > MaxDataBytes {
		return nil, fmt.Errorf("vimg: pixel data exceeds %d MiB", MaxDataBytes>>20)
	}
	for _, a := range j.Animations.V {
		if len(a.Frames.V) > MaxAnimSteps {
			return nil, fmt.Errorf("vimg: animation %q has more than %d steps", a.Name, MaxAnimSteps)
		}
	}
	for _, s := range j.Palette.V {
		c, err := ParseColor(s)
		if err != nil {
			return nil, fmt.Errorf("vimg: %w", err)
		}
		d.Palette = append(d.Palette, c)
	}
	for _, a := range j.Animations.V {
		d.Anims = append(d.Anims, Anim{a.Name, a.DurationMs, append([]int{}, a.Frames.V...)})
	}
	for _, jf := range j.Frames.V {
		f := &Frame{Name: jf.Name}
		for _, jl := range jf.Layers.V {
			pix, err := decodePixels(jl.Pixels, n)
			if err != nil {
				return nil, fmt.Errorf("vimg: frame %q layer %q: %w", jf.Name, jl.Name, err)
			}
			f.Layers = append(f.Layers, &Layer{jl.Name, jl.Visible, jl.Opacity, pix})
		}
		d.Frames = append(d.Frames, f)
	}
	if err := d.Validate(); err != nil {
		return nil, err
	}
	return d, nil
}

// decodePixels inflates one layer and insists on exactly want bytes: a stream
// that is shorter, longer or corrupt is rejected, and at most want+1 bytes are
// ever produced, so a decompression bomb costs nothing. The encoded length is
// bounded before anything is decoded.
func decodePixels(s string, want int) ([]byte, error) {
	if base64.StdEncoding.DecodedLen(len(s)) > want+want/2+1024 {
		return nil, fmt.Errorf("pixel data is too large")
	}
	if strings.ContainsAny(s, "\r\n") {
		return nil, fmt.Errorf("bad base64: line breaks are not allowed")
	}
	raw, err := base64.StdEncoding.Strict().DecodeString(s)
	if err != nil {
		return nil, fmt.Errorf("bad base64: %w", err)
	}
	rd := bytes.NewReader(raw)
	zr, err := zlib.NewReader(rd)
	if err != nil {
		return nil, fmt.Errorf("bad zlib data: %w", err)
	}
	defer zr.Close()
	out := make([]byte, want)
	if _, err := io.ReadFull(zr, out); err != nil {
		return nil, fmt.Errorf("pixel data is too short or corrupt")
	}
	var extra [1]byte
	if n, err := zr.Read(extra[:]); n != 0 || err != io.EOF {
		return nil, fmt.Errorf("pixel data is too long or corrupt")
	}
	if rd.Len() != 0 {
		return nil, fmt.Errorf("pixel data has bytes after the end of the zlib stream")
	}
	return out, nil
}
