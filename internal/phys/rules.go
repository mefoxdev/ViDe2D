package phys

import (
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"
)

// Rule is one collision rule. The text forms are
//
//	all            everything
//	all.<tag>      any object that has the script tag <tag>
//	<object>       instances of the object document <object> (see ObjectName)
//	<object>.<tag> instances of that object that have the tag
//
// each optionally prefixed with "-", which turns it into a prohibition.
type Rule struct {
	Not    bool   // "-": do not collide
	All    bool   // the object part is "all"
	Object string // the object name, "" when All
	Tag    string // "" means any tag
}

// String returns the canonical text of the rule.
func (r Rule) String() string {
	var b strings.Builder
	if r.Not {
		b.WriteByte('-')
	}
	if r.All {
		b.WriteString("all")
	} else {
		b.WriteString(r.Object)
	}
	if r.Tag != "" {
		b.WriteByte('.')
		b.WriteString(r.Tag)
	}
	return b.String()
}

// ParseRule parses one rule. The error message says what is wrong.
func ParseRule(s string) (Rule, error) {
	var r Rule
	if utf8.RuneCountInString(s) > MaxRuleLen {
		return r, fmt.Errorf("collision rule is longer than %d characters", MaxRuleLen)
	}
	orig := s
	if strings.HasPrefix(s, "-") {
		r.Not, s = true, s[1:]
	}
	if s == "" {
		return r, fmt.Errorf("collision rule %q is empty: write all, all.<tag>, <object> or <object>.<tag>, optionally with a leading -", orig)
	}
	name, tag, hasDot := strings.Cut(s, ".")
	if !nameOK(name) {
		return r, fmt.Errorf("collision rule %q: bad object name %q (no dots, no leading or trailing spaces, up to %d characters)", orig, name, MaxName)
	}
	if hasDot {
		if tag == "" {
			return r, fmt.Errorf("collision rule %q: nothing after the dot (write all.<tag> or <object>.<tag>)", orig)
		}
		if !nameOK(tag) {
			return r, fmt.Errorf("collision rule %q: bad tag %q (no dots, no leading or trailing spaces, up to %d characters)", orig, tag, MaxName)
		}
		r.Tag = tag
	}
	if name == "all" {
		r.All = true
	} else {
		r.Object = name
	}
	return r, nil
}

// Match reports whether an object of the document obj ("" for an object that is
// not an instance) with the script tags tags is meant by the rule. The Not flag
// is not looked at.
func (r Rule) Match(obj string, tags []string) bool {
	if !r.All && r.Object != obj {
		return false
	}
	if r.Tag == "" {
		return true
	}
	for _, t := range tags {
		if t == r.Tag {
			return true
		}
	}
	return false
}

// RuleSet is a compiled collide list.
type RuleSet struct {
	rules   []Rule
	hasPlus bool
	key     string
}

// CompileRules parses the list. An empty list is the rule set "all".
func CompileRules(list []string) (*RuleSet, error) {
	if len(list) > MaxCollide {
		return nil, fmt.Errorf("a body has more than %d collision rules", MaxCollide)
	}
	rs := &RuleSet{}
	seen := map[string]bool{}
	for _, s := range list {
		r, err := ParseRule(s)
		if err != nil {
			return nil, err
		}
		c := r.String()
		if seen[c] {
			continue
		}
		seen[c] = true
		rs.rules = append(rs.rules, r)
		if !r.Not {
			rs.hasPlus = true
		}
	}
	sort.Slice(rs.rules, func(i, j int) bool { return rs.rules[i].String() < rs.rules[j].String() })
	keys := make([]string, len(rs.rules))
	for i, r := range rs.rules {
		keys[i] = r.String()
	}
	rs.key = strings.Join(keys, "\n")
	return rs, nil
}

// Key is the canonical text of the set: equal sets (any order, duplicates
// removed) have equal keys. The runtime uses it to share and cache sets.
func (rs *RuleSet) Key() string { return rs.key }

// Rules returns the rules in canonical order.
func (rs *RuleSet) Rules() []Rule { return append([]Rule(nil), rs.rules...) }

// Allows reports whether a body with this collide list wants to collide with an
// object of document obj that has the tags. A prohibition that matches always
// wins. Without any allowing rule everything not prohibited is allowed ("all"
// is implied); with allowing rules only what one of them matches is.
func (rs *RuleSet) Allows(obj string, tags []string) bool {
	allowed := !rs.hasPlus
	for _, r := range rs.rules {
		if !r.Match(obj, tags) {
			continue
		}
		if r.Not {
			return false
		}
		allowed = true
	}
	return allowed
}

// Objects lists the object names the rules mention, sorted and without
// duplicates; the checkers use it to warn about names no document has.
func Objects(list []string) []string {
	set := map[string]bool{}
	for _, s := range list {
		if r, err := ParseRule(s); err == nil && !r.All {
			set[r.Object] = true
		}
	}
	out := make([]string, 0, len(set))
	for o := range set {
		out = append(out, o)
	}
	sort.Strings(out)
	return out
}

// Suggest lists rules to offer when someone writes a collide list or a
// "when collide" handler: "all", then "all.<tag>" for each tag, then each
// object name, then "<object>.<tag>" for each object and tag. With minus set,
// every rule also comes in its prohibiting form ("-all", ...) right after it.
// Names that cannot appear in a rule are left out. At most limit rules
// are returned (0 means no limit).
func Suggest(objects, tags []string, minus bool, limit int) []string {
	var out []string
	add := func(r string) bool {
		if _, err := ParseRule(r); err != nil {
			return true
		}
		out = append(out, r)
		if minus {
			out = append(out, "-"+r)
		}
		return limit <= 0 || len(out) < limit
	}
	if !add("all") {
		return trimTo(out, limit)
	}
	for _, t := range tags {
		if !add("all." + t) {
			return trimTo(out, limit)
		}
	}
	for _, o := range objects {
		if !add(o) {
			return trimTo(out, limit)
		}
	}
	for _, o := range objects {
		for _, t := range tags {
			if !add(o + "." + t) {
				return trimTo(out, limit)
			}
		}
	}
	return trimTo(out, limit)
}

func trimTo(s []string, n int) []string {
	if n > 0 && len(s) > n {
		return s[:n]
	}
	return s
}
