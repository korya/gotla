package pluscal

import (
	"strings"
	"testing"

	"github.com/korya/gotla/internal/source"
)

func TestLabels(t *testing.T) {
	bindSource(t, file(t, module("{ procedure F(){ L: call F(); return } { B: call F(); goto Done } }")))
	for _, tc := range []struct{ body, labels string }{
		{"x:=1; x:=2; x:=3", "Lbl_1 Lbl_2 Lbl_3"},
		{"skip; while(TRUE){skip}; skip", "Lbl_1 Lbl_2 "},
		{"if(TRUE) x:=1 else x:=2; x:=3", "Lbl_1 Lbl_2"},
		{"either x:=1 or skip; x:=2", "Lbl_1 Lbl_2"},
		{"A: x:=1; B: x:=2; goto A", "A B "},
		{"if(TRUE) {L: skip}; M: skip", "Lbl_1 M"},
	} {
		text := module("{variable x=0; {" + tc.body + "}}")
		if strings.Contains(tc.body, "L:") {
			text = "\\* PlusCal options (label)\n" + text
		}
		bound := bindSource(t, file(t, text))
		var labels []string
		for _, s := range bound.Main {
			labels = append(labels, s.Label)
			if s.Source.Kind == Goto && s.Jump != bound.Main[0] {
				t.Fatal("wrong goto target")
			}
		}
		if got := strings.Join(labels, " "); got != tc.labels {
			t.Errorf("%s: %q", tc.body, got)
		}
	}
}

func TestSemanticErrors(t *testing.T) {
	for _, tc := range []struct{ body, reason string }{
		{"variable x=0,x=1; {skip}", "duplicate"},
		{"variable pc=0; {skip}", "reserved"},
		{"{L: skip; L: skip}", "duplicate label"},
		{"{Done: skip}", "reserved label"},
		{"{goto Unknown}", "non-existent"},
		{"{return}", "outside procedure"},
		{"{call Nope()}", "undefined"},
		{"{Nope()}", "undefined"},
		{"variable x=0; { L: x:=1; x:=2 }", "missing label"},
		{"variable x=0; { L: x:=1 || x:=2 }", "multiple assignment"},
		{"variable x=0; { L: x[1]:=1 || x:=2 }", "multiple assignment"},
		{"{ x:=1 }", "undeclared"},
		{"{ L: with (x=0){x:=1} }", "read-only"},
		{"{ L: with (x=0){Inner: skip} }", "inside with"},
		{"{ L: with (x=0){while(TRUE){skip}} }", "inside with"},
		{"process (p=1) {skip}", "missing label"},
		{"variable x=1; process (p=1) variable x=2; {L: skip}", "duplicate"},
		{"macro M(a) {a:=1} {M()}", "expects"},
		{"macro M(a) {a:=1} {M(1+1)}", "not assignable"},
		{"macro M() {M()} {M()}", "recursive macro"},
		{"macro M() {N()} macro N() {M()} {M()}", "recursive macro"},
		{"macro M() {L: skip} {M()}", "label inside macro"},
		{"procedure F(a){L: return} { B: call F() }", "expects"},
		{"{L: goto Stop; skip; Stop: skip}", "missing label"},
	} {
		t.Run(tc.reason, func(t *testing.T) {
			f := file(t, module("{"+tc.body+"}"))
			a, e := Parse(t.Context(), f)
			if e != nil {
				t.Fatal(e)
			}
			if b, e := Bind(t.Context(), a); e == nil || b != nil || e.Kind != "semantic-error" || !strings.Contains(e.Message, tc.reason) || e.At.File != f {
				t.Fatalf("%s: %v", tc.body, e)
			}
		})
	}
}

func TestMacroFrames(t *testing.T) {
	b := bindSource(t, file(t, module("{variables x=1,y=2; macro Put(a){a:=1} macro Forward(z){Put(z)} {A: Forward(x); B: Forward(y)}}")))
	for i, s := range b.Main {
		if s.Frame.Invocation.Name.Text() != "Put" || s.Frame.Caller.Invocation.Name.Text() != "Forward" || s.Writes[0] != b.Algorithm.Globals[i].Name {
			t.Fatal(s)
		}
	}
	if b.Main[0].Frame == b.Main[1].Frame || b.Main[0].Source != b.Main[1].Source {
		t.Fatal("macro definition or argument frame lost")
	}
}

func TestLexicalReferences(t *testing.T) {
	for _, tc := range []struct {
		expr          string
		global, local int
	}{
		{"[x |-> x].x", 1, 0},
		{"\\A x \\in {x}: x=x", 1, 2},
		{"{x \\in {x}: x>1}", 1, 1},
		{"{x+1:x \\in {x}}", 1, 1},
		{"[x \\in {x} |-> x]", 1, 1},
		{"LET F(x)==x+1 IN F(x)", 1, 1},
		{"Map(LAMBDA x: x+x,{x})", 1, 2},
		{"[x EXCEPT !.x=@+x]", 2, 0},
	} {
		t.Run(tc.expr, func(t *testing.T) {
			b := bindSource(t, file(t, module("{ variable x=1; {L: print "+tc.expr+"}}")))
			global, local := 0, 0
			for ref, decl := range b.Global.References {
				if ref.Text() != "x" {
					continue
				}
				if decl == b.Algorithm.Globals[0].Name {
					global++
				} else if decl.Text() == "x" {
					local++
				}
			}
			if global != tc.global || local != tc.local {
				t.Fatalf("got %d global %d local", global, local)
			}
		})
	}
}

func FuzzAlgorithm(f *testing.F) {
	for _, s := range []string{"{ {skip} }", "variable x=0; begin L: x:=1 end algorithm;", "{variable x=0; {while(TRUE){x:=x+1}}}", "{macro M(a){a:=1} {M(3)}}"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		if len(s) > 4096 {
			return
		}
		input, e := source.New("M.tla", module(s))
		if e != nil {
			return
		}
		if a, e := Parse(t.Context(), input); e == nil {
			if b, e := Bind(t.Context(), a); e == nil {
				_, _ = Compile(t.Context(), b)
				_, _ = AlgorithmChecksum(t.Context(), b)
			}
		}
	})
}
