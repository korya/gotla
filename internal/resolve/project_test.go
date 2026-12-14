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
