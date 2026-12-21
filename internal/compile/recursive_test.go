package compile

import (
	"testing"

	"github.com/korya/gotla/internal/model"
	p "github.com/korya/gotla/internal/program"
	r "github.com/korya/gotla/internal/resolved"
	s "github.com/korya/gotla/internal/syntax"
)

// Extend the lambda fixture with Use(P(_), n) ==
// IF n=0 THEN P(x) ELSE Use(P, 1). The outer call passes zero.
func recursiveModel() *model.Model {
	m := lambdaModel()
	mod := m.Project.Root
	tree := mod.Unit.Tree
	x := mod.Refs[15].Target
	x.Recursive = true
	x.Arity = 2
	n := &r.Symbol{Module: mod, ID: 21, Kind: s.Parameter}
	x.Formals = append(x.Formals, n)
	tree.Nodes[10].Next = 21
	tree.Nodes[16].Next = 28
	tree.Nodes[11].Next = 24
	tree.Nodes = append(tree.Nodes,
		s.Node{Kind: s.Parameter, Next: 22},
		s.Node{Kind: s.If, Child: 23},
		s.Node{Kind: s.Binary, Head: 1, Child: 29, Next: 11},
		s.Node{Kind: s.Call, Child: 25},
		s.Node{Kind: s.Ref, Next: 26},
		s.Node{Kind: s.Ref, Next: 27},
		s.Node{Kind: s.Literal, Head: 6},
		s.Node{Kind: s.Literal, Head: 2},
		s.Node{Kind: s.Ref, Next: 30}, s.Node{Kind: s.Literal, Head: 2})
	mod.Levels = append(mod.Levels, make([]r.Level, 10)...)
	mod.Refs[29] = r.Reference{Target: n}
	mod.Refs[25] = r.Reference{Target: x}
	mod.Refs[26] = r.Reference{Target: x.Formals[0]}
	return m
}

func TestRecursiveLower(t *testing.T) {
	code, err := Lower(t.Context(), recursiveModel())
	if err != nil {
		t.Fatal(err)
	}
	if len(code.Frames) != 1 || len(code.Calls) != 0 {
		t.Fatal(code.Frames, code.Calls)
	}
	frame := code.Frames[0]
	cond := code.Code[frame.Body]
	if cond.Op != p.Conditional {
		t.Fatal(cond)
	}
	guard := code.Code[code.Code[code.Args[cond.A]].A]
	recur := code.Code[code.Args[cond.B-1]]
	if guard.Op != p.Save || guard.A != frame.First || recur.Op != p.Recur || recur.B-recur.A != 2 || code.Args[recur.A] != 0 || code.Code[code.Args[recur.A+1]].Op != p.Literal {
		t.Fatal(guard, recur)
	}
}

func BenchmarkRecursiveLower(b *testing.B) {
	m := recursiveModel()
	ctx := b.Context()
	b.ReportAllocs()
	for b.Loop() {
		if _, err := Lower(ctx, m); err != nil {
			b.Fatal(err)
		}
	}
}
