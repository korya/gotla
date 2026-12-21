package pluscal

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/syntax"
)

func file(t testing.TB, text string) *source.File {
	t.Helper()
	f, e := source.New("M.tla", text)
	if e != nil {
		t.Fatal(e)
	}
	return f
}

func module(body string) string { return "---- MODULE M ----\n(* --algorithm A " + body + " *)\n====" }

func loadFixture(t testing.TB, name string) *source.File {
	t.Helper()
	b, e := os.ReadFile(filepath.Join("../../testdata/pluscal", name+".tla"))
	if e != nil {
		t.Fatal(e)
	}
	return file(t, string(b))
}

func bindSource(t testing.TB, f *source.File) *Bound {
	t.Helper()
	a, e := Parse(t.Context(), f)
	if e != nil {
		t.Fatal(e)
	}
	b, e := Bind(t.Context(), a)
	if e != nil {
		t.Fatal(e)
	}
	return b
}

func TestPositiveFixtures(t *testing.T) {
	for _, name := range []string{"SwitchC", "SwitchP", "FairSwitch", "Swap", "Workers", "Names", "Calls", "Countdown"} {
		t.Run(name, func(t *testing.T) {
			for _, suffix := range []string{".input", ".expected"} {
				b := bindSource(t, loadFixture(t, name+suffix))
				a := b.Algorithm
				switch name {
				case "SwitchC", "SwitchP", "FairSwitch":
					if a.Braces != (name != "SwitchP") || a.Fair != (name == "FairSwitch") || len(b.Main) != 1 || b.Main[0].Label != "SetFlag" || b.Main[0].Writes[0] != a.Globals[0].Name {
						t.Fatal(a)
					}
				case "Swap":
					step := b.Main[0]
					if step.Frame.Invocation != a.Body[0] || step.Source != a.Macros[0].Body[0] || step.Label != "Step" || step.Writes[0] != a.Globals[0].Name || step.Writes[1] != a.Globals[1].Name {
						t.Fatal(step)
					}
				case "Workers":
					worker := &a.Processes[0]
					if worker.Fair != Strong || !worker.In || b.Bodies[worker][0].Modifier != Excluded {
						t.Fatal(worker)
					}
				case "Names":
					for i, variable := range []string{"v_", "v"} {
						r := &a.Processes[i]
						if b.Names[r.Locals[0].Name] != variable || b.Bodies[r][0].Label != []string{"Step_", "Step"}[i] {
							t.Fatal(r)
						}
					}
				case "Calls", "Countdown":
					r := &a.Procedures[0]
					if b.Main[0].Callee != r || len(r.Params) != 1 {
						t.Fatal(r)
					}
					if name == "Countdown" && b.Bodies[r][0].Branches[0][0].Callee != r {
						t.Fatal("lost recursive call")
					}
				}
			}
		})
	}
}

func TestNegativeFixtures(t *testing.T) {
	for _, tc := range []struct {
		name, kind   string
		line, column int
	}{
		{"Broken", "syntax-error", 5, 3}, {"Unicode", "syntax-error", 3, 14},
		{"DoubleWrite", "semantic-error", 6, 9}, {"MissingLabel", "semantic-error", 5, 14},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := loadFixture(t, tc.name+".input")
			a, e := Parse(t.Context(), f)
			if e == nil {
				_, e = Bind(t.Context(), a)
			}
			if e == nil || e.At.File != f || e.Kind != tc.kind {
				t.Fatal(e)
			}
			if l, c := e.At.Position(); l != tc.line || c != tc.column {
				t.Fatal(e)
			}
		})
	}
}

func TestGrammar(t *testing.T) {
	for _, body := range []string{
		"variables x=0; y=1; begin L: if x=1 then x:=y elsif x=0 then skip else print x end if; end algorithm;",
		"{variables x=0, y=1; { L: if (x=1) x:=y; else if (x=0) skip; else print x; }}",
		"variable x=0; begin L: either when TRUE; x:=1 or await FALSE; x:=2 end either; end algorithm;",
		"{ variable x=0; { L: either {when TRUE; x:=1} or {await FALSE; x:=2} }}",
		"{ variable x=0; { L: with (a \\in {1,2}; b= <<a,1>>) { x:=b[1] } }}",
		"variable x=0; begin L: with a \\in {1,2}, b= <<a,1>> do x:=b[1] end with end algorithm;",
		"{ variable x= <<>>; { L: x:=<<1,2>> }}",
		"{ variable r=[a |-> <<1,2>>]; { L: r.a[1]:=2 || r.a[2]:=1 }}",
		"{ variable x=0; { A: while (x<2){x:=x+1}; B: assert x=2; goto Done }}",
		"{ variable x=0; { A: x:=1; goto A }}",
		"{ variable x=0; { A: x:=1; goto Done }}",
		"{ variable x=0; { A: if(TRUE){skip} else {skip}; x:=1 }}",
		"{ variable x=0; define { F(a)==[k \\in {0,1} |-> <<a,k>>] } { A: x:=F(x)[0] }}",
		"{ variable x=0; { A: print \"}; end if\"; (* nested (* ; *) *) x:=1 }}",
	} {
		b := bindSource(t, file(t, module(body)))
		if len(b.Main) == 0 || b.Main[0].Source.At.File != b.Algorithm.Comment.File {
			t.Fatal(body)
		}
	}
}

func TestOptions(t *testing.T) {
	bindSource(t, file(t, module(`{ { print "PlusCal options (unknown)" } }`)))
	for _, directive := range []string{"\\* PlusCal options (wf)\n", "(* PlusCal options (-wf) *)\n"} {
		base := module("{ process (p=1) { L: skip } }")
		for _, src := range []string{directive + base, base + "\n" + directive, strings.Replace(base, "(* --", directive+"(* --", 1)} {
			a := bindSource(t, file(t, src)).Algorithm
			if a.Options.Fairness != "wf" || a.Processes[0].Fair != Weak || a.Options.At.File == nil {
				t.Fatal(a)
			}
		}
	}
	body := "{ variable x=0; { L: x:=1; x:=2 } }"
	b := bindSource(t, file(t, "\\* PlusCal options (label, labelRoot Auto, termination)\n"+module(body)))
	if b.Main[1].Label != "Auto1" || b.Algorithm.Options.Fairness != "wf" {
		t.Fatal(b.Main)
	}
	src := strings.Replace(module("{ {skip} }"), "(* --", "S == \"PlusCal options (unknown)\"\n(* (* --algorithm Ignored *) --", 1)
	if bindSource(t, file(t, src)).Algorithm.Options.At.File != nil {
		t.Fatal("matched literal")
	}
}

func TestParseFailures(t *testing.T) {
	for _, src := range []string{
		module("{ {skip} } --algorithm B { {skip} }"),
		strings.TrimSuffix(module("{ {skip} }"), "===="),
		"---- MODULE M ----\n====\n" + module("{ {skip} }"),
		"---- MODULE Outer ----\n" + module("{ {skip} }") + "\n====",
		"---- MODULE M ----\nA==\"--algorithm\"\n====",
		module("{ { skip }"), module("{ { if () {skip} }}"), module("{ { x : = 1 } }"),
		module("{ { print 1 + ; } }"), module("{ { F(1,) } }"), module("{ { either skip } }"),
		module("begin if TRUE then skip end while end algorithm"),
		module("{ variable x = 1; { x := then }}"), module("{ { x+1:=2 }}"),
		module("{ {print \"broken} }"),
		strings.Replace(module("{ {skip} }"), "====", "(* --algorithm B { {skip} } *)\n====", 1),
		"\\* PlusCal options (wf,sf)\n" + module("{ {skip} }"),
		"\\* PlusCal options (-unknown)\n" + module("{ {skip} }"),
		"\\* PlusCal options (labelRoot)\n" + module("{ {skip} }"),
		"\\* PlusCal options (wf\n" + module("{ {skip} }"),
		module("{ {" + strings.Repeat("if(TRUE) ", 520) + "skip} }"),
	} {
		if a, e := Parse(t.Context(), file(t, src)); e == nil || a != nil || e.At.File == nil {
			t.Errorf("accepted %q", src)
		}
	}
}

func TestConcurrentBinding(t *testing.T) {
	f := loadFixture(t, "Countdown.input")
	a, e := Parse(t.Context(), f)
	if e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, e := Parse(ctx, f); e == nil || e.Kind != "cancelled" {
		t.Fatal(e)
	}
	if _, e := Bind(ctx, a); e == nil || e.Kind != "cancelled" {
		t.Fatal(e)
	}
	for i := 0; i < 8; i++ {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			bound, e := Bind(t.Context(), a)
			if e != nil || !reflect.DeepEqual(bound.Main[0].Source, a.Body[0]) {
				t.Fatal(e)
			}
		})
	}
}

func TestEmbeddedLayout(t *testing.T) {
	f := file(t, module("{ variable x=FALSE; {\r\n\tL: x := /\\ TRUE\r\n\t        /\\ FALSE;\r\n}}"))
	expr := bindSource(t, f).Main[0].Source.Writes[0].Value
	if expr.Nodes[expr.Root].Kind != syntax.List || expr.File != f || expr.Text(3) != "FALSE" {
		t.Fatal(expr)
	}
}

func BenchmarkParse(b *testing.B) {
	f := loadFixture(b, "Countdown.input")
	for b.Loop() {
		if _, e := Parse(b.Context(), f); e != nil {
			b.Fatal(e)
		}
	}
}

func BenchmarkBind(b *testing.B) {
	a, e := Parse(b.Context(), loadFixture(b, "Countdown.input"))
	if e != nil {
		b.Fatal(e)
	}
	for b.Loop() {
		if _, e := Bind(b.Context(), a); e != nil {
			b.Fatal(e)
		}
	}
}
