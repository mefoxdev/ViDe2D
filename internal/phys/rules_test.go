package phys

import (
	"strings"
	"testing"
)

func TestParseRule(t *testing.T) {
	good := map[string]Rule{
		"all":          {All: true},
		"-all":         {Not: true, All: true},
		"all.enemy":    {All: true, Tag: "enemy"},
		"-all.enemy":   {Not: true, All: true, Tag: "enemy"},
		"coin":         {Object: "coin"},
		"-coin":        {Not: true, Object: "coin"},
		"hero.player":  {Object: "hero", Tag: "player"},
		"-hero.player": {Not: true, Object: "hero", Tag: "player"},
		"my hero":      {Object: "my hero"},
		"a-b.c d":      {Object: "a-b", Tag: "c d"},
		"Игрок.враг":   {Object: "Игрок", Tag: "враг"},
	}
	for s, want := range good {
		got, err := ParseRule(s)
		if err != nil || got != want {
			t.Errorf("ParseRule(%q) = %+v, %v; want %+v", s, got, err, want)
		}
		if got.String() != s {
			t.Errorf("String() of %q = %q", s, got.String())
		}
	}
	bad := []string{"", "-", "--all", ".tag", "coin.", "a.b.c", " coin", "coin ", "coin. tag", "co\nin", "all..x", "-.x", strings.Repeat("x", 65), strings.Repeat("x", 141), "\xff"}
	for _, s := range bad {
		if r, err := ParseRule(s); err == nil {
			t.Errorf("ParseRule(%q) accepted: %+v", s, r)
		}
	}
}

func TestRuleSetAllows(t *testing.T) {
	type k struct {
		obj  string
		tags []string
	}
	coin, wall := k{"coin", nil}, k{"wall", []string{"solid"}}
	hero := k{"hero", []string{"player", "good"}}
	plain := k{"", nil}
	tests := []struct {
		rules []string
		kind  k
		want  bool
	}{
		{nil, coin, true},
		{nil, plain, true},
		{[]string{"all"}, hero, true},
		{[]string{"-all"}, hero, false},
		{[]string{"-all"}, plain, false},
		{[]string{"coin"}, coin, true},
		{[]string{"coin"}, wall, false},
		{[]string{"coin"}, plain, false},
		{[]string{"-coin"}, coin, false},
		{[]string{"-coin"}, wall, true}, // only prohibitions: all is implied
		{[]string{"all.solid"}, wall, true},
		{[]string{"all.solid"}, coin, false},
		{[]string{"all.player"}, hero, true},
		{[]string{"-all.player"}, hero, false},
		{[]string{"-all.player"}, wall, true},
		{[]string{"hero.player"}, hero, true},
		{[]string{"hero.enemy"}, hero, false},
		{[]string{"coin.player"}, hero, false}, // right tag, wrong object
		{[]string{"-hero.good"}, hero, false},
		{[]string{"-hero.bad"}, hero, true},
		{[]string{"all", "-coin"}, coin, false}, // a prohibition beats an allowance
		{[]string{"-coin", "all"}, coin, false},
		{[]string{"all", "-coin"}, wall, true},
		{[]string{"hero", "-all.good"}, hero, false},
		{[]string{"coin", "wall"}, wall, true},
		{[]string{"coin", "wall"}, hero, false},
		{[]string{"coin", "-all.solid"}, wall, false},
		{[]string{"coin", "coin"}, coin, true},
	}
	for _, tc := range tests {
		rs, err := CompileRules(tc.rules)
		if err != nil {
			t.Fatal(err)
		}
		if got := rs.Allows(tc.kind.obj, tc.kind.tags); got != tc.want {
			t.Errorf("%v allows %+v = %v, want %v", tc.rules, tc.kind, got, tc.want)
		}
	}
}

func TestRuleSetKeyCanonical(t *testing.T) {
	a, _ := CompileRules([]string{"b", "-a", "b"})
	b, _ := CompileRules([]string{"-a", "b"})
	if a.Key() != b.Key() {
		t.Fatalf("keys differ: %q %q", a.Key(), b.Key())
	}
	if _, err := CompileRules(make([]string, MaxCollide+1)); err == nil {
		t.Fatal("too many rules accepted")
	}
	if _, err := CompileRules([]string{"ok", "bad."}); err == nil {
		t.Fatal("bad rule accepted")
	}
	if got := Objects([]string{"-hero.x", "all", "coin", "hero", "bad."}); strings.Join(got, ",") != "coin,hero" {
		t.Fatalf("Objects = %v", got)
	}
}

func TestObjectName(t *testing.T) {
	if got := ObjectName("game/objects/hero.vide.json"); got != "hero" {
		t.Fatal(got)
	}
}

func FuzzParseRule(f *testing.F) {
	for _, s := range []string{"all", "-all.x", "a.b", "", "-", ".", "a b.c d", "\x00", "ё.я"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		r, err := ParseRule(s)
		if err != nil {
			return
		}
		// what is accepted round-trips and compiles
		if r.String() != s {
			t.Fatalf("%q parsed to %+v printed as %q", s, r, r.String())
		}
		r2, err := ParseRule(r.String())
		if err != nil || r2 != r {
			t.Fatalf("not stable: %q", s)
		}
		rs, err := CompileRules([]string{s})
		if err != nil {
			t.Fatal(err)
		}
		rs.Allows("x", []string{"y"})
	})
}
