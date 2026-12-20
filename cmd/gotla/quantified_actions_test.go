package main

import (
	"encoding/json"
	"os/exec"
	"strings"
	"testing"

	"github.com/korya/gotla/internal/eval"
	"github.com/korya/gotla/internal/optimize"
	"github.com/korya/gotla/internal/testbinary"
)

func TestQuantifiedActionsCLI(t *testing.T) {
	binary := testbinary.Candidate(t, ".")
	const model = `---- MODULE Jobs ----
EXTENDS Naturals
VARIABLES epoch,done,ready
Keys == 1..3
Init == epoch=0 /\ done=[j \in Keys |-> FALSE] /\ ready = <<TRUE,TRUE,FALSE>>
Finish(i,j) == /\ ready[i] /\ i>0
               /\ done'=[done EXCEPT ![j]=TRUE]
               /\ UNCHANGED <<epoch, ready>>
Next == (\E i,j \in Keys: Finish(i,j)) \/ (epoch=1 /\ UNCHANGED <<epoch,done,ready>>)
Safe == ~done[2]
Live == <>done[1]
====
`
	const basic = "INIT Init\nNEXT Next\n"
	for _, tc := range []struct {
		name, old, new, cfg string
		exit                int
		planned             bool
		count               int
	}{
		{"all subsets", "", "", "", 0, true, 8},
		{"guard depends on target", "i>0", "j>1", "", 0, false, 4},
		{"value depends on witness", "![j]=TRUE", "![j]=(i=2)", "", 0, false, 8},
		{"value depends on target", "![j]=TRUE", "![j]=(j>2)", "", 0, true, 2},
		{"late lookup", "<<TRUE,TRUE,FALSE>>", "<<TRUE>>", "", 3, true, 0},
		{"limit before bad guard", "<<TRUE,TRUE,FALSE>>", "<<TRUE>>", "INVARIANT Safe", 2, true, 0},
		{"failure before bad guard", "<<TRUE,TRUE,FALSE>>", "<<TRUE>>", "INVARIANT Safe", 1, true, 0},
		{"deadlock disabled", "TRUE,TRUE,FALSE", "FALSE,FALSE,FALSE", "CHECK_DEADLOCK FALSE", 0, true, 1},
		{"identity valid", "i>0", `[k \in Keys |-> k][i]>0`, "", 0, false, 8},
		{"no witness", "TRUE,TRUE,FALSE", "FALSE,FALSE,FALSE", "", 1, true, 0},
		{"safety", "", "", "INVARIANT Safe", 1, true, 0},
		{"fair loop", "", "", "PROPERTY Live", 1, true, 0},
		{"limit", "", "", "INVARIANT Safe", 2, true, 0},
		{"identity domain", "i>0", `[k \in 2..3 |-> k][i]>0`, "", 3, false, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := stage(t, binary)
			c.write("Jobs.tla", strings.Replace(model, tc.old, tc.new, 1))
			c.write("Jobs.cfg", basic+tc.cfg+"\n")
			code := compileModel(t, c.path("Jobs.tla"), c.path("Jobs.cfg"))
			plan, err := optimize.Analyze(t.Context(), code)
			if err != nil || (len(plan.Witnesses) > 0) != tc.planned {
				t.Fatalf("expected reduction %v, got %v, err %v", tc.planned, plan.Witnesses, err)
			}
			if strings.HasPrefix(tc.name, "identity") && len(plan.Identity) == 0 {
				t.Fatal("identity specialization missing")
			}
			args := []string{"check", "Jobs.tla", "--json"}
			var limit uint32
			if tc.exit == 2 {
				args = append(args, "--max-states", "1")
				limit = 1
			}
			cmd := exec.CommandContext(t.Context(), binary, args...)
			cmd.Dir = c.dir
			out, err := cmd.Output()
			var r observation
			if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != tc.exit || json.Unmarshal(out, &r) != nil {
				t.Fatalf("%v %s", err, out)
			}
			switch tc.exit {
			case 0:
				if r.Outcome != "pass" || int(r.Count) != tc.count {
					t.Fatal(string(out))
				}
			case 1:
				if r.Outcome != "violation" || r.Trace == nil {
					t.Fatal(string(out))
				}
				switch tc.name {
				case "safety", "failure before bad guard":
					if r.Property != "Safe" || len(r.Trace.States) != 2 {
						t.Fatal(string(out))
					}
				case "fair loop":
					if r.Property != "Live" || r.Trace.Loop == 0 {
						t.Fatal(string(out))
					}
				case "no witness":
					if r.Kind != "deadlock" || len(r.Trace.States) != 1 {
						t.Fatal(string(out))
					}
				}
			case 2:
				if r.Cause != "state-limit" || len(r.Pending) == 0 {
					t.Fatal(string(out))
				}
			case 3:
				if r.Kind != "evaluation" || r.Line != 6 || !strings.Contains(r.Message, "key outside function domain") {
					t.Fatal(string(out))
				}
			}
			compareWorkers(t, code, limit, string(out))
		})
	}
}

// Force the post-search label cache on an instance whose caller and
// callee number the same variables differently.
func TestProjectedFairnessCLI(t *testing.T) {
	binary := testbinary.Candidate(t, ".")
	const base = `---- MODULE Pair ----
EXTENDS Naturals
VARIABLES x,y,k
vars == <<x,y,k>>
Init == x=0 /\ y=0 /\ k \in 1..80
A == x=0 /\ x'=1 /\ UNCHANGED <<y,k>>
B == y=0 /\ y'=1 /\ UNCHANGED <<x,k>>
Next == A \/ B
Spec == Init /\ [][Next]_vars /\ WF_vars(A) /\ SF_vars(B)
Goal == <>(x=1 /\ y=1)
====
`
	for _, tc := range []struct {
		name, goal string
		exit       int
	}{
		{"completion", "x=1 /\\ y=1", 0}, {"impossible", "x=2", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := stage(t, binary)
			c.write("Pair.tla", strings.Replace(base, "x=1 /\\ y=1", tc.goal, 1))
			c.write("Probe.tla", "---- MODULE Probe ----\nVARIABLES y,k,x\nINSTANCE Pair\n====\n")
			c.write("Probe.cfg", "SPECIFICATION Spec\nPROPERTY Goal\nCHECK_DEADLOCK FALSE\n")
			code := compileModel(t, c.path("Probe.tla"), c.path("Probe.cfg"))
			plan, err := optimize.Analyze(t.Context(), code)
			if err != nil {
				t.Fatal(err)
			}
			w := eval.NewPlanned(plan)
			expanded, err := w.PrepareTemporal(code)
			if err != nil || len(expanded.Temporal.Actions) != 2 || len(expanded.Temporal.Actions[0].Projection) != 3 || !eval.NewEdgeBatch(w).PrepareLabels(expanded.Temporal, 320) {
				t.Fatal("missing projected label cache", err)
			}
			cmd := exec.CommandContext(t.Context(), binary, "check", "Probe.tla", "--json")
			cmd.Dir = c.dir
			out, err := cmd.Output()
			var r observation
			if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != tc.exit || json.Unmarshal(out, &r) != nil {
				t.Fatalf("%v %s", err, out)
			}
			if tc.exit == 0 {
				if r.Outcome != "pass" || r.Count != 320 || !r.Exhaustive {
					t.Fatal(string(out))
				}
			} else if r.Kind != "temporal" || r.Property != "Goal" || r.Trace == nil || r.Trace.Loop == 0 {
				t.Fatal(string(out))
			}
			compareWorkers(t, code, 0, string(out))
		})
	}
}
