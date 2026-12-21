package formatting

import (
	"strings"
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

func TestSavedTranslations(t *testing.T) {
	first := "\\** BEGIN TRANSLATION\r\nX==1\r\n\\** END TRANSLATION"
	second := "\\*****\tBEGIN TRANSLATION (metadata)\nY==2\n\\***** END TRANSLATION"
	both := first + "\n" + second
	if !SameTranslations("A==1\n"+both, "A == 1\n"+both) {
		t.Fatal("outside edit")
	}
	for _, change := range []string{first, second, second + "\n" + first, strings.Replace(both, "X==1", "X == 1", 1), strings.Replace(both, "metadata", "edited", 1), strings.Replace(both, "Y==2", "Y == 2", 1)} {
		if SameTranslations(both, change) {
			t.Errorf("missed edit: %q", change)
		}
	}
}
