package verify

import (
	"strings"
	"testing"

	"github.com/korya/gotla/internal/parser"
	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/syntax"
)

func parse(t testing.TB, s string) *syntax.Tree {
	t.Helper()
	f, e := source.New("M.tla", s)
	if e != nil {
		t.Fatal(e)
	}
	tree, e := parser.Parse(t.Context(), f)
	if e != nil {
		t.Fatal(e)
	}
	return tree
}

func TestCompare(t *testing.T) {
	module := func(body string) string { return "---- MODULE M ----\n" + body + "\n====\n" }
	for _, tc := range []struct {
		a, b  string
		valid bool
	}{
		{"A==1", "A == 1", true},
		{"A == 1", "A == 2", false},
		{"A== (* note *) 1", "A== (* note *)\n1", false},
		{"A==1 \\* note", "A==1\n\\* note", false},
		{"A==\n(* a *) (* b *)\n1", "A==\n(* a *)\n(* b *)\n1", false},
		{"A==1 \\* note", "A==1 \\* Note", false},
		{"\\* BEGIN TRANSLATION\nA==1\n\\* END TRANSLATION", "\\* BEGIN TRANSLATION\nA == 1\n\\* END TRANSLATION", false},
		{`P == \/ /\ FALSE
        /\ \/ FALSE
           \/ TRUE`, `P == \/ /\ FALSE
        /\ \/ FALSE
     \/ TRUE`, false},
	} {
		if err := Compare(parse(t, module(tc.a)), parse(t, module(tc.b))); (err == nil) != tc.valid {
			t.Errorf("%q -> %q: %v", tc.a, tc.b, err)
		}
	}
	s := module("A==1")
	for _, pair := range [][2]string{{"prefix\n" + s, s}, {s, s + "tail"}, {s, strings.TrimSpace(s)}, {strings.ReplaceAll(s, "\n", "\r\n"), s}, {s + "---- MODULE N ----\nA==1\n====", s + "---- MODULE N ----\nA == 1\n===="}} {
		if Compare(parse(t, pair[0]), parse(t, pair[1])) == nil {
			t.Error("accepted", pair)
		}
	}
	for _, bad := range []string{"\\* BEGIN TRANSLATION", "\\* END TRANSLATION", "\\**\u00a0BEGIN TRANSLATION\nA==1\n\\**\u00a0END TRANSLATION", "\\*\tBEGIN TRANSLATION"} {
		if Preflight(parse(t, module(bad))) == nil {
			t.Error(bad)
		}
	}
}

func BenchmarkCompare(b *testing.B) {
	tree := parse(b, "---- MODULE M ----\nA == {1,2,3} \\* note\n====")
	for b.Loop() {
		if err := Compare(tree, tree); err != nil {
			b.Fatal(err)
		}
	}
}

func TestDamagedCandidate(t *testing.T) {
	const src = "---- MODULE M ----\nA==1\n===="
	const companion = "\n---- MODULE N ----\nB==2\n===="
	for _, pair := range [][2]string{
		{src, strings.Replace(src, "1", "1+1", 1)},
		{src, strings.Replace(src, "1", "1 (* added *)", 1)},
		{src, strings.Replace(src, "\n", "\r\n", 1)},
		{src, strings.Replace(src, "A", "\\* BEGIN TRANSLATION\nA", 1)},
		{strings.Replace(src, "A", "\\* END TRANSLATION\nA", 1), src},
	} {
		if Compare(parse(t, pair[0]), parse(t, pair[1])) == nil {
			t.Errorf("accepted %q", pair)
		}
	}
	for name, damage := range map[string]func(*syntax.Tree){
		"missing children":    func(b *syntax.Tree) { b.Nodes[b.Root].Child = 0 },
		"companion structure": func(b *syntax.Tree) { b.Nodes[b.Companions[0]].Kind = syntax.Definition },
		"crossing boundary":   func(b *syntax.Tree) { b.Protected = []source.Range{{Start: 1, End: b.PrimaryEnd() + 1}} },
	} {
		t.Run(name, func(t *testing.T) {
			a, b := parse(t, src+companion), parse(t, src+companion)
			damage(b)
			if Compare(a, b) == nil {
				t.Fatal("accepted damaged tree")
			}
		})
	}
	markers := "\\* BEGIN TRANSLATION\nA==1\n\\* END TRANSLATION\n\\* BEGIN TRANSLATION\nB==2\n\\* END TRANSLATION"
	tree := parse(t, strings.Replace(src, "A==1", markers, 1))
	if err := Compare(tree, tree); err != nil {
		t.Fatal(err)
	}
}

func TestLegacyTranslation(t *testing.T) {
	const module = "---- MODULE M ----\n\\** BEGIN TRANSLATION\nA==1\n\\** END TRANSLATION\n===="
	changed := strings.Replace(module, "A==1", "A == 1", 1)
	if err := Compare(parse(t, module), parse(t, changed)); err == nil {
		t.Fatal("accepted generated edit")
	}
	tree := parse(t, module)
	tree.Protected = nil
	if err := Preflight(tree); err == nil {
		t.Fatal("accepted missing protection")
	}
	for _, body := range []string{
		"\\** BEGIN TRANSLATION\nA==1",
		"\\***** END TRANSLATION",
		"\\** BEGIN TRANSLATION\n\\***** BEGIN TRANSLATION\nA==1\n\\* END TRANSLATION",
		"\\** BEGIN TRANSLATION\nA==1\n====\n---- MODULE N ----\n\\** END TRANSLATION",
	} {
		if err := Preflight(parse(t, "---- MODULE M ----\n"+body+"\n====")); err == nil {
			t.Errorf("accepted ambiguous region %q", body)
		}
	}
}
