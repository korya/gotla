package parser

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/korya/gotla/internal/scan"
	"github.com/korya/gotla/internal/source"
	s "github.com/korya/gotla/internal/syntax"
)

func file(t testing.TB, path string) *source.File {
	t.Helper()
	b, err := os.ReadFile("../../testdata/models/" + path)
	if err != nil {
		t.Fatal(err)
	}
	f, e := source.New(path, string(b))
	if e != nil {
		t.Fatal(e)
	}
	return f
}

func TestRoundTrip(t *testing.T) {
	t.Run("companion source coordinates", func(t *testing.T) {
		raw := "---- MODULE M ----\nEXTENDS Other\n====\r\n\r\n---- MODULE Other ----\nK == 1\n====\ntrailing prose"
		f, _ := source.New("M.tla", raw)
		tree, e := Parse(t.Context(), f)
		if e != nil || tree.Reconstruct() != raw || len(tree.Companions) != 1 || tree.Name(tree.Companions[0]) != "Other" {
			t.Fatal(e, tree)
		}
		if line, _ := tree.At(tree.Companions[0]).Position(); line != 5 {
			t.Fatal(line)
		}
	})

	names, err := filepath.Glob("../../testdata/models/*.tla")
	if err != nil || len(names) < 17 {
		t.Fatal(names, err)
	}
	for _, path := range names {
		f := file(t, filepath.Base(path))
		tree, e := Parse(t.Context(), f)
		if tree.Reconstruct() != f.Text {
			t.Fatal(path)
		}
		if f.Path == "Syntax.tla" {
			if e == nil {
				t.Fatal("invalid syntax accepted")
			}
			l, c := e.At.Position()
			if l != 3 || c != 13 {
				t.Fatal(e)
			}
			continue
		}
		if e != nil {
			t.Fatal(e)
		}
		for _, n := range tree.Nodes[1:] {
			if n.First > n.Head || n.Head >= n.End || int(n.End) > len(tree.Items) {
				t.Fatal(f.Path, n)
			}
		}
		if f.Path == "Switch.tla" {
			if tree.Ambiguous || len(tree.Protected) < 2 {
				t.Fatal("lost protected region")
			}
			r := tree.Protected[1]
			region := f.Text[r.Start:r.End]
			if !strings.Contains(region, "chksum") || !strings.HasSuffix(region, "END TRANSLATION") {
				t.Fatal(region)
			}
		}
	}
}

func TestLayout(t *testing.T) {
	for _, tc := range []struct {
		name  string
		outer int
	}{{"Inner", 1}, {"Outer", 2}} {
		tree, e := Parse(t.Context(), file(t, tc.name+".tla"))
		if e != nil {
			t.Fatal(e)
		}
		p := tree.Last(tree.Root)
		body := tree.Last(p)
		n := 0
		for j := tree.First(body); j != 0; j = tree.Next(j) {
			n++
		}
		if tree.Name(p) != "P" || tree.Nodes[body].Kind != s.List || n != tc.outer {
			t.Fatal(tc, n)
		}
	}
	for _, expr := range []string{"1 = 2 = 3", "(1 + )", "x +", "IF TRUE THEN 1", "[x |-> 1", "{x,}", strings.Repeat("(", 600) + "x" + strings.Repeat(")", 600)} {
		f, _ := source.New("M", "---- MODULE M ----\nP == "+expr+"\n====")
		if _, e := Parse(t.Context(), f); e == nil {
			t.Fatal(expr)
		}
	}
}

func TestAssociativeAliases(t *testing.T) {
	for _, ops := range [][2]string{{`\cap`, `\intersect`}, {`\intersect`, `\cap`}, {`\cup`, `\union`}, {`\union`, `\cup`}, {`\union`, `\union`}, {`\o`, `\circ`}, {`\circ`, `\o`}, {`\X`, `\times`}, {`\times`, `\X`}} {
		f, _ := source.New("M.tla", "---- MODULE M ----\nP == A "+ops[0]+" B "+ops[1]+" C\n====")
		tree, err := Parse(t.Context(), f)
		if err != nil {
			t.Fatal(err)
		}
		outer := tree.Last(tree.Last(tree.Root))
		inner := tree.First(outer)
		if tree.Name(inner) != ops[0] || tree.Name(outer) != ops[1] || tree.Reconstruct() != f.Text {
			t.Fatalf("lost source spelling or left association for %v", ops)
		}
	}
	for _, expr := range []string{`A \union B \cap C`, `A \cap B \union C`, `A \union B \ C`, `A \circ B * C`, `A :> B :> C`} {
		f, _ := source.New("M.tla", "---- MODULE M ----\nP == "+expr+"\n====")
		if _, err := Parse(t.Context(), f); err == nil || !strings.Contains(err.Message, "conflicting operator precedence") {
			t.Fatalf("%s: %v", expr, err)
		}
	}
}

func TestProof(t *testing.T) {
	f, _ := source.New("M", "---- MODULE M ----\nA(x) == x\nTHEOREM A(TRUE)\nPROOF\n<1>1. TRUE\n OBVIOUS\n<1>2. QED\n BY <1>1\n====")
	tree, e := Parse(t.Context(), f)
	if e != nil {
		t.Fatal(e)
	}
	proof := tree.Last(tree.Last(tree.Root))
	if tree.Nodes[proof].Kind != s.Proof || tree.Name(tree.First(proof)) != "<1>1." || tree.Name(tree.Last(proof)) != "BY" {
		t.Fatal(proof)
	}
}

func BenchmarkParse(b *testing.B) {
	f := file(b, "Switch.tla")
	tokens, e := scan.Scan(b.Context(), f, true)
	if e != nil {
		b.Fatal(e)
	}
	b.SetBytes(int64(len(f.Text)))
	for b.Loop() {
		t, e := Tokens(b.Context(), tokens)
		if e != nil || t.Name(t.Root) != "Switch" {
			b.Fatal(e)
		}
	}
}

func FuzzParse(f *testing.F) {
	for _, s := range []string{"x = 1", "LET x == 1 IN x", "[f EXCEPT ![x] = @]", "\\A x \\in S : P(x)", "[x \\in S |-> x]"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, body string) {
		if len(body) > 4096 {
			t.Skip()
		}
		src, e := source.New("M", "---- MODULE M ----\nP == "+body+"\n====")
		if e != nil {
			return
		}
		tree, _ := Parse(t.Context(), src)
		if tree.Reconstruct() != src.Text {
			t.Fatal("source changed")
		}
	})
}

const structuredProof = "---- MODULE M ----\nA(x) == x\nTHEOREM A(TRUE)\n<1> USE DEF A\n<1>one CASE A(TRUE)\n <2>. SUFFICES ASSUME TRUE PROVE TRUE\n OBVIOUS\n <2>1. QED BY DEF A\n<1> HIDE DEF A\n<1> QED BY <1>one\n===="

func TestStructuredProof(t *testing.T) {
	f, _ := source.New("M", structuredProof)
	tree, e := Parse(t.Context(), f)
	if e != nil || tree.Reconstruct() != structuredProof {
		t.Fatal(e)
	}
	proof := tree.Last(tree.Last(tree.Root))
	first := tree.First(proof)
	if tree.Name(first) != "<1>" || tree.Nodes[tree.First(first)].Kind != s.ProofDef || tree.Name(tree.Next(first)) != "<1>one" {
		t.Fatal("lost step or definition")
	}
	const proofSteps = `---- MODULE M ----
A == LET RECURSIVE F(_) F(i) == IF i = 0 THEN 0 ELSE F(i-1) IN F(1)
THEOREM T == A = 0
<1> DEFINE F(i) == i
     B[i \in {1}] == F(i)
<1> TAKE x \in {1}
<1>1. PICK y \in {x} : y = x
   PROOF BY DEFS F, B
<1>2. HAVE T!: = T!1
<1>3. WITNESS x, y
<1> QED BY <1>1
====`
	f, _ = source.New("M", proofSteps)
	tree, e = Parse(t.Context(), f)
	if e != nil || tree.Reconstruct() != proofSteps {
		t.Fatal(e)
	}
	first = tree.First(tree.Last(tree.Last(tree.Root)))
	if tree.Nodes[tree.First(first)].Kind != s.Definition || tree.Nodes[tree.Last(first)].Kind != s.Function {
		t.Fatal("lost proof definitions")
	}
	for _, bad := range []string{"USE DEF", "HIDE DEF A(TRUE)", "SUFFICES", "CASE", "PICK x", "TAKE", "DEFINE F(x)", "WITNESS x,", "HAVE T!", "TRUE PROOF"} {
		f, _ := source.New("M", "---- MODULE M ----\nTHEOREM TRUE\n<1> "+bad+"\n====")
		if _, e := Parse(t.Context(), f); e == nil {
			t.Fatal(bad)
		}
	}
}

func BenchmarkStructuredProof(b *testing.B) {
	f, _ := source.New("M", structuredProof)
	for b.Loop() {
		tree, e := Parse(b.Context(), f)
		if e != nil || tree.Nodes[tree.Last(tree.Last(tree.Root))].Kind != s.Proof {
			b.Fatal(e)
		}
	}
}

func TestQualifiedFairness(t *testing.T) {
	for _, strength := range []string{"WF_", "SF_"} {
		src := "---- MODULE M ----\nP == " + strength + "A!B!vars(A!B!Step)\n====\n"
		file, _ := source.New("M.tla", src)
		tree, err := Parse(t.Context(), file)
		if err != nil || tree.Reconstruct() != src {
			t.Fatal(err)
		}
		fair := tree.Last(tree.First(tree.Root))
		sub, action := tree.First(fair), tree.Last(fair)
		if tree.Nodes[fair].Kind != s.Fair || tree.Name(fair) != strength ||
			tree.Nodes[sub].Kind != s.Qualified || tree.Name(sub) != "vars" ||
			tree.Name(tree.First(sub)) != "B" || tree.Name(tree.First(tree.First(sub))) != "A" ||
			tree.Nodes[action].Kind != s.Qualified || tree.Name(action) != "Step" || tree.Name(tree.First(action)) != "B" {
			t.Fatal("lost qualified subscript or action")
		}
	}
}

func TestLambdaSyntax(t *testing.T) {
	const src = `---- MODULE Probe ----
OK == Use(LAMBDA a,b : a+b, 3)
====
`
	file, _ := source.New("Probe.tla", src)
	tree, err := Parse(t.Context(), file)
	if err != nil || tree.Reconstruct() != src {
		t.Fatal(err)
	}
	call := tree.Last(tree.First(tree.Root))
	op := tree.Next(tree.First(call))
	first := tree.First(op)
	second := tree.Next(first)
	body := tree.Next(second)
	if tree.Nodes[op].Kind != s.Lambda || tree.Nodes[first].Kind != s.Parameter || tree.Name(first) != "a" ||
		tree.Nodes[second].Kind != s.Parameter || tree.Name(second) != "b" || tree.Last(op) != body ||
		tree.Name(body) != "+" || tree.Name(tree.Next(op)) != "3" {
		t.Fatal("lambda lost parameters, body or following argument")
	}
}
