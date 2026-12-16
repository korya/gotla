package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/korya/gotla/internal/conformance/adapter"
	"github.com/korya/gotla/internal/conformance/record"
	"github.com/korya/gotla/internal/conformance/replay"
	"github.com/korya/gotla/internal/testbinary"
)

// Keep the control independent of the compiler. Its four states and fairness
// outcomes were checked against TLC, including the decisive final participant.
func TestActorCLI(t *testing.T) {
	t.Chdir("../..")
	bin := testbinary.Candidate(t, "./cmd/gotla")
	const actors = `---- MODULE Actors ----
EXTENDS Naturals
VARIABLES turn, done
vars == <<turn,done>>
Init == /\ turn = TRUE /\ done = FALSE
Tick == /\ turn' = ~turn /\ UNCHANGED done
Serve == /\ ~done /\ (%s) /\ done' = TRUE /\ UNCHANGED turn
Step(i) == IF i = %d THEN Serve ELSE Tick
Next == Tick \/ Serve
Base == Init /\ [][Next]_vars
Fair == %s
Spec == Base /\ Fair
Goal == <>done
====
`
	const weak = `\A i \in 1..2: WF_vars(Step(i))`
	const strong = `\A i \in 1..2: SF_vars(Step(i))`
	for _, tc := range []struct {
		name, config, guard, fair string
		server, exit              int
	}{
		{"clock only", "BaseTRUE", "TRUE", "WF_vars(Tick)", 2, 1},
		{"clock only alternating", "BaseFALSE", "turn", "WF_vars(Tick)", 2, 1},
		{"weak", "WeakTRUE", "TRUE", weak, 2, 0},
		{"weak alternating", "WeakFALSE", "turn", weak, 2, 1},
		{"strong", "StrongTRUE", "TRUE", strong, 2, 0},
		{"strong alternating", "StrongFALSE", "turn", strong, 2, 0},
		{"aggregate permits starvation", "BaseTRUE", "TRUE", "WF_vars(Next)", 2, 1},
		{"last required", "WeakTRUE", "TRUE", `\A i \in 1..65: WF_vars(Step(i))`, 65, 0},
		{"last omitted", "BaseTRUE", "TRUE", `\A i \in 1..64: WF_vars(Step(i))`, 65, 1},
		{"fairness as property", "Property", "TRUE", weak, 2, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			spec, goal := "Spec", "Goal"
			if tc.config == "Property" {
				spec, goal = "Base", "Fair"
			}
			cfg := tc.config + ".cfg"
			files := map[string]string{
				"Actors.tla": fmt.Sprintf(actors, tc.guard, tc.server, tc.fair),
				cfg:          "SPECIFICATION " + spec + "\nPROPERTY " + goal + "\n",
			}
			for name, data := range files {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
					t.Fatal(err)
				}
			}
			cmd := exec.CommandContext(t.Context(), bin, "check", "Actors.tla", "--config", cfg, "--json")
			cmd.Dir = dir
			cmd.Env = []string{"PATH=/nonexistent"}
			out, err := cmd.CombinedOutput()
			var r adapter.NativeResult
			if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != tc.exit || json.Unmarshal(out, &r) != nil || r.Exhaustive != (tc.exit == 0) || len(r.Pending) != 0 || !slices.Equal(r.Completed, []string{goal, "deadlock"}) {
				t.Fatalf("%v: %s", err, out)
			}
			if tc.exit == 0 {
				if r.Outcome != "pass" || r.Count != 4 || len(r.Trace.States) != 0 {
					t.Fatal(string(out))
				}
			} else {
				c := record.Case{Root: "Actors", Config: cfg, Checks: []string{goal}}
				o := record.Observation{Fact: record.Fact{Kind: r.Kind, Property: r.Property}, Trace: r.Trace}
				if r.Outcome != "violation" || r.Kind != "temporal" || r.Property != goal || r.Line == 0 || replay.Check(c, o) != nil {
					t.Fatal(string(out))
				}
			}
			for name, want := range files {
				if got, e := os.ReadFile(filepath.Join(dir, name)); e != nil || string(got) != want {
					t.Fatalf("changed %s", name)
				}
			}
		})
	}
}
