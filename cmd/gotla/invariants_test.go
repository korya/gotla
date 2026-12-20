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
