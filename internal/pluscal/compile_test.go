package pluscal

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/korya/gotla/internal/parser"
	"github.com/korya/gotla/internal/syntax"
)

func translated(t testing.TB, b *Bound) *Translation {
	t.Helper()
	x, e := Compile(t.Context(), b)
	if e != nil {
		t.Fatal(e)
	}
	if _, e := parser.Parse(t.Context(), file(t, "---- MODULE M ----\n"+x.Body+"====")); e != nil {
		t.Fatal(e, x.Body)
	}
	return x
}

func TestCompile(t *testing.T) {
	for _, name := range []string{"Calls", "Countdown", "FairSwitch", "Names", "Swap", "SwitchC", "SwitchP", "Workers"} {
		t.Run(name, func(t *testing.T) {
			a := bindSource(t, loadFixture(t, name+".input"))
			x := translated(t, a)
			if len(x.Mappings) == 0 {
				t.Fatal("missing mappings")
			}
			for _, m := range x.Mappings {
				if m.Original.File != a.Algorithm.Name.File || m.Generated.Start >= m.Generated.End || int(m.Generated.End) > len(x.Body) {
					t.Fatal(m)
				}
			}
			if !reflect.DeepEqual(x, translated(t, a)) {
				t.Fatal("nondeterministic output")
			}
			if saved := translated(t, bindSource(t, loadFixture(t, name+".expected"))); saved.Body != x.Body {
				t.Fatal("saved block affected compiler")
			}
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			if result, e := Compile(ctx, a); result != nil || e == nil || e.Kind != "cancelled" {
				t.Fatal(result, e)
			}
		})
	}
}

func TestEmission(t *testing.T) {
	for _, tc := range []struct {
		name, body   string
		want, absent []string
	}{
		{"endless", "{ variable x=0; { L: while(TRUE){x:=x+1} } }", []string{"Next =="}, []string{"pc", "Termination", "L =="}},
		{"done", "{ variable x; { L: while(TRUE){goto Done} } }", []string{"CONSTANT defaultInitValue", "Terminating ==", "Termination =="}, nil},
		{"local choice", "{ process (P \\in {1,2}) variable v \\in {1,2}; { L: skip } }", []string{"v \\in ([({1,2}) -> ({1,2})])"}, nil},
		{"macro target", "{ variable x = <<[k |-> 1]>>; macro M(a){a.k:=2} { L: M(x[1]) } }", []string{"[x EXCEPT ![1].k = (2)]"}, nil},
		{"assertions", "{ { L: assert TRUE; print 2 } }", []string{"Assert((TRUE),", "Failure of assertion at line 2", "PrintT(2)"}, nil},
		{"process call", "{ procedure F(a) variable v=a; { L: return } fair process (P \\in {1,2}) { S:+ call F(2); R:- skip } }", []string{"WF_vars(pc[self] # \"R\" /\\ P(self))", "SF_vars(S(self))", "WF_vars(F(self))", "Head(stack[self]).pc", "a'[self]"}, nil},
		{"call goto", "{ procedure F(){ L: return } { S: call F(); goto Done } }", []string{"pc |-> \"Done\""}, nil},
		{"tail recursion", "{ procedure F(a){ L: call F(a); return } { S: call F(0) } }", []string{"UNCHANGED <<stack>>"}, nil},
		{"tail transfer", "{ procedure F(a){ L: return } procedure G(b){ R: call F(b); return } { S: call G(1) } }", []string{"pc |-> Head(stack).pc", "\\o Tail(stack)"}, nil},
		{"nested list", "{ variable x=TRUE; { L: x:=\n    /\\ TRUE\n    /\\ FALSE } }", []string{"(TRUE) /\\ (FALSE)"}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x := translated(t, bindSource(t, file(t, module(tc.body))))
			for _, s := range tc.want {
				if !strings.Contains(strings.Join(strings.Fields(x.Body), " "), s) {
					t.Errorf("missing %q in %s", s, x.Body)
				}
			}
			for _, s := range tc.absent {
				if strings.Contains(x.Body, s) {
					t.Errorf("unexpected %q in %s", s, x.Body)
				}
			}
		})
	}
}

func TestTranslationOptions(t *testing.T) {
	src := "\\* PlusCal options (wfNext, noDoneDisjunct)\n" + module("{ variable x=0; { L: with(i=2) x:=i } }")
	x := translated(t, bindSource(t, file(t, src)))
	if !strings.Contains(x.Body, "WF_vars(Next)") || strings.Contains(x.Body, "Terminating") || !strings.Contains(x.Body, "Termination ==") {
		t.Fatal(x.Body)
	}
	saved := strings.Replace(src, "====", x.Body+"====", 1)
	if translated(t, bindSource(t, file(t, saved))).Body != x.Body {
		t.Fatal("generated alias drift")
	}
	for _, m := range x.Mappings {
		if m.Original.Text() == "x:=i" && strings.Contains(x.Body[m.Generated.Start:m.Generated.End], "x' = (PcalWith0)") {
			return
		}
	}
	t.Fatal("missing source mapping for assignment")
}

// Quicksort uses a!2!2!1!(I) in a proof. Follow the same selector path
// through the parsed output to ensure the existential is still accessible.
func TestActionSelectors(t *testing.T) {
	x := translated(t, bindSource(t, file(t, module("{ variables U={1}, v=0; { a: while(U # {}){ with(i \\in U){ if(i=1) U:={} else U:={2} } } } }"))))
	tree, e := parser.Parse(t.Context(), file(t, "---- MODULE M ----\n"+x.Body+"===="))
	if e != nil {
		t.Fatal(e)
	}
	var id syntax.ID
	for i := tree.First(tree.Root); i != 0; i = tree.Next(i) {
		if tree.Name(i) == "a" {
			id = tree.Last(i)
		}
	}
	for i, k := range []syntax.Kind{syntax.List, syntax.If, syntax.List, syntax.Quantifier} {
		for tree.Nodes[id].Kind == syntax.Group {
			id = tree.First(id)
		}
		if id == 0 || tree.Nodes[id].Kind != k {
			t.Fatalf("selector %d failed in %s", i, x.Body)
		}
		id = tree.First(id)
		if i < 2 {
			id = tree.Next(id)
		}
	}
}

func BenchmarkCompile(b *testing.B) {
	a := bindSource(b, loadFixture(b, "Countdown.input"))
	for b.Loop() {
		if _, e := Compile(b.Context(), a); e != nil {
			b.Fatal(e)
		}
	}
}

func TestParallelCompilation(t *testing.T) {
	b := bindSource(t, file(t, module("{ variable x=0; macro M(a){with(i=2){x:=a+i}} { L: M(1); B: M(x) } }")))
	want := translated(t, b)
	for i := 0; i < 8; i++ {
		t.Run("shared tree", func(t *testing.T) {
			t.Parallel()
			if !reflect.DeepEqual(want, translated(t, b)) {
				t.Fatal("shared compiler state")
			}
		})
	}
}
