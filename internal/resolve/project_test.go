package resolve

import (
	"testing"

	r "github.com/korya/gotla/internal/resolved"
	"github.com/korya/gotla/internal/source"
	s "github.com/korya/gotla/internal/syntax"
)

// Prepared tree for VARIABLE x and Next == x' = x.
func prepared() *s.Graph {
	t := &s.Tree{Root: 1}
	t.File, _ = source.New("M.tla", "M x Next x ' = x")
	for _, i := range []uint32{0, 2, 4, 9, 11, 13, 15} {
		end := i + 1
		if i == 4 {
			end += 3
		}
		t.Items = append(t.Items, source.Range{Start: i, End: end})
	}
	t.Nodes = []s.Node{{}, {Kind: s.Module, Child: 2}, {Kind: s.Variable, Head: 1, Next: 3}, {Kind: s.Definition, Head: 2, Child: 4}, {Kind: s.Binary, Head: 5, Child: 5}, {Kind: s.Unary, First: 3, Head: 4, Child: 6, Next: 7}, {Kind: s.Ref, Head: 3}, {Kind: s.Ref, Head: 6}}
	return &s.Graph{Root: &s.Unit{Tree: t, Root: 1}}
}

func TestResolve(t *testing.T) {
	g := prepared()
	p, e := Project(t.Context(), g)
	if e != nil || p.Root.Exports["Next"].Level != r.Action || p.Root.Refs[6].Target != p.Root.Exports["x"] || p.Root.Refs[7].Target != p.Root.Refs[6].Target {
		t.Fatal(e)
	}
	g.Root.Tree.Nodes[7].Head = 0
	if _, e = Project(t.Context(), g); e == nil || e.At.Text() != "M" {
		t.Fatal(e)
	}
	g.Root.Tree.Nodes[2].Kind = s.Extends
	g.Root.Imports = map[s.ID]*s.Unit{2: g.Root}
	if _, e = Project(t.Context(), g); e == nil || e.Message != "import cycle M -> M" {
		t.Fatal(e)
	}
}

func BenchmarkResolve(b *testing.B) {
	g := prepared()
	for b.Loop() {
		p, e := Project(b.Context(), g)
		if e != nil || len(p.Root.Refs) != 2 {
			b.Fatal(e)
		}
	}
}

// LAMBDA v: v=x binds v locally while reading the outer state variable.
func TestLambdaScope(t *testing.T) {
	tree := &s.Tree{}
	tree.File, _ = source.New("Probe.tla", "LAMBDA v: v=x")
	tree.Items = []source.Range{{Start: 0, End: 6}, {Start: 7, End: 8}, {Start: 8, End: 9}, {Start: 10, End: 11}, {Start: 11, End: 12}, {Start: 12, End: 13}}
	tree.Nodes = []s.Node{{},
		{Kind: s.Lambda, End: 6, Child: 2},
		{Kind: s.Parameter, First: 1, Head: 1, End: 2, Next: 3},
		{Kind: s.Binary, First: 3, Head: 4, End: 6, Child: 4},
		{Kind: s.Ref, First: 3, Head: 3, End: 4, Next: 5},
		{Kind: s.Ref, First: 5, Head: 5, End: 6},
	}
	m := &r.Module{Unit: &s.Unit{Tree: tree}, Refs: map[s.ID]r.Reference{}, Levels: make([]r.Level, len(tree.Nodes))}
	w := walker{graph: &graph{ctx: t.Context()}, Tree: tree, mod: m}
	x := &r.Symbol{Kind: s.Variable, Name: "x", Module: m, Level: r.State}
	q := &scope{names: map[string]*r.Symbol{"x": x}}
	if level := w.argument(q, 1, 1); level != r.State {
		t.Fatal(level)
	}
	op := m.Refs[1].Target
	if op == nil || op.Arity != 1 || len(op.Formals) != 1 || op.Formals[0] != m.Refs[4].Target ||
		m.Refs[5].Target != x || q.get("v") != nil {
		t.Fatal("incorrect lambda scope")
	}
}
