package phys

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Limits of the format. They are checked by the project loader and by Validate.
const (
	MaxCollide   = 64    // rules in the collide list of one body
	MaxRuleLen   = 140   // characters in one rule
	MaxName      = 64    // characters in an object name or a tag inside a rule
	MaxColliders = 32    // Collider children of one Body
	MaxRects     = 256   // rectangles a collider may bake into (rect and circle count as one)
	MaxMaskSide  = 1024  // width and height of a mask in pixels
	MaxRectSide  = 16384 // width and height of a rect collider
	MaxRadius    = 8192  // radius of a circle collider
	MaxBodyPrims = 4096  // primitives of all colliders of one body together
	MaskPixelOn  = 1     // value of a solid pixel in the decoded mask
)

// Body is the collision part of a Body node (Node.Body). The modes are flags;
// the presets of docs/physics.md are just flag sets (see Presets).
type Body struct {
	// Trigger makes the body an area: it blocks nothing and reports overlaps.
	// The opposite (the default) is solid.
	Trigger bool
	// Script lets scripts move the body with collisions ("move", "move and slide").
	Script bool
	// Physics is reserved for stage 3 (forces, gravity, bounce). It is stored and
	// validated now, the runtime does not act on it yet.
	Physics bool
	// Collide is the list of collision rules, see ParseRule. Empty means "all".
	Collide []string
}

// Solid reports whether the body blocks others.
func (b *Body) Solid() bool { return !b.Trigger }

// Clone returns a deep copy.
func (b *Body) Clone() *Body {
	if b == nil {
		return nil
	}
	c := *b
	c.Collide = append([]string(nil), b.Collide...)
	return &c
}

// Preset is a named flag set.
type Preset struct {
	Name string
	Body Body
}

// Presets are the five presets of the spec, in the order the studio lists them.
var Presets = []Preset{
	{"Static", Body{}},
	{"Kinematic", Body{Script: true}},
	{"PhysicsBody", Body{Physics: true}},
	{"Character", Body{Script: true, Physics: true}},
	{"Area", Body{Trigger: true}},
}

// PresetName returns the name of the preset whose flags b has (the collide list
// is not part of a preset), or "" for a combination that has no name.
func (b *Body) PresetName() string {
	for _, p := range Presets {
		if p.Body.Trigger == b.Trigger && p.Body.Script == b.Script && p.Body.Physics == b.Physics {
			return p.Name
		}
	}
	return ""
}

// Validate checks the flags and the collide list.
func (b *Body) Validate() error {
	if len(b.Collide) > MaxCollide {
		return fmt.Errorf("a body has more than %d collision rules", MaxCollide)
	}
	for _, r := range b.Collide {
		if _, err := ParseRule(r); err != nil {
			return err
		}
	}
	return nil
}

// nameOK reports whether s can be an object name or a tag inside a rule: not
// empty, not too long, no control characters, no dot (the dot separates object
// and tag), no space at the ends and no leading minus.
func nameOK(s string) bool {
	if s == "" || utf8.RuneCountInString(s) > MaxName || s[0] == '-' || strings.ContainsRune(s, '.') {
		return false
	}
	if strings.ContainsFunc(s, unicode.IsControl) || !utf8.ValidString(s) {
		return false
	}
	return s == strings.TrimSpace(s)
}

// ObjectName is the name an object document goes by in collision rules: the file
// name without folder and without the ".vide.json" ending.
func ObjectName(ref string) string {
	if i := strings.LastIndexByte(ref, '/'); i >= 0 {
		ref = ref[i+1:]
	}
	return strings.TrimSuffix(ref, ".vide.json")
}

// ApplyPreset sets the three mode flags to those of the named preset (see
// Presets) and keeps the collide list. It reports false for an unknown name.
func (b *Body) ApplyPreset(name string) bool {
	for _, p := range Presets {
		if p.Name == name {
			b.Trigger, b.Script, b.Physics = p.Body.Trigger, p.Body.Script, p.Body.Physics
			return true
		}
	}
	return false
}
