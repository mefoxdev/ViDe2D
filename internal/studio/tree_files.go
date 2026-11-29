package studio

import (
	"errors"
	"fmt"
	"image"

	"github.com/mefoxdev/vide-formats/projfs"
	"github.com/mefoxdev/vide-formats/scene"
)

// Dropping Project panel files into the scene, onto the tree or the
// viewport. Both share planFile (what a drop would do and whether it is
// allowed, without changing anything) and placeFile (doing it).

// fileDrop describes where a dropped file goes.
type fileDrop struct {
	rel    string
	kind   projfs.Kind
	parent *scene.Node // new nodes are created under parent...
	index  int         // ...as child number index
	onto   *scene.Node // scripts, maps and textures act on this existing node
	x, y   int         // local position of a new node, relative to parent
}

// ontoOnly reports whether files of the kind act on an existing node instead
// of creating one (so the tree shows them as "onto this row").
func ontoOnly(kind projfs.Kind) bool {
	switch kind {
	case projfs.KindObject:
		return false
	case projfs.KindImage:
		return false // creates a Sprite, or sets the texture of the Sprite it is dropped into
	}
	return true
}

// planFile says what dropping f does ("Add Instance of Coin") or why it is
// refused. It does not change anything.
func (s *Studio) planFile(f fileDrop) (string, error) {
	switch f.kind {
	case projfs.KindCode:
		if err := s.scriptError(f.onto, f.rel); err != nil {
			return "", err
		}
		return "Script " + f.rel + " for " + f.onto.Name, nil
	case projfs.KindImage:
		if f.onto != nil && f.onto.Kind == scene.KindSprite {
			if err := s.textureError(f.onto, f.rel); err != nil {
				return "", err
			}
			return "Texture " + f.rel + " for " + f.onto.Name, nil
		}
		if s.tex.get(f.rel) == nil {
			return "", fmt.Errorf("%s cannot be used: %v", f.rel, s.tex.failed[f.rel])
		}
		if err := s.checkPlace(f.parent, scene.KindSprite, nil); err != nil {
			return "", err
		}
		return "Add Sprite " + f.rel, nil
	case projfs.KindObject:
		if !s.canInstance(f.rel) {
			return "", fmt.Errorf("%s cannot be added here: an object cannot contain itself", objectLabel(f.rel))
		}
		if err := s.checkPlace(f.parent, scene.KindInstance, nil); err != nil {
			return "", err
		}
		return "Add Instance of " + objectLabel(f.rel), nil
	case projfs.KindMap:
		if s.scene.Type != scene.DocScene {
			return "", errors.New("only a scene has a map: a map is not a node (drop it on the root of a scene)")
		}
		if f.onto != s.scene.Root {
			return "", errors.New("a map is not a node: drop it on the root of the scene to use it as the scene's map")
		}
		return "Use " + f.rel + " as the map of " + s.scene.Root.Name, nil
	case projfs.KindTheme:
		if f.onto == nil {
			return "", errors.New("drop a theme onto the root of a scene (the theme of the scene) or onto a UI node (the theme of its subtree)")
		}
		if f.onto == s.scene.Root && s.scene.Type == scene.DocScene {
			return "Use " + f.rel + " as the theme of " + s.scene.Root.Name, nil
		}
		if scene.IsUIKind(f.onto.Kind) {
			return "Use " + f.rel + " as the theme of " + f.onto.Name + " and what is inside", nil
		}
		return "", errors.New("a theme belongs to the root of a scene or to a UI node (it is not used by other nodes)")
	case projfs.KindScene:
		return "", errors.New("a scene cannot be placed inside a scene (a script moves to another one with: go to scene)")
	}
	return "", errors.New("this kind of file cannot be placed in a scene")
}

// placeFile applies a dropped file: an object becomes an Instance, an image
// a Sprite (or the texture of the Sprite it is dropped onto), a script the
// script of the node, a map the map of the scene (on its root). It returns
// the node to select. On error nothing is changed.
func (s *Studio) placeFile(f fileDrop) (*scene.Node, error) {
	if _, err := s.planFile(f); err != nil {
		return nil, err
	}
	switch f.kind {
	case projfs.KindCode:
		f.onto.Script = f.rel
		s.dirty = true
		return f.onto, nil
	case projfs.KindImage:
		if f.onto != nil && f.onto.Kind == scene.KindSprite {
			if !s.setTexture(f.onto, f.rel) {
				return nil, fmt.Errorf("%s cannot be used", f.rel)
			}
			s.dirty = true
			return f.onto, nil
		}
		return s.addSprite(f.rel, f.parent, f.index, f.x, f.y)
	case projfs.KindObject:
		return s.instantiate(f.rel, f.parent, f.index, f.x, f.y)
	case projfs.KindTheme:
		if s.loadTheme(f.rel) == nil {
			return nil, fmt.Errorf("%s is not a valid theme document", f.rel)
		}
		if f.onto == s.scene.Root && s.scene.Type == scene.DocScene {
			if err := s.setSceneTheme(f.rel); err != nil {
				return nil, err
			}
			return f.onto, nil
		}
		np := *f.onto.UI
		np.Items = append([]string(nil), np.Items...)
		np.Theme = f.rel
		if err := validateUIProps(f.onto.Kind, &np); err != nil {
			return nil, err
		}
		*f.onto.UI = np
		s.dirty = true
		s.touchShapes()
		return f.onto, nil
	case projfs.KindMap:
		if s.refScene(f.rel) == nil {
			return nil, fmt.Errorf("%s is missing or cannot be loaded", f.rel)
		}
		s.scene.Map, s.refCache = f.rel, nil
		s.dirty = true
		return s.scene.Root, nil
	}
	return nil, errors.New("this kind of file cannot be placed in a scene")
}

// dropOnTree turns a drop target of the tree into a fileDrop. Scripts and
// maps act on the node of the row. An image dropped on the middle of a Sprite
// row replaces the Sprite's texture; with asChild (Alt held) it is added as a
// new child Sprite instead (dropping on the upper or lower part of the row adds
// a sibling).
func (s *Studio) dropOnTree(rel string, kind projfs.Kind, t dropTarget, asChild bool) fileDrop {
	f := fileDrop{rel: rel, kind: kind, parent: t.Parent, index: t.Index}
	if t.Kind == dropInto && t.Parent != nil {
		if ontoOnly(kind) || (t.Parent.Kind == scene.KindSprite && !asChild) {
			f.onto = t.Parent
		}
	}
	return f
}

// dropFile applies a file dropped on the viewport at screen position mx, my: a
// script goes to the object under the cursor, an image to the sprite under the
// cursor (or becomes a new sprite there), an object becomes an Instance there.
func (s *Studio) dropFile(rel string, kind projfs.Kind, mx, my int) {
	if !image.Pt(mx, my).In(s.vp) {
		return
	}
	if s.mode == ModeUI {
		s.Logf("The UI view shows the UI only: switch the viewport to 2D to drop %s there, or drop it on the Scene tree.", rel)
		return
	}
	wx, wy := s.toWorld(mx, my)
	hit := s.hit(wx, wy)
	f := fileDrop{rel: rel, kind: kind}
	switch kind {
	case projfs.KindCode:
		f.onto = hit
		if hit == nil {
			s.Logf("Cannot use %s: there is no object under the cursor.", rel)
			return
		}
	case projfs.KindImage, projfs.KindObject:
		if kind == projfs.KindImage && hit != nil && hit.Kind == scene.KindSprite {
			f.onto = hit
			break
		}
		parent, err := s.viewportParent(wx, wy)
		if err != nil {
			s.Logf("Cannot place %s: %v", rel, err)
			return
		}
		f.parent, f.index = parent, len(parent.Children)
		px, py := parent.WorldPos()
		f.x, f.y = wx-px, wy-py
		if kind == projfs.KindImage {
			if img := s.tex.get(rel); img != nil { // the sprite is centered on the cursor
				f.x -= img.Bounds().Dx() / 2
				f.y -= img.Bounds().Dy() / 2
			}
		}
	default:
		return // scenes, maps and the rest are not dropped on the viewport
	}
	n, err := s.placeFile(f)
	if err != nil {
		s.Logf("Cannot place %s: %v", rel, err)
		return
	}
	s.sel = n
}

// viewportParent returns the node new things dropped at a world position go
// to: the root, or in an optimized map the chunk that contains the position.
func (s *Studio) viewportParent(wx, wy int) (*scene.Node, error) {
	sc := s.scene
	if sc.Type != scene.DocMap || !sc.Optimization {
		return sc.Root, nil
	}
	size := sc.ChunkSize()
	cx, cy := floorDiv(wx, size), floorDiv(wy, size)
	for _, c := range sc.Root.Children {
		if c.Kind == scene.KindChunk && c.CX == cx && c.CY == cy {
			return c, nil
		}
	}
	return nil, errors.New("there is no chunk here: add one with + Chunk")
}

// dropLabel is the text shown next to a drag for what it will do.
func dropLabel(verb string, t dropTarget, rows []treeRow) string {
	if t.Row < 0 || t.Row >= len(rows) {
		return verb
	}
	name := rows[t.Row].n.Name
	switch t.Kind {
	case dropBefore:
		return verb + " before " + name
	case dropAfter:
		return verb + " after " + name
	case dropFirst:
		return verb + " into " + name + " (first)"
	case dropInto:
		return verb + " into " + name
	}
	return verb
}

// dropAssign applies a project file to an existing node (the Assign button).
func (s *Studio) dropAssign(rel string, kind projfs.Kind, onto *scene.Node) {
	if n, err := s.placeFile(fileDrop{rel: rel, kind: kind, onto: onto}); err != nil {
		s.Logf("Cannot use %s: %v", rel, err)
	} else {
		s.Logf("%s: %s", n.Name, rel)
	}
}

// freeThemeName returns a theme name that is not taken: theme, theme2, ...
func (s *Studio) freeThemeName() string {
	return uniqueKey("theme", func(k string) bool {
		abs := projfs.Resolve(s.proj.dir, themePath(k))
		return abs != "" && projfs.IsRegular(abs)
	})
}
