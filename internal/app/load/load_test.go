package load

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/korya/gotla/internal/source"
	s "github.com/korya/gotla/internal/syntax"
)

// A reader and parser double supply prepared modules without a real grammar.
func diamond() (Loader, map[string]int) {
	inputs := map[string][]string{"A": {"B", "C"}, "B": {"D"}, "C": {"D"}, "D": {"Naturals"}}
	modules := map[string]*s.Tree{}
	for name, imports := range inputs {
		tree := &s.Tree{Nodes: []s.Node{{}, {Kind: s.Module, Child: 2}}, Root: 1}
		text := name
		tree.Items = []source.Range{{Start: 0, End: 1}}
		for j, n := range imports {
			i := uint32(len(text))
			text += n
			tree.Items = append(tree.Items, source.Range{Start: i, End: uint32(len(text))})
			tree.Nodes = append(tree.Nodes, s.Node{Head: uint32(j + 1), Kind: s.Extends, Next: uint32(j + 3)})
		}
		tree.Nodes[len(tree.Nodes)-1].Next = 0
		tree.File, _ = source.New(name+".tla", text)
		modules[name+".tla"] = tree
	}
	calls := map[string]int{}
	return Loader{
		Standard: func(n string) bool { return n == "Naturals" },
		Read: func(ctx context.Context, path string) (*source.File, *source.Error) {
			path = filepath.Base(path)
			calls[path]++
			if m := modules[path]; m != nil {
				return m.File, nil
			}
			return nil, &source.Error{Kind: "missing"}
		},
		Parse: func(ctx context.Context, f *source.File) (*s.Tree, *source.Error) { return modules[f.Path], nil },
	}, calls
}

func TestDiscovery(t *testing.T) {
	l, calls := diamond()
	g, e := l.Load(t.Context(), "a path/A.tla")
	if e != nil || len(g.Files) != 4 || !g.Standard["Naturals"] || calls["D.tla"] != 1 || len(calls) != 4 {
		t.Fatal(calls, e)
	}
	l.Standard = nil
	if _, e = l.Load(t.Context(), "A.tla"); e == nil || e.At.Text() != "Naturals" {
		t.Fatal(e)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, e = l.Load(ctx, "A.tla"); e == nil || e.Kind != "cancelled" {
		t.Fatal(e)
	}
}

func BenchmarkDiscovery(b *testing.B) {
	l, calls := diamond()
	for b.Loop() {
		clear(calls)
		g, e := l.Load(b.Context(), "A.tla")
		if e != nil || len(g.Files) != 4 || calls["D.tla"] != 1 {
			b.Fatal(e)
		}
	}
}

func TestObservedLoad(t *testing.T) {
	l, _ := diamond()
	seen := map[*source.File]int{}
	l.Inspect = func(_ context.Context, f *source.File) ([]s.SavedTranslation, *source.Error) {
		seen[f]++
		return []s.SavedTranslation{{At: f.At(0, 1)}}, nil
	}
	parse := l.Parse
	l.Parse = func(ctx context.Context, f *source.File) (*s.Tree, *source.Error) {
		if seen[f] != 1 {
			t.Fatalf("not observed before parse: %q", f.Path)
		}
		if f.Path == "C.tla" {
			return nil, f.At(0, 1).Error("syntax-error", "broken")
		}
		return parse(ctx, f)
	}
	g, found, e := l.ForCheck(t.Context(), "A.tla")
	if g != nil || e == nil || e.Kind != "syntax-error" || len(found) != 4 || found[3].At.File != e.At.File {
		t.Fatal(g, found, e)
	}
	l.Parse = parse
	if _, e = l.Load(t.Context(), "A.tla"); e != nil {
		t.Fatal(e)
	}
	for _, n := range seen {
		if n != 1 {
			t.Fatal("validation used observer")
		}
	}
}
