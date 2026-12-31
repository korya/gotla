package main

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/korya/gotla/internal/optimize"
)

func TestInvariantReuseCLI(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "gotla")
	if data, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatal(err, string(data))
	}
	const model = `---- MODULE Pairs ----
EXTENDS Integers
VARIABLES n,x,y
Keys == 1..3
Init == n=0 /\ x=[k \in Keys |-> 0] /\ y=x
Next == /\ n<2
        /\ n'=n+1
        /\ x'=IF n=0 THEN x ELSE UPDATE
        /\ UNCHANGED y
Safe == /\ n \in 0..2
        /\ \A i,j \in Keys : x[i] <= y[j]
====
`
	for _, tc := range []struct {
		name, update string
		exit         int
	}{
		{"safe", `[x EXCEPT ![3]=-1]`, 0},
		{"violation", `[x EXCEPT ![3]=1]`, 1},
		{"missing key", `[i \in 1..2 |-> 0]`, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := stage(t, binary)
			c.write("Pairs.tla", strings.Replace(model, "UPDATE", tc.update, 1))
			c.write("Pairs.cfg", "INIT Init\nNEXT Next\nINVARIANT Safe\nCHECK_DEADLOCK FALSE\n")
			src, cfg := c.path("Pairs.tla"), c.path("Pairs.cfg")
			p := compileModel(t, src, cfg)
			plan, err := optimize.Analyze(t.Context(), p)
			if err != nil || len(plan.InvariantClauses) != 2 || plan.InvariantClauses[1].Indexed != [2]uint64{2, 4} {
				t.Fatalf("expected indexed proof, got %+v, %v", plan, err)
			}
			r := c.run(tc.exit, "check", src, "--config", cfg)
			switch tc.exit {
			case 0:
				if !r.Exhaustive || r.Count != 3 || r.Outcome != "pass" {
					t.Fatal(r)
				}
			case 1:
				if r.Kind != "invariant" || r.Property != "Safe" || r.Trace == nil || len(r.Trace.States) != 3 || r.Trace.States[2]["n"] != "2" {
					t.Fatal(r)
				}
			case 3:
				if r.Kind != "evaluation" || r.Line != 11 || !strings.Contains(r.Message, "key outside function domain") {
					t.Fatal(r)
				}
			}
		})
	}
}

func TestProjectionCLI(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "gotla")
	if out, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	const model = `---- MODULE Reuse ----
EXTENDS Integers
VARIABLES a,b,c,d,t
vars == <<a,b,c,d,t>>
Matches(x,u) == x = a \/ x = b \/ x = c \/ (x = d /\ u = 1)
S(u) == {x \in 0..3 : TEST}
Init == a=0 /\ b=0 /\ c=0 /\ d=0 /\ t=0
Next == \/ /\ t < 10 /\ t'=t+1 /\ UNCHANGED <<a,b,c,d>>
        \/ /\ t = 10 /\ d'=1 /\ UNCHANGED <<a,b,c,t>>
Inv == \A u \in {0,1} : S(u) = {0}
Edge == [][\A u \in {0,1} : S(u)' = S(u)]_vars
====
`
	// Expand enough calls to exercise the expensive-expression path.
	source := strings.Replace(model, "TEST", strings.Repeat(`Matches(x,u) \/ `, 7)+"Matches(x,u)", 1)
	for _, tc := range []struct {
		name, old, new, cfg, kind string
		exit                      int
	}{
		{"pass", "d'=1", "d'=0", "PROPERTY Edge", "", 0},
		{"late invariant", "", "", "INVARIANT Inv", "invariant", 1},
		{"late edge", "", "", "PROPERTY Edge", "action", 1},
		{"known target", `d=0 /\ t=0`, `((d=0 /\ t=0) \/ (d=1 /\ t=10))`, "PROPERTY Edge", "action", 1},
		{"excluded target", "Inv ==", "Admit == d=0\nInv ==", "CONSTRAINT Admit\nINVARIANT Inv", "invariant", 1},
		{"lazy failure", `x = d /\ u = 1`, `IF d = 1 THEN (1 \div 0) = 1 ELSE FALSE`, "PROPERTY Edge", "evaluation", 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := stage(t, binary)
			c.write("Reuse.tla", strings.Replace(source, tc.old, tc.new, 1))
			c.write("Reuse.cfg", "INIT Init\nNEXT Next\nCHECK_DEADLOCK FALSE\n"+tc.cfg+"\n")
			src, cfg := c.path("Reuse.tla"), c.path("Reuse.cfg")
			if tc.name == "late invariant" || tc.name == "late edge" {
				plan, err := optimize.Analyze(t.Context(), compileModel(t, src, cfg))
				if err != nil {
					t.Fatal(err)
				}
				if len(plan.FilterInputs) == 0 || tc.name == "late invariant" && len(plan.InvariantInputs) != 1 {
					t.Fatalf("expected projection plans: %v %v", plan.FilterInputs, plan.InvariantInputs)
				}
				for _, q := range plan.FilterInputs {
					if q.Count != 5 {
						t.Fatal(q)
					}
				}
			}
			r := c.run(tc.exit, "check", src, "--config", cfg)
			if r.Kind != tc.kind {
				t.Fatal(r)
			}
			switch tc.exit {
			case 0:
				if !r.Exhaustive || r.Count != 11 || r.Outcome != "pass" {
					t.Fatal(r)
				}
			case 1:
				want := "Inv"
				if tc.kind == "action" {
					want = "Edge"
				}
				if r.Property != want || r.Trace == nil || len(r.Trace.States) != 12 || r.Trace.States[11]["d"] != "1" {
					t.Fatal(r)
				}
			case 3:
				if r.Line != 5 || !strings.Contains(r.Message, "division by zero") {
					t.Fatal(r)
				}
			}
		})
	}
}
