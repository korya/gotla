package format

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/korya/gotla/internal/parser"
	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/syntax"
	"github.com/korya/gotla/internal/testbinary"
	"github.com/korya/gotla/internal/verify"
)

func parsed(t testing.TB, text string) *syntax.Tree {
	t.Helper()
	f, e := source.New("M", text)
	if e != nil {
		t.Fatal(e)
	}
	tree, e := parser.Parse(t.Context(), f)
	if e != nil {
		t.Fatal(e)
	}
	return tree
}

func rendered(t testing.TB, input string) string {
	t.Helper()
	a := parsed(t, input)
	b, err := Render(t.Context(), a)
	if err != nil {
		t.Fatal(err)
	}
	after := parsed(t, string(b))
	if err := verify.Compare(a, after); err != nil {
		t.Fatal(err)
	}
	again, err := Render(t.Context(), after)
	if err != nil || !bytes.Equal(b, again) {
		t.Fatal("unstable", string(b), err)
	}
	return string(b)
}

func TestSyntaxCoverage(t *testing.T) {
	var seen [syntax.KindCount]bool
	for _, tc := range testbinary.FormatCases(t, "../../testdata/format") {
		tree := parsed(t, tc.Input)
		var visit func(syntax.ID)
		visit = func(id syntax.ID) {
			n := tree.Nodes[id]
			seen[n.Kind] = true
			for child := n.Child; child != 0; child = tree.Nodes[child].Next {
				visit(child)
			}
		}
		visit(tree.Root)
	}
	for k, ok := range seen {
		if !ok {
			t.Errorf("no example for syntax kind %d", k)
		}
	}
}

func TestGolden(t *testing.T) {
	for _, tc := range testbinary.FormatCases(t, "../../testdata/format") {
		t.Run(tc.Name, func(t *testing.T) {
			if got := rendered(t, tc.Input); got != tc.Expected {
				t.Fatalf("got\n%s\nwant\n%s", got, tc.Expected)
			}
		})
	}
}

func TestPreserve(t *testing.T) {
	for _, eol := range []string{"\r", "\r\n", "\n"} {
		suffix := "====\n---- MODULE Companion ----\nB==1\n====\nAfter"
		prefix := "Before\n---- MODULE M ----" + eol
		frozen := "(* --algorithm Test *)\r\n\\* BEGIN TRANSLATION\nGenerated==  2\n\\* END TRANSLATION"
		input := prefix + "A==(* x *) (* y *)1  \\* note\n" + frozen + "\n" + suffix
		want := prefix + "A == (* x *) (* y *) 1 \\* note" + eol + strings.Replace(frozen, "*)\r\n", "*)"+eol, 1) + eol + suffix
		if got := rendered(t, input); got != want {
			t.Fatalf("%q want %q", got, want)
		}
	}
}

func TestParallel(t *testing.T) {
	tree := parsed(t, "---- MODULE M ----\nA==1\n====")
	for range 12 {
		t.Run("render", func(t *testing.T) {
			t.Parallel()
			b, e := Render(t.Context(), tree)
			if e != nil || string(b) != "---- MODULE M ----\nA == 1\n====" {
				t.Fatal(string(b), e)
			}
		})
	}
}

func FuzzRender(f *testing.F) {
	for _, x := range []string{"A==1", "A == (x+y)", "A == \\A i \\in S : i # 0", "A==(* x *)1", "A == IF TRUE THEN 1 ELSE 0"} {
		f.Add(x)
	}
	f.Fuzz(func(t *testing.T, body string) {
		if len(body) > 8192 {
			return
		}
		input := "---- MODULE M ----\n" + body + "\n===="
		src, e := source.New("M", input)
		if e != nil {
			return
		}
		tree, e := parser.Parse(t.Context(), src)
		if e != nil || verify.Preflight(tree) != nil {
			return
		}
		rendered(t, input)
	})
}

func FuzzExpressions(f *testing.F) {
	f.Add([]byte{1, 2, 3, 4, 5})
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 32 {
			return
		}
		expr := "x"
		for _, v := range data {
			switch v % 5 {
			case 0:
				expr = "(" + expr + " + 1)"
			case 1:
				expr = "IF TRUE THEN (" + expr + ") ELSE x"
			case 2:
				expr = "<<" + expr + ", x>>"
			case 3:
				expr = "[a |-> " + expr + "]"
			case 4:
				expr = "(\\E i \\in S : " + expr + ")"
			}
		}
		rendered(t, "---- MODULE M ----\nA=="+expr+"\n====")
	})
}

func BenchmarkRender(b *testing.B) {
	tree := parsed(b, "---- MODULE M ----\nA == IF v THEN [x |-> 1] ELSE [x |-> 2]\n====")
	for b.Loop() {
		if _, e := Render(context.Background(), tree); e != nil {
			b.Fatal(e)
		}
	}
}

func TestOperators(t *testing.T) {
	in := "---- MODULE Ops ----\nA==Apply( * )\nB==Apply( - )\nC==Apply( ** )\nD==(-1)\n----\n===="
	want := "---- MODULE Ops ----\nA == Apply( * )\nB == Apply( - )\nC == Apply( ** )\nD == (-1)\n----\n===="
	if got := rendered(t, in); got != want {
		t.Fatal(got)
	}
}

func TestNestedAndTrailingRules(t *testing.T) {
	input := "---- MODULE M ----\n---- MODULE N ----\nK==1\n====\nZ==2\n----\n====\nA==3\n"
	want := "---- MODULE M ----\n---- MODULE N ----\nK == 1\n====\nZ == 2\n----\n====\nA==3\n"
	if got := rendered(t, input); got != want {
		t.Fatalf("nested module %q", got)
	}
}

func TestCancelledRender(t *testing.T) {
	tree := parsed(t, "---- MODULE M ----\nA==1\n====")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if out, err := Render(ctx, tree); err != context.Canceled || out != nil {
		t.Fatalf("got %q, %v", out, err)
	}
}
