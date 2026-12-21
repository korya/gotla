package formatting

import (
	"testing"

	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/syntax"
)

func fixture() *syntax.Tree {
	f, _ := source.New("M", "x == 1\n")
	return &syntax.Tree{Tokens: syntax.Tokens{File: f, Items: []source.Range{{Start: 0, End: 1}, {Start: 2, End: 4}, {Start: 5, End: 6}}}, Root: 1, Nodes: []syntax.Node{{}, {End: 3}}}
}

func TestVariants(t *testing.T) {
	n := 0
	Variants(fixture(), func(s string) {
		n++
		if s != "x  ==  1\n" && s != "x\t==\t1\n" {
			t.Fatal(s)
		}
	})
	if n != 2 {
		t.Fatal(n)
	}
}

func BenchmarkVariants(b *testing.B) {
	tree := fixture()
	for b.Loop() {
		Variants(tree, func(string) {})
	}
}
