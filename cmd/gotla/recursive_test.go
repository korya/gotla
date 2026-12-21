package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

const sumDef = `RECURSIVE Sum(_, _)
Sum(F(_), n) == IF n = 0 THEN 0 ELSE F(n) + Sum(F, n-1)
Sq(v) == v*v
`

func testRecursiveOperators(t *testing.T, p *projectCLI) {
	const name = "Probe.tla"
	path := p.path(name)
	cfg := p.path("Probe.cfg")
	const head = "---- MODULE Probe ----\nEXTENDS Integers, TLC, Sequences\n"
	const config = "INIT Init\nNEXT Next\nINVARIANT OK\n"
	fmtRun, assertFile := formatHelpers(t, p)
	p.write("Probe.cfg", config)
	p.run(0, "validate", p.path("Fold.tla"))
	if r := p.run(0, "check", p.path("Fold.tla"), "--config", p.path("Fold.cfg")); r.Count != 5 || !r.Exhaustive {
		t.Fatal(r)
	}
	// Arithmetic expectations are independent of the compiled worker.
	for _, tc := range []struct{ name, defs, condition string }{
		{"empty", sumDef, "Sum(Sq,0)=0"},
		{"singleton", sumDef, "Sum(Sq,1)=1"},
		{"squares", sumDef, "Sum(Sq,3)=14"},
		{"depth boundary", sumDef, "Sum(Sq,256)=5625216"},
		{"current state", sumDef, "Sum(Sq,x)=IF x=2 THEN 5 ELSE x"},
		{"state callback", sumDef + "Add(v)==v+x", "Sum(Add,3)=6+3*x"},
		{"lambda", sumDef, "Sum(LAMBDA i:i+x,3)=6+3*x"},
		{"quantified capture", sumDef, `\A k \in 1..3: Sum(LAMBDA i:i+k,3)=6+3*k`},
		{"local capture", sumDef + "Weight(k)==LET Times(v)==k*v IN Sum(Times,3)", "Weight(2)=12 /\\ Weight(5)=30"},
		{"wrapped", sumDef + "Wrap(H(_),m)==Sum(H,m)\nAgain(A(_))==Wrap(A,3)", "Again(Sq)=14"},
		{"named nesting", sumDef + "Row(i)==LET Add(j)==i+j+x IN Sum(Add,2)", "Sum(Row,3)=21+6*x"},
		{"lambda nesting", sumDef, "Sum(LAMBDA i:Sum(LAMBDA j:i+j+x,2),3)=21+6*x"},
		{"multiple sites", sumDef, "Sum(Sq,3)+Sum(LAMBDA i:i,3)=20"},
		{"read after return", strings.Replace(sumDef, "F(n) + Sum(F, n-1)", "Sum(F,n-1)+F(n)", 1), "Sum(Sq,3)=14"},
		{"last position", `RECURSIVE R(_,_)
R(n,F(_))==IF n=0 THEN 0 ELSE F(n)+R(n-1,F)`, "R(3,LAMBDA i:i)=6"},
		{"middle position", `RECURSIVE R(_,_,_)
R(n,F(_),s)==IF n>Len(s) THEN 0 ELSE F(s[n])+R(n+1,F,s)`, "R(1,LAMBDA i:i,<<2,4,7>>)=13"},
		{"sequence", `RECURSIVE R(_,_,_)
R(F(_),s,n)==IF n>Len(s) THEN <<>> ELSE <<F(s[n])>> \o R(F,s,n+1)`, "R(LAMBDA i:i+x,<<2,4>>,1) = <<2+x,4+x>>"},
		{"binary", `RECURSIVE R(_,_)
R(F(_,_),n)==IF n=0 THEN 0 ELSE F(n,x)+R(F,n-1)`, "R(LAMBDA a,b:a+b,3)=6+3*x"},
		{"two callbacks", `RECURSIVE R(_,_,_)
R(F(_),n,G(_,_))==IF n=0 THEN 0 ELSE F(n)+G(n,x)+R(F,n-1,G)`, "R(LAMBDA i:i,3,LAMBDA a,b:a+b)=12+3*x"},
		{"local recursion", "", `LET RECURSIVE R(_,_)
       R(F(_),n)==IF n=0 THEN 0 ELSE F(n)+R(F,n-1)
   IN R(LAMBDA i:i,3)=6`},
		{"forward reference", `RECURSIVE R(_,_)
Id(i)==i
Before==R(Id,3)
R(F(_),n)==IF n=0 THEN 0 ELSE F(n)+R(F,n-1)`, "Before=6"},
		{"two branches", `RECURSIVE R(_,_)
R(F(_),n)==IF n<2 THEN F(n) ELSE R(F,n-1)+R(F,n-2)`, "R(LAMBDA i:i,8)=21"},
		{"false branch", sumDef, `Sum(LAMBDA i:1 \div 0,0)=0`},
		{"empty unused effect", `RECURSIVE R(_,_,_)
R(F(_),n,u)==IF n=0 THEN TRUE ELSE R(F,n-1,F(n))`, "R(PrintT,2,TRUE)"},
		{"unused failing expression", `RECURSIVE R(_,_,_)
R(F(_),n,u)==IF n=0 THEN TRUE ELSE R(F,n-1,F(n))`, `R(LAMBDA i:1 \div 0,2,TRUE)`},
		{"alternate comparison", strings.Replace(sumDef, "n = 0", "0 = n", 1), "Sum(Sq,3)=14"},
		{"unreachable call", sumDef, "IF x<3 THEN TRUE ELSE Sum(Sq,300)=0"},
		{"repeated callback", sumDef + "Row(k)==Sum(LAMBDA j:j*k,2)", "Sum(Row,2)=9 /\\ Sum(Row,3)=18"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := head + cycle + tc.defs + "\nOK == " + tc.condition + "\n====\n"
			p.write(name, src)
			for pass := 0; pass < 2; pass++ {
				p.run(0, "validate", path)
				r := p.run(0, "check", path, "--config", cfg)
				if !r.Exhaustive || r.Count != 3 || len(r.Completed) != 2 {
					t.Fatal(r)
				}
				if pass == 0 {
					preview := fmtRun(0, "", name)
					assertFile(name, src)
					fmtRun(0, "", name, "--write")
					assertFile(name, preview)
					fmtRun(0, "", name, "--check")
					if fmtRun(0, "", name) != preview {
						t.Fatal("unstable formatting")
					}
				}
			}
		})
	}
	for _, tc := range []struct{ name, body, want string }{
		{"level before self-call", `RECURSIVE R(_,_,_)
R(F(_),n,y)==IF n=0 THEN F(y) ELSE R(F,n-1,x')
Prime(v)==v'
OK==R(Prime,2,x)=0`, "exceeds its allowed level"},
		{"level after self-call", `RECURSIVE R(_,_,_)
R(F(_),n,y)==IF n>0 THEN R(F,n-1,x') ELSE F(y)
Prime(v)==v'
OK==R(Prime,2,x)=0`, "exceeds its allowed level"},
		{"wrong declaration", strings.Replace(sumDef, "Sum(_, _)", "Sum(_)", 1), "inconsistent recursive"},
		{"value argument", sumDef + "OK==Sum(3,2)=0", "expected operator"},
		{"wrong lambda", sumDef + "OK==Sum(LAMBDA a,b:a+b,2)=0", "expected operator"},
		{"missing operator", sumDef + "OK==Sum(Unknown,2)=0", "Unknown"},
		{"wrong count", sumDef + "OK==Sum(Sq)=0", "requires 2"},
		{"operator as value", strings.Replace(sumDef, "F(n)", "F", 1), "requires 1"},
		{"recursive wrong arity", strings.Replace(sumDef, "Sum(F, n-1)", "Sum(n, n-1)", 1), "expected operator"},
		{"missing definition", "RECURSIVE Never(_,_)", "missing definition"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p.write(name, head+cycle+tc.body+"\n====\n")
			for pass := 0; pass < 2; pass++ {
				if pass == 1 {
					fmtRun(0, "", name, "--write")
				}
				for _, command := range []string{"validate", "check"} {
					r := p.run(3, command, path)
					if r.Kind != "semantic-error" || r.Line < 1 || r.Column < 1 || !strings.Contains(r.Message, tc.want) {
						t.Fatal(r)
					}
				}
			}
		})
	}
	for _, tc := range []struct{ name, body, want string }{
		{"changed", `Id(i)==i
RECURSIVE R(_,_)
R(F(_),n)==IF n=0 THEN 0 ELSE F(n)+R(Id,n-1)
OK==R(Id,3)=6`, "changing recursive"},
		{"wrapped callback", `RECURSIVE R(_,_)
R(F(_),n)==IF n=0 THEN 0 ELSE F(n)+R(LAMBDA k:F(k),n-1)
OK==R(LAMBDA i:i,3)=6`, "changing recursive"},
		{"swapped", `RECURSIVE R(_,_,_)
R(F(_),G(_),n)==IF n=0 THEN 0 ELSE F(n)+R(G,F,n-1)
OK==R(LAMBDA i:i,LAMBDA j:j,3)=6`, "changing recursive"},
		{"short circuit", `RECURSIVE R(_,_)
R(F(_),n)==IF FALSE /\ F(n) THEN TRUE ELSE R(F,n-1)
OK==R(PrintT,2)`, "lazy recursive"},
		{"lazy branch", `RECURSIVE R(_,_,_)
R(F(_),n,u)==IF n=0 THEN u ELSE R(F,n-1,F(n))
OK==R(PrintT,2,TRUE)`, "lazy recursive"},
		{"mutual", `RECURSIVE A(_,_), B(_,_)
A(F(_),n)==IF n=0 THEN 0 ELSE B(F,n-1)
B(G(_),m)==IF m=0 THEN 0 ELSE A(G,m-1)
OK==A(LAMBDA i:i,3)=0`, "mutually recursive"},
		{"recursive action", `RECURSIVE R(_,_)
R(F(_),n)==IF n=0 THEN x'=x ELSE F(n) /\ R(F,n-1)
OK==R(PrintT,1)`, "recursive action"},
		{"depth exceeded", sumDef + "OK==Sum(Sq,257)>0", "recursion depth"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p.write(name, head+cycle+tc.body+"\n====\n")
			p.run(0, "validate", path)
			p.write("Probe.cfg", config)
			if tc.name == "recursive action" {
				p.write("Probe.cfg", "INIT Init\nNEXT OK\n")
			}
			r := p.run(2, "check", path, "--config", cfg)
			if r.Exhaustive || !strings.Contains(r.Cause+r.Message, tc.want) {
				t.Fatal(r)
			}
		})
	}
}

func testRecursiveTranslation(t *testing.T, p *projectCLI) {
	const name = "Squares.tla"
	data, err := os.ReadFile("../../testdata/pluscal/workflows/Squares.tla")
	if err != nil {
		t.Fatal(err)
	}
	p.write(name, string(data))
	p.write("Squares.cfg", "SPECIFICATION Spec\nINVARIANT OK\n")
	path := p.path(name)
	check := func(code int) {
		t.Helper()
		r := p.run(code, "check", path, "--config", p.path("Squares.cfg"))
		if len(r.Translations) != 1 || r.Translations[0].Source != "saved-tla" || code == 0 && r.Count != 2 || code == 1 && r.Property != "OK" {
			t.Fatal(r)
		}
	}
	p.translate(t, name, 1, "needs translation", "--check")
	if r := p.run(3, "check", path); r.Kind != "missing-translation" {
		t.Fatal(r)
	}
	saved := p.translateAndSave(t, name, string(data))
	saved = strings.Replace(saved, "====", `OK == pc = "Done" => result = 14
====`, 1)
	p.write(name, saved)
	p.run(0, "validate", path)
	check(0)
	format, _ := formatHelpers(t, p)
	format(0, "", name, "--write")
	p.translate(t, name, 0, "", "--check")
	check(0)
	p.write(name, strings.Replace(saved, "Sum(Sq, 3)", "Sum(Sq, 2)", 1))
	check(0)
	cmd := exec.CommandContext(t.Context(), p.binary, "check", path)
	if out, err := cmd.CombinedOutput(); err != nil || !strings.Contains(string(out), "Algorithm checksum mismatch") {
		t.Fatal(err, string(out))
	}
	if r := p.run(3, "check", path, "--config", p.path("Broken.cfg")); len(r.Translations) != 1 || r.Translations[0].Algorithm != "mismatch" || r.Translations[0].Source != "not-run" {
		t.Fatal(r)
	}
	p.translate(t, name, 1, "needs translation", "--check")
	p.translate(t, name, 2, "--replace", "--write")
	p.translate(t, name, 0, "", "--write", "--replace")
	check(1)
}

func testRecursiveChecks(t *testing.T, p *projectCLI) {
	const head = "---- MODULE Probe ----\nEXTENDS Integers, TLC, Sequences\n"
	const standard = "INIT Init\nNEXT Next\n"
	path, cfg := p.path("Probe.tla"), p.path("Probe.cfg")
	p.write("Library.tla", "---- MODULE Library ----\nEXTENDS Naturals\n"+sumDef+"====\n")
	for _, tc := range []struct {
		name, src, config string
		exit              int
		property          string
	}{
		{"initial", sumDef + "VARIABLE x\nInit==x=Sum(Sq,1)\nNext==x'=x\nOK==x=1", standard + "INVARIANT OK", 0, ""},
		{"transition", sumDef + "VARIABLE x\nInit==x=0\nNext==x'=(x+Sum(Sq,1))%3\nOK==x<2", standard + "INVARIANT OK", 1, "OK"},
		{"assumption", sumDef + "ASSUME Sum(Sq,3)=14\n" + cycle, standard, 0, ""},
		{"import", "INSTANCE Library\n" + cycle + "OK==Sum(Sq,3)=14", standard + "INVARIANT OK", 0, ""},
		{"named instance", "Lib==INSTANCE Library\n" + cycle + "OK==Lib!Sum(Lib!Sq,3)=14", standard + "INVARIANT OK", 0, ""},
		{"invariant trace", sumDef + cycle + "OK==Sum(Sq,x)<5", standard + "INVARIANT OK", 1, "OK"},
		{"primed result", sumDef + cycle + `OK==[][Sum(Sq,x)' = Sum(Sq,x')]_x`, standard + "PROPERTY OK", 0, ""},
		{"known target", sumDef + cycle + `NoWrap==[][Sum(Sq,x)<=x']_x`, standard + "PROPERTY NoWrap", 1, "NoWrap"},
		{"deadlock", sumDef + "VARIABLE x\nInit==x=0\nNext==x<Sum(Sq,1) /\\ x'=x+1", standard, 1, "deadlock"},
		{"temporal pass", sumDef + cycle + "Spec==Init /\\ [][Next]_x /\\ WF_x(Next)\nLive==[]<>(Sum(Sq,x)=5)", "SPECIFICATION Spec\nPROPERTY Live", 0, ""},
		{"fair lasso", sumDef + cycle + "Spec==Init /\\ [][Next]_x /\\ WF_x(Next)\nLive==<>(Sum(Sq,x)=4)", "SPECIFICATION Spec\nPROPERTY Live", 1, "Live"},
		{"failing callback", sumDef + cycle + `OK==Sum(LAMBDA i:1 \div (i-1),2)>0`, standard + "INVARIANT OK", 3, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p.write("Probe.tla", head+tc.src+"\n====\n")
			p.write("Probe.cfg", tc.config+"\n")
			for pass := 0; pass < 2; pass++ {
				if pass == 1 {
					format, _ := formatHelpers(t, p)
					format(0, "", "Probe.tla", "--write")
				}
				p.run(0, "validate", path)
				r := p.run(tc.exit, "check", path, "--config", cfg)
				if r.Property != tc.property || r.Exhaustive != (tc.exit == 0) {
					t.Fatal(r)
				}
				if tc.exit == 1 {
					if r.Trace == nil || len(r.Trace.States) < 2 {
						t.Fatal(r)
					}
					states := r.Trace.States
					switch tc.name {
					case "transition", "invariant trace":
						if len(states) != 3 || states[2]["x"] != "2" {
							t.Fatal(states)
						}
					case "known target":
						if len(states) != 4 || states[3]["x"] != "0" {
							t.Fatal(states)
						}
					case "fair lasso":
						if r.Trace.Loop < 1 {
							t.Fatal(r.Trace)
						}
					case "deadlock":
						if states[1]["x"] != "1" || !p.run(0, "check", path, "--config", cfg, "--no-deadlock").Exhaustive {
							t.Fatal(states)
						}
					}
				}
				if tc.exit == 3 && (r.Kind != "evaluation" || r.Line == 0) {
					t.Fatal(r)
				}
			}
		})
	}
}
