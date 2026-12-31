package compile

import (
	"context"
	"testing"

	"github.com/korya/gotla/internal/source"
	s "github.com/korya/gotla/internal/syntax"
)

// The body precedes both bounds in the tree. The second bound repeats a
// token already interned as an identifier. The last literal is punctuation.
func rankUnit() *s.Unit {
	file, _ := source.New("Unit.tla", `TLC 17 xx "body" "domain" "xx" "+"`)
	return &s.Unit{Root: 1, Tree: &s.Tree{
		Tokens: s.Tokens{File: file, Items: []source.Range{
			{Start: 0, End: 3}, {Start: 4, End: 6}, {Start: 7, End: 9},
			{Start: 10, End: 16}, {Start: 17, End: 25}, {Start: 26, End: 30}, {Start: 31, End: 34},
		}},
		Nodes: []s.Node{
			{}, {Kind: s.Module, Child: 2}, {Kind: s.Extends, Next: 3},
			{Kind: s.Image, Child: 4, Next: 7}, {Kind: s.Literal, Head: 3, Next: 5},
			{Kind: s.Literal, Head: 4, Next: 6}, {Kind: s.Literal, Head: 5}, {Kind: s.Literal, Head: 6},
		},
	}}
}

func TestLookupRanks(t *testing.T) {
	u := rankUnit()
	c := comparisonModel(t.Context())
	c.comparisons(nil)
	c.lookupRanks(u)
	ranks := c.out.Comparisons.Ranks
	if c.out.Rendering != nil {
		t.Fatal("search enabled rendering")
	}
	last := -1
	for _, key := range []string{"17", "xx", "PrintT", "SF_", "WF_", "LAMBDA", "domain", "body"} {
		if r, ok := ranks[key]; !ok || r <= last {
			t.Fatal(key, ranks)
		} else {
			last = r
		}
	}
	if _, ok := ranks["+"]; ok {
		t.Fatal("unproven punctuation")
	}
	// An unknown standard import or undecodable bound ends the proof.
	for _, change := range []func(*s.Unit){
		func(u *s.Unit) { u.Tree.Nodes[2].Head = 2 },
		func(u *s.Unit) { u.Tree.Items[4].End-- },
		func(u *s.Unit) { u.Tree.Nodes[5].Child = 5 },
	} {
		unit := rankUnit()
		change(unit)
		if _, ok := c.tokenRanks(unit)["body"]; ok {
			t.Fatal("ranked a literal beyond the known prefix")
		}
	}
	u.Imports = map[s.ID]*s.Unit{2: rankUnit()}
	c.out.Comparisons.Ranks = nil
	c.lookupRanks(u)
	if c.out.Comparisons.Ranks != nil {
		t.Fatal("unreviewed import")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	c.ctx = ctx
	defer func() {
		if recover() != context.Canceled {
			t.Fatal("ignored cancellation")
		}
	}()
	c.tokenRanks(u)
}

func BenchmarkLookupRanks(b *testing.B) {
	u := rankUnit()
	c := comparisonModel(b.Context())
	c.comparisons(nil)
	b.ReportAllocs()
	for b.Loop() {
		c.lookupRanks(u)
		if c.out.Comparisons.Ranks["body"] == 0 {
			b.Fatal("missing rank")
		}
	}
}
