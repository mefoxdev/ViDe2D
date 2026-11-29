// Package project reads and writes ViDe-studio scene files (JSON, versioned).
//
// This is an editor-side format; the runtime contract lives in pkg/formats.
package project

import (
	"encoding/json"
	"errors"
	"fmt"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/mefoxdev/vide-formats/assets"
	"github.com/mefoxdev/vide-formats/phys"
	"github.com/mefoxdev/vide-formats/projfs"
	"github.com/mefoxdev/vide-formats/scene"
	"github.com/mefoxdev/vide-formats/uispec"
)

// Version is the current file format version.
//
// Version 1 stored texture paths relative to an assets/ folder and script
// paths relative to a scripts/ folder; version 2 stores both relative to the
// project folder. Version 1 files are upgraded on load.
//
// Version 3 adds the document type (scene, object or map), tile_size, the
// scene's map, instances of objects and map chunks. Older files are scenes.
//
// Version 4 adds the scene's view (size of the visible world) and tick_rate.
//
// Version 5 adds the node flag "alive" (simulate while the map chunk is
// unloaded). Only Node, Sprite, Text and Instance nodes inside map chunks may
// have it; files older than version 5 load with alive=false.
//
// Version 6 adds the node kinds Body and Collider (collision bodies, see
// docs/physics.md): the Body fields "body" (trigger, script, physics, collide)
// and the Collider field "shape" (rect, circle or mask). Files older than
// version 6 cannot contain them; they load unchanged (the upgrade from 5 is
// only the version number written on the next save).
//
// Version 7 adds the UI nodes (Canvas, Panel, Label, Button, ..., see
// docs/ui.md) with their "ui" object, the scene fields "ui_scale" and "theme",
// and the document type "theme" (see UnmarshalTheme). Files older than
// version 7 cannot contain them and load unchanged; Marshal still writes the
// lowest version a document needs (5, 6 or 7).
//
// Version 8 adds more UI kinds (Separator, ColorRect, RadioButton, OptionButton,
// TabContainer, SpinBox, TextArea, FlowBox, AspectRatio, HSplit, VSplit, Spinner,
// Menu, Dialog) and the matching "ui" fields. Marshal writes 8 only for a document
// that uses one of them; a document with the older UI kinds stays at 7.
const Version = 8

const (
	maxDepth = 64
	maxNodes = 100_000
	maxText  = 10_000
	maxTag   = 64

	maxChunkCoord = 4096
)

type file struct {
	Version   int    `json:"version"`
	Type      string `json:"type,omitempty"`
	ImageMode string `json:"image_mode,omitempty"`
	TileSize  int    `json:"tile_size,omitempty"`
	Map       string `json:"map,omitempty"`
	// Optimization is a map parameter; a map file without it is optimized.
	Optimization *bool `json:"optimization,omitempty"`
	// View and TickRate are scene parameters; missing values mean 320×180 and 60.
	View     *view `json:"view,omitempty"`
	TickRate int   `json:"tick_rate,omitempty"`
	// UIScale and Theme are scene parameters of the UI layer (version 7).
	UIScale float64 `json:"ui_scale,omitempty"`
	Theme   string  `json:"theme,omitempty"`
	Scene   *node   `json:"scene"`
}

type view struct {
	W int `json:"w"`
	H int `json:"h"`
}

const maxView = 16384

type node struct {
	Name     string       `json:"name"`
	Kind     string       `json:"kind"`
	X        int          `json:"x"`
	Y        int          `json:"y"`
	W        int          `json:"w,omitempty"`
	H        int          `json:"h,omitempty"`
	Color    string       `json:"color,omitempty"`
	Texture  string       `json:"texture,omitempty"`
	Tag      string       `json:"tag,omitempty"`
	Script   string       `json:"script,omitempty"`
	Template bool         `json:"template,omitempty"`
	Alive    bool         `json:"alive,omitempty"`
	Body     *body        `json:"body,omitempty"`
	Shape    *shape       `json:"shape,omitempty"`
	Text     string       `json:"text,omitempty"`
	FontSize int          `json:"font_size,omitempty"`
	Ref      string       `json:"ref,omitempty"`
	Chunk    *[2]int      `json:"chunk,omitempty"`
	UI       *uispec.JSON `json:"ui,omitempty"`
	Children []*node      `json:"children,omitempty"`
}

// body is the "body" object of a Body node. A solid body is the default; the
// presets of docs/physics.md are combinations of these flags.
type body struct {
	Trigger bool     `json:"trigger,omitempty"`
	Script  bool     `json:"script,omitempty"`
	Physics bool     `json:"physics,omitempty"`
	Collide []string `json:"collide,omitempty"`
}

// shape is the "shape" object of a Collider node.
type shape struct {
	Type   string `json:"type"`
	W      int    `json:"w,omitempty"`
	H      int    `json:"h,omitempty"`
	R      int    `json:"r,omitempty"`
	Mask   string `json:"mask,omitempty"`
	Source string `json:"source,omitempty"`
}

// VersionFor returns the lowest format version that can hold the scene: 7 when
// it has UI nodes or UI settings, 6 when it has Body or Collider nodes, 5 otherwise. Marshal writes it, so that merely
// saving a document does not make it unreadable for older studios and runtimes.
func VersionFor(s *scene.Scene) int {
	if v := scene.UIVersion(s.Root); v > 0 {
		return v
	}
	if s.HasUI() {
		return 7
	}
	if scene.HasBodies(s.Root) || (s.Type == scene.DocObject && s.Root.Kind != scene.KindNode) {
		return 6
	}
	return 5
}

// Marshal serializes a scene.
func Marshal(s *scene.Scene) ([]byte, error) {
	f := file{Version: VersionFor(s), Type: string(s.Type), ImageMode: string(s.ImageMode), TileSize: s.TileSize, Map: s.Map, Optimization: mapOpt(s), Scene: toNode(s.Root)}
	if s.Type == scene.DocScene {
		f.View, f.TickRate = &view{s.ViewW, s.ViewH}, s.TickRate
		f.UIScale, f.Theme = s.UIScale, s.Theme
	}
	return json.MarshalIndent(f, "", "  ")
}

func mapOpt(s *scene.Scene) *bool {
	if s.Type != scene.DocMap {
		return nil
	}
	v := s.Optimization
	return &v
}

func toNode(n *scene.Node) *node {
	o := &node{Name: n.Name, Kind: string(n.Kind), X: n.X, Y: n.Y}
	o.Tag, o.Script, o.Template = n.Tag, n.Script, n.Template
	o.Alive = n.Alive && scene.CanBeAlive(n) // a flag that cannot work is not saved
	switch n.Kind {
	case scene.KindText:
		o.Text, o.FontSize = n.Text, n.FontSize
	case scene.KindInstance:
		o.Ref = n.Ref
	case scene.KindChunk:
		o.Chunk = &[2]int{n.CX, n.CY}
	case scene.KindBody:
		b := n.Body
		if b == nil {
			b = &phys.Body{}
		}
		o.Body = &body{Trigger: b.Trigger, Script: b.Script, Physics: b.Physics, Collide: b.Collide}
	case scene.KindCollider:
		if sh := n.Shape; sh != nil {
			o.Shape = &shape{Type: string(sh.Kind), W: sh.W, H: sh.H, R: sh.R, Mask: sh.Mask, Source: sh.Source}
		}
	}
	if n.UI != nil && scene.IsUIKind(n.Kind) {
		o.UI = uispec.ToJSON(uispec.Kind(n.Kind), n.UI)
	}
	if n.HasBox() {
		o.W, o.H = n.W, n.H
		o.Texture = n.Texture
		o.Color = fmt.Sprintf("#%02x%02x%02x", n.Color.R, n.Color.G, n.Color.B)
	}
	for _, c := range n.Children {
		o.Children = append(o.Children, toNode(c))
	}
	return o
}

// FileVersion returns the format version a file declares (0 if it has none or
// is not JSON), without parsing the rest. Editors use it to tell the user that
// saving will upgrade an older file.
func FileVersion(data []byte) int {
	var v struct {
		Version int `json:"version"`
	}
	if json.Unmarshal(data, &v) != nil {
		return 0
	}
	return v.Version
}

// Unmarshal parses and validates a scene file.
func Unmarshal(data []byte) (*scene.Scene, error) {
	var f file
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("invalid project file: %w", err)
	}
	if f.Version < 1 {
		return nil, errors.New("invalid project file: missing version")
	}
	if f.Version > Version {
		return nil, fmt.Errorf("project file version %d is newer than supported (%d)", f.Version, Version)
	}
	if f.Scene == nil || f.Scene.Name == "" {
		return nil, errors.New("invalid project file: missing scene root")
	}
	s := scene.New(f.Scene.Name)
	if f.Type == uispec.DocTheme {
		return nil, errors.New("invalid project file: this is a theme document, not a scene (use UnmarshalTheme)")
	}
	switch t := scene.DocType(f.Type); t {
	case "":
	case scene.DocScene, scene.DocObject, scene.DocMap:
		s.Type = t
	default:
		return nil, fmt.Errorf("invalid project file: unknown type %q", f.Type)
	}
	if s.Type == scene.DocMap {
		s.Optimization = f.Optimization == nil || *f.Optimization // default: optimized
	} else if f.Optimization != nil {
		return nil, errors.New("invalid project file: only maps have the optimization parameter")
	}
	if f.View != nil || f.TickRate != 0 {
		if s.Type != scene.DocScene {
			return nil, errors.New("invalid project file: only scenes have view and tick_rate")
		}
		if v := f.View; v != nil {
			if v.W < 1 || v.W > maxView || v.H < 1 || v.H > maxView {
				return nil, fmt.Errorf("invalid project file: bad view %dx%d", v.W, v.H)
			}
			s.ViewW, s.ViewH = v.W, v.H
		}
		if f.TickRate != 0 {
			if !scene.ValidTickRate(f.TickRate) {
				return nil, fmt.Errorf("invalid project file: tick_rate must be 60, 90 or 120, got %d", f.TickRate)
			}
			s.TickRate = f.TickRate
		}
	}
	if f.UIScale != 0 || f.Theme != "" {
		if f.Version < 7 {
			return nil, fmt.Errorf("invalid project file: ui_scale and theme need format version 7 (the file is version %d)", f.Version)
		}
		if s.Type != scene.DocScene {
			return nil, errors.New("invalid project file: only scenes have ui_scale and theme")
		}
		if math.IsNaN(f.UIScale) || f.UIScale < 0 || f.UIScale > 8 || (f.UIScale != 0 && f.UIScale < 0.5) {
			return nil, fmt.Errorf("invalid project file: ui_scale must be 0 (auto) or between 0.5 and 8, got %v", f.UIScale)
		}
		if f.Theme != "" && !validDocRef(f.Theme, uispec.ThemesDir) {
			return nil, fmt.Errorf("invalid project file: bad theme path %q (themes live in %s)", f.Theme, uispec.ThemesDir)
		}
		s.UIScale, s.Theme = f.UIScale, f.Theme
	}
	if f.TileSize != 0 {
		if f.TileSize < 1 || f.TileSize > 256 {
			return nil, fmt.Errorf("invalid project file: bad tile_size %d", f.TileSize)
		}
		s.TileSize = f.TileSize
	}
	if f.Map != "" {
		if s.Type != scene.DocScene {
			return nil, errors.New("invalid project file: only scenes can use a map")
		}
		if !validDocRef(f.Map, projfs.MapsDir) {
			return nil, fmt.Errorf("invalid project file: bad map path %q", f.Map)
		}
		s.Map = f.Map
	}
	switch m := scene.ImageMode(f.ImageMode); m {
	case "":
	case scene.ImagePixel, scene.ImageNormal:
		s.ImageMode = m
	default:
		return nil, fmt.Errorf("invalid project file: unknown image_mode %q", f.ImageMode)
	}
	count := 1
	root := f.Scene
	s.Root.X, s.Root.Y = root.X, root.Y
	if root.Template {
		return nil, errors.New("invalid project file: the scene root cannot be a template")
	}
	if root.UI != nil || scene.IsUIKind(scene.Kind(root.Kind)) {
		return nil, errors.New("invalid project file: the root cannot be a UI node (put a Canvas under it)")
	}
	if root.Shape != nil || root.Kind == string(scene.KindCollider) {
		return nil, errors.New("invalid project file: the root cannot be a Collider")
	}
	// The root of an object document may be a Sprite, a Text or a Body (version 6):
	// an instance of the object then is that node. Scenes and maps have a plain root.
	rootKind := scene.Kind(root.Kind)
	if s.Type == scene.DocObject && f.Version >= 6 {
		switch rootKind {
		case "", scene.KindNode:
		case scene.KindSprite, scene.KindText, scene.KindBody:
			s.Root.Kind = rootKind
		default:
			return nil, fmt.Errorf("invalid project file: an object cannot be based on a %q node", root.Kind)
		}
		if root.Body != nil && s.Root.Kind != scene.KindBody {
			return nil, errors.New("invalid project file: only a Body has a body")
		}
	} else if root.Body != nil || rootKind == scene.KindBody {
		return nil, errors.New("invalid project file: only an object can have a Body as its root")
	}
	if f.Version == 1 {
		upgradeV1(root, 0)
	}
	if err := applyMeta(s.Root, root); err != nil {
		return nil, err
	}
	if s.Root.Kind != scene.KindNode {
		if err := fillText(s.Root, root); err != nil {
			return nil, err
		}
		if err := fillBox(s.Root, root); err != nil {
			return nil, err
		}
		if err := buildPhys(s.Root, root, nil); err != nil {
			return nil, err
		}
	}
	if err := build(s, s.Root, root.Children, 1, &count, f.Version); err != nil {
		return nil, err
	}
	if err := validateStructure(s); err != nil {
		return nil, err
	}
	if err := s.CheckStructure(); err != nil { // the same rules editors check before saving
		return nil, fmt.Errorf("invalid project file: %w", err)
	}
	return s, nil
}

func build(s *scene.Scene, parent *scene.Node, kids []*node, depth int, count *int, version int) error {
	if depth > maxDepth {
		return errors.New("invalid project file: scene is nested too deeply")
	}
	for _, k := range kids {
		if k == nil {
			return errors.New("invalid project file: null node")
		}
		if *count++; *count > maxNodes {
			return errors.New("invalid project file: too many nodes")
		}
		kind := scene.Kind(k.Kind)
		switch kind {
		case scene.KindNode, scene.KindSprite, scene.KindText, scene.KindInstance, scene.KindChunk:
		case scene.KindBody, scene.KindCollider:
			if version < 6 {
				return fmt.Errorf("invalid project file: node kind %q needs format version 6 (the file is version %d)", k.Kind, version)
			}
		case scene.KindCanvas, scene.KindPanel, scene.KindLabel, scene.KindButton, scene.KindCheckBox, scene.KindSlider,
			scene.KindProgressBar, scene.KindImage, scene.KindTextInput, scene.KindHBox, scene.KindVBox, scene.KindGrid,
			scene.KindMargin, scene.KindCenter, scene.KindScroll, scene.KindSpacer, scene.KindItemList, scene.KindPopup,
			scene.KindSeparator, scene.KindColorRect, scene.KindRadioButton, scene.KindOptionButton, scene.KindTabContainer,
			scene.KindSpinBox, scene.KindTextArea, scene.KindFlowBox, scene.KindAspectRatio, scene.KindHSplit, scene.KindVSplit,
			scene.KindSpinner, scene.KindMenu, scene.KindDialog:
			if need := uispec.MinVersion(uispec.Kind(k.Kind)); version < need {
				return fmt.Errorf("invalid project file: node kind %q needs format version %d (the file is version %d)", k.Kind, need, version)
			}
		default:
			return fmt.Errorf("invalid project file: unknown node kind %q", k.Kind)
		}
		if k.Name == "" {
			return errors.New("invalid project file: node without a name")
		}
		n := s.Add(parent, kind, k.Name)
		n.X, n.Y = k.X, k.Y
		if err := applyMeta(n, k); err != nil {
			return err
		}
		if err := fillText(n, k); err != nil {
			return err
		}
		switch kind {
		case scene.KindInstance:
			if !validDocRef(k.Ref, projfs.ObjectsDir) {
				return fmt.Errorf("invalid project file: %q has a bad object reference %q", k.Name, k.Ref)
			}
			if len(k.Children) > 0 {
				return fmt.Errorf("invalid project file: instance %q cannot have children", k.Name)
			}
			n.Ref = k.Ref
		case scene.KindChunk:
			if k.Chunk == nil || abs(k.Chunk[0]) > maxChunkCoord || abs(k.Chunk[1]) > maxChunkCoord {
				return fmt.Errorf("invalid project file: chunk %q has bad coordinates", k.Name)
			}
			n.CX, n.CY = k.Chunk[0], k.Chunk[1]
			n.X, n.Y = s.ChunkOrigin(n)
		}
		if err := fillBox(n, k); err != nil {
			return err
		}
		if err := buildPhys(n, k, parent); err != nil {
			return err
		}
		if err := buildUI(n, k); err != nil {
			return err
		}
		if k.Alive && version >= 5 {
			if !scene.CanBeAlive(n) {
				return fmt.Errorf("invalid project file: %q cannot be alive: only nodes, sprites, texts and instances inside map chunks can", k.Name)
			}
			n.Alive = true
		}
		if err := build(s, n, k.Children, depth+1, count, version); err != nil {
			return err
		}
	}
	return nil
}

// fillText copies the text fields of a Text node.
func fillText(n *scene.Node, k *node) error {
	if n.Kind != scene.KindText {
		return nil
	}
	if utf8.RuneCountInString(k.Text) > maxText {
		return fmt.Errorf("invalid project file: text of %q is too long", k.Name)
	}
	n.Text = k.Text
	if k.FontSize == 0 {
		k.FontSize = 10
	}
	if k.FontSize < 1 || k.FontSize > 256 {
		return fmt.Errorf("invalid project file: text %q has a bad font_size", k.Name)
	}
	n.FontSize = k.FontSize
	return nil
}

// fillBox copies size, texture and color of a Sprite or Text node.
func fillBox(n *scene.Node, k *node) error {
	kind := n.Kind
	if kind != scene.KindSprite && kind != scene.KindText {
		return nil
	}
	if k.W < 1 || k.H < 1 {
		return fmt.Errorf("invalid project file: %q has a non-positive size", k.Name)
	}
	n.W, n.H = k.W, k.H
	if k.Texture != "" && kind != scene.KindSprite {
		return fmt.Errorf("invalid project file: %q: only sprites have textures", k.Name)
	}
	if k.Texture != "" {
		if !assets.ValidPath(k.Texture) {
			return fmt.Errorf("invalid project file: sprite %q: bad texture path %q", k.Name, k.Texture)
		}
		n.Texture = k.Texture
	}
	if k.Color != "" {
		c, err := parseColor(k.Color)
		if err != nil {
			return fmt.Errorf("invalid project file: sprite %q: %w", k.Name, err)
		}
		n.Color = c
	}
	return nil
}

// buildPhys validates and copies the fields of Body and Collider nodes, and
// rejects them on other kinds.
func buildPhys(n *scene.Node, k *node, parent *scene.Node) error {
	if k.Body != nil && n.Kind != scene.KindBody {
		return fmt.Errorf("invalid project file: %q: only Body nodes have a body", k.Name)
	}
	if k.Shape != nil && n.Kind != scene.KindCollider {
		return fmt.Errorf("invalid project file: %q: only Collider nodes have a shape", k.Name)
	}
	switch n.Kind {
	case scene.KindBody:
		b := &phys.Body{}
		if kb := k.Body; kb != nil {
			b = &phys.Body{Trigger: kb.Trigger, Script: kb.Script, Physics: kb.Physics, Collide: append([]string(nil), kb.Collide...)}
		}
		if err := b.Validate(); err != nil {
			return fmt.Errorf("invalid project file: body %q: %w", k.Name, err)
		}
		n.Body = b
		if n := countKind(k.Children, string(scene.KindCollider)); n > phys.MaxColliders {
			return fmt.Errorf("invalid project file: body %q has %d colliders, at most %d", k.Name, n, phys.MaxColliders)
		}
	case scene.KindCollider:
		if parent == nil || parent.Kind != scene.KindBody {
			return fmt.Errorf("invalid project file: collider %q must be a direct child of a Body", k.Name)
		}
		if len(k.Children) > 0 {
			return fmt.Errorf("invalid project file: collider %q cannot have children", k.Name)
		}
		if k.Script != "" || k.Tag != "" || k.Template {
			return fmt.Errorf("invalid project file: collider %q cannot have a script, a tag or the template flag", k.Name)
		}
		if k.Shape == nil {
			return fmt.Errorf("invalid project file: collider %q has no shape", k.Name)
		}
		sh := &phys.Shape{Kind: phys.ShapeKind(k.Shape.Type), W: k.Shape.W, H: k.Shape.H, R: k.Shape.R, Mask: k.Shape.Mask, Source: k.Shape.Source}
		prims, err := sh.Prims() // decodes and bakes a mask: a bad one fails here, not in the middle of the game
		if err != nil {
			return fmt.Errorf("invalid project file: collider %q: %w", k.Name, err)
		}
		n.Shape = sh
		total := len(prims)
		for _, c := range parent.Colliders() {
			if c != n {
				if p, err := c.Shape.Prims(); err == nil {
					total += len(p)
				}
			}
		}
		if total > phys.MaxBodyPrims {
			return fmt.Errorf("invalid project file: body %q has more than %d collision rectangles in all its colliders", parent.Name, phys.MaxBodyPrims)
		}
	}
	return nil
}

// buildUI validates and copies the "ui" object of a UI node and rejects it on
// other kinds.
func buildUI(n *scene.Node, k *node) error {
	if !scene.IsUIKind(n.Kind) {
		if k.UI != nil {
			return fmt.Errorf("invalid project file: %q: only UI nodes have ui properties", k.Name)
		}
		return nil
	}
	if k.W != 0 || k.H != 0 || k.Texture != "" || k.Color != "" || k.Text != "" || k.FontSize != 0 || k.X != 0 || k.Y != 0 {
		return fmt.Errorf("invalid project file: %q: a UI node is placed and drawn by its ui properties (anchors, offsets, ...), not by x, y, w, h, color, texture, text", k.Name)
	}
	if k.Template || k.Alive || k.Body != nil || k.Shape != nil {
		return fmt.Errorf("invalid project file: %q: a UI node cannot be a template, alive, or have a body or shape", k.Name)
	}
	p, err := uispec.FromJSON(uispec.Kind(n.Kind), k.UI)
	if err != nil {
		return fmt.Errorf("invalid project file: %q: %w", k.Name, err)
	}
	if err := CheckUIRefs(p); err != nil {
		return fmt.Errorf("invalid project file: %q: %w", k.Name, err)
	}
	n.UI = p
	return nil
}

// CheckUIRefs checks the project paths in the properties of a UI node: texture
// and icon are image paths, theme is a document in game/themes. The loader
// and the studio's inspector both call it, so what the inspector accepts is
// what a saved file may contain.
func CheckUIRefs(p *uispec.Props) error {
	if p.Texture != "" && !assets.ValidPath(p.Texture) {
		return fmt.Errorf("bad texture path %q", p.Texture)
	}
	if p.Icon != "" && !assets.ValidPath(p.Icon) {
		return fmt.Errorf("bad icon path %q", p.Icon)
	}
	if p.Theme != "" && !ValidThemeRef(p.Theme) {
		return fmt.Errorf("bad theme path %q (themes live in %s and end with %s)", p.Theme, uispec.ThemesDir, projfs.DocExt)
	}
	return nil
}

// ValidThemeRef reports whether ref can name a theme document.
func ValidThemeRef(ref string) bool { return validDocRef(ref, uispec.ThemesDir) }

func countKind(kids []*node, kind string) int {
	n := 0
	for _, k := range kids {
		if k != nil && k.Kind == kind {
			n++
		}
	}
	return n
}

// upgradeV1 rewrites version 1 paths to project-relative ones.
func upgradeV1(n *node, depth int) {
	if n == nil || depth > maxDepth+1 {
		return
	}
	if n.Texture != "" {
		n.Texture = "assets/" + n.Texture
	}
	if n.Script != "" {
		n.Script = "scripts/" + n.Script
	}
	for _, c := range n.Children {
		upgradeV1(c, depth+1)
	}
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// validDocRef reports whether ref is a project-relative path to a document
// ("….vide.json") inside folder dir.
func validDocRef(ref, dir string) bool {
	return projfs.ValidRel(ref) && strings.HasPrefix(ref, dir+"/") && strings.HasSuffix(strings.ToLower(ref), projfs.DocExt)
}

// validateStructure checks rules that depend on the document type: maps hold
// only chunks (each at a unique spot, content inside the chunk), and other
// documents have no chunks.
func validateStructure(s *scene.Scene) error {
	if s.Type != scene.DocMap {
		var bad *scene.Node
		s.Root.Walk(func(n *scene.Node, _ int) {
			if n.Kind == scene.KindChunk && bad == nil {
				bad = n
			}
		})
		if bad != nil {
			return fmt.Errorf("invalid project file: chunk %q is only allowed in maps", bad.Name)
		}
		return nil
	}
	var nested *scene.Node
	s.Root.Walk(func(n *scene.Node, _ int) {
		if n.Kind == scene.KindChunk && n.Parent != s.Root && nested == nil {
			nested = n
		}
	})
	if nested != nil {
		return fmt.Errorf("invalid project file: chunk %q must be placed directly in the map", nested.Name)
	}
	seen := map[[2]int]bool{}
	size := s.ChunkSize()
	for _, c := range s.Root.Children {
		if c.Kind != scene.KindChunk {
			if s.Optimization {
				return fmt.Errorf("invalid project file: an optimized map can only contain chunks, found %q", c.Name)
			}
			continue
		}
		key := [2]int{c.CX, c.CY}
		if seen[key] {
			return fmt.Errorf("invalid project file: two chunks at %d,%d", c.CX, c.CY)
		}
		seen[key] = true
		if s.Optimization {
			if msg := scene.ChunkOverflow(c, size); msg != "" {
				return fmt.Errorf("invalid project file: %s", msg)
			}
		}
	}
	return nil
}

// applyMeta validates and copies the tag, script and template fields.
func applyMeta(n *scene.Node, k *node) error {
	if utf8.RuneCountInString(k.Tag) > maxTag || strings.ContainsFunc(k.Tag, unicode.IsControl) {
		return fmt.Errorf("invalid project file: %q has a bad tag", k.Name)
	}
	if k.Script != "" && !assets.ValidRelPath(k.Script, ".tdsl") {
		return fmt.Errorf("invalid project file: %q has a bad script path %q", k.Name, k.Script)
	}
	n.Tag, n.Script, n.Template = k.Tag, k.Script, k.Template
	return nil
}

func parseColor(s string) (color.RGBA, error) {
	var r, g, b uint8
	if _, err := fmt.Sscanf(s, "#%02x%02x%02x", &r, &g, &b); err != nil || len(s) != 7 {
		return color.RGBA{}, fmt.Errorf("bad color %q", s)
	}
	return color.RGBA{r, g, b, 0xff}, nil
}

// Save writes data plus a trailing newline to path atomically.
func Save(path string, data []byte) error { return WriteAtomic(path, append(data, '\n')) }

// WriteAtomic writes data to path atomically (temp file + rename).
func WriteAtomic(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".vide-save-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// Load reads and validates a scene file.
func Load(path string) (*scene.Scene, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Unmarshal(data)
}
