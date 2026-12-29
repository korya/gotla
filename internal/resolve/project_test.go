package resolve

import (
	"context"
	"strconv"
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

func TestLocalInstanceIdentity(t *testing.T) {
	// Two LOCAL INSTANCE declarations. Only the identical declaration
	// can be reused and the importing module must not re-export it.
	root := prepared().Root
	root.Tree.Nodes = []s.Node{{}, {Kind: s.Module, Child: 2}, {Kind: s.Local, Child: 3, Next: 4}, {Kind: s.Instance}, {Kind: s.Local, Child: 5}, {Kind: s.Instance}}
	inner := prepared().Root
	inner.Tree.Nodes = []s.Node{{}, {Kind: s.Module, Child: 2}, {Kind: s.Definition, Head: 2, Child: 3}, {Kind: s.Literal, Head: 1}}
	root.Imports = map[s.ID]*s.Unit{3: inner, 5: inner}
	g := &s.Graph{Root: root}
	p, err := Project(t.Context(), g)
	if err != nil || len(p.Root.Exports) != 0 {
		t.Fatal(p, err)
	}
	other := *inner
	root.Imports[5] = &other
	if _, err := Project(t.Context(), g); err == nil || err.Message != "conflicting declaration of Next" {
		t.Fatal(err)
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

// A single declaration P(c) == INSTANCE Inner, used as P(x)!F and P(y)!F.
// The two calls must keep independent arguments and propagate state level.
func instanceFixture(ctx context.Context) (*walker, *scope, *r.Symbol) {
	tree := &s.Tree{}
	tree.File, _ = source.New("Outer.tla", "P x F P y F")
	for i := uint32(0); i < 12; i += 2 {
		tree.Items = append(tree.Items, source.Range{Start: i, End: i + 1})
	}
	tree.Nodes = []s.Node{{},
		{Kind: s.Qualified, Head: 2, Child: 2}, {Kind: s.Call, Child: 3}, {Kind: s.Ref, Next: 4}, {Kind: s.Ref, Head: 1},
		{Kind: s.Qualified, Head: 5, Child: 6}, {Kind: s.Call, Head: 3, Child: 7}, {Kind: s.Ref, Head: 3, Next: 8}, {Kind: s.Ref, Head: 4},
	}
	mod := &r.Module{Unit: &s.Unit{Tree: tree}, Refs: map[s.ID]r.Reference{}, Levels: make([]r.Level, len(tree.Nodes))}
	inner := &r.Module{}
	inner.Exports = map[string]*r.Symbol{"F": {Name: "F", Kind: s.Definition, Module: inner}}
	formal := &r.Symbol{Name: "c", Kind: s.Parameter, MaxLevel: r.Temporal, Module: mod}
	inst := &r.Symbol{Name: "P", Kind: s.Definition, Arity: 1, Formals: []*r.Symbol{formal}, Module: mod, Instance: &r.Instance{Module: inner}}
	q := &scope{names: map[string]*r.Symbol{"P": inst, "x": {Name: "x", Kind: s.Variable, Module: mod, Level: r.State}, "y": {Name: "y", Kind: s.Constant, Module: mod}}}
	return &walker{graph: &graph{ctx: ctx}, Tree: tree, mod: mod}, q, formal
}

func TestInstanceArguments(t *testing.T) {
	w, q, f := instanceFixture(t.Context())
	if w.visit(q, 1) != r.State || w.visit(q, 5) != r.Constant {
		t.Fatal(w.mod.Levels)
	}
	for i, actual := range map[s.ID]s.ID{1: 4, 5: 8} {
		ref := w.mod.Refs[i]
		if ref.Path == nil || ref.Path.Namespace != q.get("P") || ref.Path.Call != i+1 || ref.Path.Arguments() != 1 || ref.Path.Outer != nil {
			t.Fatal("incorrect instance path", ref.Path)
		}
		v, ok := ref.Env.Parent.Substitute(f)
		if !ok || v.Module != w.mod || v.ID != actual || v.Env != nil {
			t.Fatal(i, v)
		}
	}
	if q.get("P").Instance.Parent != nil {
		t.Fatal("mutated shared instance")
	}
}

func BenchmarkInstanceArguments(b *testing.B) {
	w, q, _ := instanceFixture(b.Context())
	b.ReportAllocs()
	for b.Loop() {
		if w.visit(q, 1) != r.State || w.visit(q, 5) != r.Constant {
			b.Fatal(w.mod.Levels)
		}
	}
}

// RECURSIVE R(_, _)
// R(F(_), n) == R(F, n)
func recursiveGraph() *s.Graph {
	tree := &s.Tree{Root: 1}
	tree.File, _ = source.New("M.tla", "M R ( _ , _ ) F ( _ ) n")
	for i := uint32(0); i < 24; i += 2 {
		tree.Items = append(tree.Items, source.Range{Start: i, End: i + 1})
	}
	tree.Nodes = []s.Node{{},
		{Kind: s.Module, Child: 2},
		{Kind: s.Recursive, Head: 1, First: 1, End: 7, Next: 3},
		{Kind: s.Definition, Head: 1, Child: 4},
		{Kind: s.Parameter, First: 7, Head: 7, End: 11, Next: 5},
		{Kind: s.Parameter, First: 11, Head: 11, End: 12, Next: 6},
		{Kind: s.Call, Child: 7},
		{Kind: s.Ref, Head: 1, Next: 8},
		{Kind: s.Ref, Head: 7, Next: 9},
		{Kind: s.Ref, Head: 11},
	}
	return &s.Graph{Root: &s.Unit{Root: 1, Tree: tree}}
}

func TestRecursiveSignature(t *testing.T) {
	g := recursiveGraph()
	project, err := Project(t.Context(), g)
	if err != nil {
		t.Fatal(err)
	}
	m := project.Root
	x := m.Exports["R"]
	if !x.Recursive || m.Refs[7].Target != x || x.Parameters[0] != 1 || x.Parameters[1] != 0 || m.Refs[8].Target != x.Formals[0] {
		t.Fatal(x)
	}
	g.Root.Tree.Nodes[8].Head = 11
	if _, err := Project(t.Context(), g); err == nil || err.Message != "expected operator of arity 1" {
		t.Fatal(err)
	}
}

func BenchmarkRecursiveSignature(b *testing.B) {
	g := recursiveGraph()
	ctx := b.Context()
	b.ReportAllocs()
	for b.Loop() {
		if _, err := Project(ctx, g); err != nil {
			b.Fatal(err)
		}
	}
}

// I0!J!F through I127!J!F. All siblings share the inner namespace.
func BenchmarkResolveInstances(b *testing.B) {
	w, q, _ := instanceFixture(b.Context())
	inner := q.get("P").Instance
	middle := &r.Module{}
	middle.Exports = map[string]*r.Symbol{"J": {Module: middle, Name: "J", Instance: inner}}
	t := w.Tree
	t.Nodes = []s.Node{{}}
	t.Items = []source.Range{{Start: 0, End: 1}, {Start: 2, End: 3}}
	text := "F J "
	for i := range 128 {
		name := "I" + strconv.Itoa(i)
		q.names[name] = &r.Symbol{Module: w.mod, Name: name, Instance: &r.Instance{Module: middle}}
		at := uint32(len(text))
		text += name + " "
		head := uint32(len(t.Items))
		t.Items = append(t.Items, source.Range{Start: at, End: at + uint32(len(name))})
		id := s.ID(len(t.Nodes))
		t.Nodes = append(t.Nodes, s.Node{Kind: s.Qualified, Child: id + 1}, s.Node{Kind: s.Qualified, Head: 1, Child: id + 2}, s.Node{Kind: s.Ref, Head: head})
	}
	t.File, _ = source.New("Outer.tla", text)
	w.mod.Levels = make([]r.Level, len(t.Nodes))
	for b.Loop() {
		for id := s.ID(1); int(id) < len(t.Nodes); id += 3 {
			if ref := w.lookup(q, id); ref.Target != inner.Module.Exports["F"] || ref.Path.Depth != 2 {
				b.Fatal(id)
			}
		}
	}
}
