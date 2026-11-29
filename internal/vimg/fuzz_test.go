package vimg

import (
	"bytes"
	"testing"
)

func FuzzUnmarshal(f *testing.F) {
	d, _ := New(3, 2)
	e := NewEditor(d)
	e.AddFrame(1)
	s, _ := e.BeginStroke(0, 0, nil)
	s.Set(1, 1, cRed)
	s.Commit()
	e.AddAnim(Anim{"a", 100, []int{0, 1, 0}})
	seed, _ := Marshal(d)
	f.Add(seed)
	f.Add([]byte(jsonString(minimalJSON())))
	f.Add([]byte(`{"version":3}`))
	f.Add([]byte(`{"version":1}`))
	f.Add([]byte(``))
	f.Fuzz(func(t *testing.T, data []byte) {
		d, err := Unmarshal(data)
		if err != nil {
			return
		}
		// whatever is accepted must be valid, re-serializable and stable
		if err := d.Validate(); err != nil {
			t.Fatalf("accepted an invalid document: %v", err)
		}
		out, err := Marshal(d)
		if err != nil {
			t.Fatalf("accepted document does not marshal: %v", err)
		}
		d2, err := Unmarshal(out)
		if err != nil {
			t.Fatalf("own output rejected: %v", err)
		}
		out2, _ := Marshal(d2)
		if !bytes.Equal(out, out2) {
			t.Fatal("not stable")
		}
		d.Flatten(0)
		d.Sheet()
	})
}
