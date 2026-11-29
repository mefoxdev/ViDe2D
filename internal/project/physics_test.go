package project

import (
	"math/rand"
	"strings"
	"testing"

	"github.com/mefoxdev/vide-formats/phys"
	"github.com/mefoxdev/vide-formats/scene"
)

func bodyScene(t *testing.T) *scene.Scene {
	t.Helper()
	s := scene.New("Main")
	b := s.Add(nil, scene.KindBody, "Hero")
	b.X, b.Y = 10, 20
	b.Body = &phys.Body{Script: true, Physics: true, Collide: []string{"-coin", "wall.solid"}}
	b.Script = "scripts/hero.tdsl"
	b.Tag = "player"
	s.Add(b, scene.KindSprite, "Look")
	c := s.Add(b, scene.KindCollider, "Feet")
	c.X, c.Y = 2, 12
	c.Shape = phys.NewRect(12, 4)
	c2 := s.Add(b, scene.KindCollider, "Head")
	c2.Shape = phys.NewCircle(6)
	pix := make([]byte, 8*8)
	for i := range pix {
		pix[i] = byte(i % 2)
	}
	m, err := phys.NewMask(pix, 8, 8)
	if err != nil {
		t.Fatal(err)
	}
	c3 := s.Add(b, scene.KindCollider, "Mask")
	c3.Shape = m
	a := s.Add(nil, scene.KindBody, "Zone")
	a.Body = &phys.Body{Trigger: true}
	s.Add(a, scene.KindCollider, "Area")
	return s
}

func TestBodyRoundTrip(t *testing.T) {
	s := bodyScene(t)
	data, err := Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"version": 6`) {
		t.Fatalf("not version 6:\n%s", data)
	}
	s2, err := Unmarshal(data)
	if err != nil {
		t.Fatal(err)
	}
	h := s2.Root.Children[0]
	if h.Kind != scene.KindBody || h.Body == nil || !h.Body.Script || !h.Body.Physics || h.Body.Trigger ||
		strings.Join(h.Body.Collide, ",") != "-coin,wall.solid" || h.Tag != "player" || h.X != 10 {
		t.Fatalf("body lost: %+v %+v", h, h.Body)
	}
	cs := h.Colliders()
	if len(cs) != 3 || cs[0].Shape.Kind != phys.ShapeRect || cs[0].X != 2 || cs[0].Y != 12 || cs[0].Shape.W != 12 ||
		cs[1].Shape.Kind != phys.ShapeCircle || cs[1].Shape.R != 6 || cs[2].Shape.Kind != phys.ShapeMask {
		t.Fatalf("colliders lost")
	}
	if !s2.Root.Children[1].Body.Trigger {
		t.Fatal("trigger lost")
	}
	again, _ := Marshal(s2)
	if string(again) != string(data) {
		t.Fatalf("round trip differs:\n%s\n%s", data, again)
	}
}

func TestUpgradeFromV5(t *testing.T) {
	old := `{"version":5,"scene":{"name":"M","kind":"Node","children":[{"name":"A","kind":"Sprite","w":4,"h":4,"tag":"x"}]}}`
	s, err := Unmarshal([]byte(old))
	if err != nil {
		t.Fatal(err)
	}
	data, _ := Marshal(s)
	if !strings.Contains(string(data), `"version": 5`) || strings.Contains(string(data), `"body"`) {
		t.Fatalf("upgrade:\n%s", data)
	}
	// the new kinds do not exist in older files
	for _, v := range []string{"5", "4", "1"} {
		js := `{"version":` + v + `,"scene":{"name":"M","kind":"Node","children":[{"name":"B","kind":"Body"}]}}`
		if _, err := Unmarshal([]byte(js)); err == nil || !strings.Contains(err.Error(), "version 6") {
			t.Errorf("version %s with a Body: %v", v, err)
		}
	}
}

func TestBodyDefaultsAndMarshalDropsStrays(t *testing.T) {
	js := `{"version":6,"scene":{"name":"M","kind":"Node","children":[{"name":"B","kind":"Body"}]}}`
	s, err := Unmarshal([]byte(js))
	if err != nil {
		t.Fatal(err)
	}
	b := s.Root.Children[0]
	if b.Body == nil || b.Body.Trigger || b.Body.Script || b.Body.Physics || b.Body.PresetName() != "Static" {
		t.Fatalf("default body: %+v", b.Body)
	}
	// a Body struct on a node of another kind is not written (like alive)
	s2 := scene.New("M")
	n := s2.Add(nil, scene.KindSprite, "S")
	n.Body, n.Shape = &phys.Body{Trigger: true}, phys.NewCircle(3)
	data, _ := Marshal(s2)
	if strings.Contains(string(data), `"body"`) || strings.Contains(string(data), `"shape"`) {
		t.Fatalf("stray fields saved:\n%s", data)
	}
	if _, err := Unmarshal(data); err != nil {
		t.Fatal(err)
	}
}

func TestBodyValidation(t *testing.T) {
	wrap := func(kids string) string {
		return `{"version":6,"scene":{"name":"M","kind":"Node","children":[` + kids + `]}}`
	}
	body := func(inner string) string {
		return `{"name":"B","kind":"Body","children":[` + inner + `]}`
	}
	col := func(shape string) string { return `{"name":"C","kind":"Collider","shape":` + shape + `}` }
	bad := map[string]string{
		"collider at root":   wrap(col(`{"type":"rect","w":4,"h":4}`)),
		"collider in a node": wrap(`{"name":"N","kind":"Node","children":[` + col(`{"type":"rect","w":4,"h":4}`) + `]}`),
		"collider no shape":  wrap(body(`{"name":"C","kind":"Collider"}`)),
		"collider children":  wrap(body(`{"name":"C","kind":"Collider","shape":{"type":"circle","r":2},"children":[{"name":"X","kind":"Node"}]}`)),
		"collider script":    wrap(body(`{"name":"C","kind":"Collider","script":"a.tdsl","shape":{"type":"circle","r":2}}`)),
		"unknown shape":      wrap(body(col(`{"type":"star"}`))),
		"zero rect":          wrap(body(col(`{"type":"rect","w":0,"h":4}`))),
		"huge rect":          wrap(body(col(`{"type":"rect","w":99999,"h":4}`))),
		"zero radius":        wrap(body(col(`{"type":"circle"}`))),
		"circle with size":   wrap(body(col(`{"type":"circle","r":3,"w":4}`))),
		"mask garbage":       wrap(body(col(`{"type":"mask","w":2,"h":2,"mask":"@@@"}`))),
		"mask empty":         wrap(body(col(`{"type":"mask","w":2,"h":2}`))),
		"mask too big":       wrap(body(col(`{"type":"mask","w":1025,"h":1,"mask":"eJwDAAAAAAE="}`))),
		"source reserved":    wrap(body(col(`{"type":"rect","w":4,"h":4,"source":"vimg"}`))),
		"body on a sprite":   wrap(`{"name":"S","kind":"Sprite","w":4,"h":4,"body":{}}`),
		"shape on a body":    wrap(`{"name":"B","kind":"Body","shape":{"type":"circle","r":2}}`),
		"bad rule":           wrap(`{"name":"B","kind":"Body","body":{"collide":["a.b.c"]}}`),
		"empty rule":         wrap(`{"name":"B","kind":"Body","body":{"collide":[""]}}`),
		"too many rules":     wrap(`{"name":"B","kind":"Body","body":{"collide":[` + strings.TrimSuffix(strings.Repeat(`"a",`, 65), ",") + `]}}`),
		"too many colliders": wrap(body(strings.TrimSuffix(strings.Repeat(col(`{"type":"circle","r":2}`)+",", 33), ","))),
		"unknown body field": wrap(`{"name":"B","kind":"Body","body":{"collide":"all"}}`),
	}
	for name, js := range bad {
		if _, err := Unmarshal([]byte(js)); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
	good := wrap(body(col(`{"type":"rect","w":4,"h":4}`)) + "," + body(col(`{"type":"circle","r":4}`)))
	if _, err := Unmarshal([]byte(good)); err != nil {
		t.Fatal(err)
	}
}

func TestMaskRectLimit(t *testing.T) {
	w, h := 40, 40
	pix := make([]byte, w*h)
	for i := range pix {
		if (i%w+i/w)%2 == 0 {
			pix[i] = 1
		}
	}
	enc, err := phys.EncodeMask(pix, w, h)
	if err != nil {
		t.Fatal(err)
	}
	js := `{"version":6,"scene":{"name":"M","kind":"Node","children":[{"name":"B","kind":"Body","children":[{"name":"C","kind":"Collider","shape":{"type":"mask","w":40,"h":40,"mask":"` + enc + `"}}]}]}}`
	_, err = Unmarshal([]byte(js))
	if err == nil || !strings.Contains(err.Error(), "rectangles") {
		t.Fatalf("err = %v", err)
	}
}

func FuzzUnmarshalBodies(f *testing.F) {
	s := scene.New("M")
	b := s.Add(nil, scene.KindBody, "B")
	b.Body = &phys.Body{Collide: []string{"all", "-x.y"}}
	m, _ := phys.NewMask([]byte{1, 0, 0, 1}, 2, 2)
	s.Add(b, scene.KindCollider, "C").Shape = m
	seed, _ := Marshal(s)
	f.Add(seed)
	f.Add([]byte(`{"version":6,"scene":{"name":"M","kind":"Node","children":[{"name":"B","kind":"Body","body":{"collide":["-"]}}]}}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		s, err := Unmarshal(data)
		if err != nil {
			return
		}
		out, err := Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		s2, err := Unmarshal(out)
		if err != nil {
			t.Fatalf("own output rejected: %v", err)
		}
		out2, _ := Marshal(s2)
		if string(out) != string(out2) {
			t.Fatal("not stable")
		}
	})
}

func TestRootCannotBeBodyAndEmptyMaskRejected(t *testing.T) {
	for _, js := range []string{
		`{"version":6,"scene":{"name":"M","kind":"Node","body":{}}}`,
		`{"version":6,"scene":{"name":"M","kind":"Node","shape":{"type":"circle","r":2}}}`,
		`{"version":6,"scene":{"name":"M","kind":"Body"}}`,
	} {
		if _, err := Unmarshal([]byte(js)); err == nil {
			t.Errorf("accepted: %s", js)
		}
	}
	enc, _ := phys.EncodeMask(make([]byte, 4), 2, 2)
	js := `{"version":6,"scene":{"name":"M","kind":"Node","children":[{"name":"B","kind":"Body","children":[{"name":"C","kind":"Collider","shape":{"type":"mask","w":2,"h":2,"mask":"` + enc + `"}}]}]}}`
	if _, err := Unmarshal([]byte(js)); err == nil {
		t.Error("an empty mask was accepted")
	}
}

func TestVersionIsTheMinimumNeeded(t *testing.T) {
	s := scene.New("M")
	s.Add(nil, scene.KindSprite, "S")
	if VersionFor(s) != 5 {
		t.Fatal("a document without bodies must stay at v5")
	}
	if data, _ := Marshal(s); FileVersion(data) != 5 {
		t.Fatalf("saved as v%d", FileVersion(data))
	}
	s.Add(nil, scene.KindBody, "B")
	if data, _ := Marshal(s); FileVersion(data) != 6 {
		t.Fatal("a Body needs v6")
	}
}

// Whatever scene.CheckBodies accepts must load again: the editors rely on it
// before they write a file.
func TestCheckBodiesAcceptedTreesLoad(t *testing.T) {
	rng := rand.New(rand.NewSource(11))
	kinds := []scene.Kind{scene.KindNode, scene.KindSprite, scene.KindBody, scene.KindCollider, scene.KindBody, scene.KindCollider}
	shapes := func() *phys.Shape {
		switch rng.Intn(6) {
		case 0:
			return phys.NewCircle(rng.Intn(9000)) // may be out of range
		case 1:
			m, _ := phys.NewMask([]byte{1, 0, 0, 1}, 2, 2)
			return m
		case 2:
			return &phys.Shape{Kind: phys.ShapeMask, W: 2, H: 2, Mask: "junk"}
		case 3:
			return &phys.Shape{Kind: "tri"}
		case 4:
			return nil
		}
		return phys.NewRect(rng.Intn(20000)-5, 1+rng.Intn(8))
	}
	accepted, loaded := 0, 0
	for i := 0; i < 600; i++ {
		s := scene.New("M")
		nodes := []*scene.Node{s.Root}
		for k := 0; k < 1+rng.Intn(12); k++ {
			p := nodes[rng.Intn(len(nodes))]
			if rng.Intn(3) > 0 { // mostly well placed colliders
				for _, c := range nodes {
					if c.Kind == scene.KindBody && rng.Intn(2) == 0 {
						p = c
					}
				}
			}
			n := s.Add(p, kinds[rng.Intn(len(kinds))], "n")
			switch n.Kind {
			case scene.KindCollider:
				n.Shape = shapes()
				switch rng.Intn(6) {
				case 0:
					n.Script = "scripts/a.tdsl"
				case 1:
					n.Tag = "t"
				case 2:
					n.Template = true
				}
			case scene.KindBody:
				n.Body = &phys.Body{Script: rng.Intn(2) == 0, Collide: []string{[]string{"all", "-x.y", "bad.", "", "a.b.c"}[rng.Intn(5)]}}
				if rng.Intn(4) == 0 {
					n.Body = nil
				}
			}
			nodes = append(nodes, n)
		}
		if scene.CheckBodies(s.Root) != nil {
			continue
		}
		accepted++
		data, err := Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := Unmarshal(data); err != nil {
			t.Fatalf("CheckBodies accepted a tree that does not load: %v\n%s", err, data)
		}
		loaded++
	}
	if accepted < 50 {
		t.Fatalf("the generator is too strict: %d accepted", accepted)
	}
	_ = loaded
	// the limits the loader has are checked too
	s := scene.New("M")
	b := s.Add(nil, scene.KindBody, "B")
	for i := 0; i <= phys.MaxColliders; i++ {
		s.Add(b, scene.KindCollider, "C")
	}
	if scene.CheckBodies(s.Root) == nil {
		t.Fatal("too many colliders accepted")
	}
}

func objectWithRoot(t *testing.T, kind scene.Kind) *scene.Scene {
	t.Helper()
	s := scene.New("Thing")
	s.Type = scene.DocObject
	s.Root.Kind = kind
	switch kind {
	case scene.KindSprite:
		s.Root.W, s.Root.H, s.Root.Texture = 12, 9, "assets/a.png"
	case scene.KindText:
		s.Root.W, s.Root.H, s.Root.Text, s.Root.FontSize = 40, 14, "Hi", 12
	case scene.KindBody:
		s.Root.Body = &phys.Body{Script: true, Physics: true, Collide: []string{"-x"}}
		c := s.Add(s.Root, scene.KindCollider, "C")
		c.Shape = phys.NewCircle(5)
	}
	s.Root.Script, s.Root.Tag = "scripts/t.tdsl", "tg"
	s.Add(s.Root, scene.KindSprite, "child")
	return s
}

func TestObjectsCanBeBasedOnAnyNode(t *testing.T) {
	for _, kind := range scene.ObjectRootKinds {
		s := objectWithRoot(t, kind)
		if err := s.CheckStructure(); err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		data, err := Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		want := 6
		if kind == scene.KindNode {
			want = 5 // a plain root is the old format
		}
		if FileVersion(data) != want {
			t.Errorf("%s: written as v%d, want v%d", kind, FileVersion(data), want)
		}
		s2, err := Unmarshal(data)
		if err != nil {
			t.Fatalf("%s: %v\n%s", kind, err, data)
		}
		r := s2.Root
		if r.Kind != kind || r.Script != "scripts/t.tdsl" || r.Tag != "tg" || len(r.Children) == 0 {
			t.Fatalf("%s: root lost: %+v", kind, r)
		}
		switch kind {
		case scene.KindSprite:
			if r.W != 12 || r.H != 9 || r.Texture != "assets/a.png" {
				t.Fatalf("sprite root: %+v", r)
			}
		case scene.KindText:
			if r.Text != "Hi" || r.FontSize != 12 || r.W != 40 {
				t.Fatalf("text root: %+v", r)
			}
		case scene.KindBody:
			if r.Body == nil || !r.Body.Script || !r.Body.Physics || r.Body.Collide[0] != "-x" || len(r.Colliders()) != 1 {
				t.Fatalf("body root: %+v", r.Body)
			}
		}
		again, _ := Marshal(s2)
		if string(again) != string(data) {
			t.Fatalf("%s: round trip differs", kind)
		}
	}
}

func TestRootKindRules(t *testing.T) {
	obj := func(root string) string {
		return `{"version":6,"type":"object","scene":` + root + `}`
	}
	good := []string{
		obj(`{"name":"R","kind":"Body","body":{"trigger":true}}`),
		obj(`{"name":"R","kind":"Sprite","w":4,"h":4}`),
		obj(`{"name":"R","kind":"Node"}`),
	}
	for _, js := range good {
		if _, err := Unmarshal([]byte(js)); err != nil {
			t.Errorf("%s: %v", js, err)
		}
	}
	bad := map[string]string{
		"collider root":                   obj(`{"name":"R","kind":"Collider","shape":{"type":"circle","r":2}}`),
		"instance root":                   obj(`{"name":"R","kind":"Instance","ref":"game/objects/a.vide.json"}`),
		"chunk root":                      obj(`{"name":"R","kind":"Chunk","chunk":[0,0]}`),
		"sprite no size":                  obj(`{"name":"R","kind":"Sprite"}`),
		"body in a scene":                 `{"version":6,"type":"scene","scene":{"name":"R","kind":"Body"}}`,
		"body in a map":                   `{"version":6,"type":"map","scene":{"name":"R","kind":"Body"}}`,
		"body in v5":                      `{"version":5,"type":"object","scene":{"name":"R","kind":"Body"}}`,
		"body data on a node":             obj(`{"name":"R","kind":"Node","body":{}}`),
		"bad body rule":                   obj(`{"name":"R","kind":"Body","body":{"collide":["a.b.c"]}}`),
		"collider child of a sprite root": obj(`{"name":"R","kind":"Sprite","w":2,"h":2,"children":[{"name":"C","kind":"Collider","shape":{"type":"circle","r":2}}]}`),
	}
	for name, js := range bad {
		if _, err := Unmarshal([]byte(js)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// the invariant is checked on the scene too
	sc := scene.New("S")
	sc.Root.Kind = scene.KindBody // a scene cannot have this
	sc.Root.Body = &phys.Body{}
	if sc.CheckStructure() == nil {
		t.Fatal("a scene with a Body root passed CheckStructure")
	}
	sc.Type = scene.DocObject
	if err := sc.CheckStructure(); err != nil {
		t.Fatal(err)
	}
	sc.Root.Kind = scene.KindInstance
	if sc.CheckStructure() == nil {
		t.Fatal("an Instance root passed")
	}
}
