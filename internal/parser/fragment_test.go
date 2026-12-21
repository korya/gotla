package parser

import (
	"context"
	"testing"

	"github.com/korya/gotla/internal/scan"
	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/syntax"
)

func TestFragments(t *testing.T) {
	tokens := func(body string) syntax.Tokens {
		t.Helper()
		f, e := source.New("Sample.tla", "\n    "+body+" *)")
		if e != nil {
			t.Fatal(e)
		}
		tok, e := scan.Algorithm(t.Context(), f.At(5, uint32(len(f.Text)-3)))
		if e != nil {
			t.Fatal(e)
		}
		return tok
	}
	for _, tc := range []struct{ body, stop string }{
		{"F(1,2), x", ","}, {"[k |-> {1,2}]; skip", ";"}, {"x+1 || y := 2", "||"}, {"<<1,2>> }", "}"}, {"Op(x) == x+1;", ";"},
	} {
		tok := tokens(tc.body)
		parse := Expression
		if tc.body[0] == 'O' {
			parse = Definition
		}
		tree, e := parse(t.Context(), tok)
		if e != nil {
			t.Fatal(e)
		}
		if tree.Items[0].Start != 5 || cap(tree.Items) != len(tree.Items) || tok.Text(uint32(len(tree.Items))) != tc.stop {
			t.Errorf("%s consumed %v", tc.body, tree.Items)
		}
	}
	for _, body := range []string{"", "x +", "F(1,"} {
		if tree, e := Expression(t.Context(), tokens(body)); e == nil || tree != nil {
			t.Errorf("accepted %q", body)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, e := Expression(ctx, tokens("x + y")); e == nil || e.Kind != "cancelled" {
		t.Fatal(e)
	}
}
