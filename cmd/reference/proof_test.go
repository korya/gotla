package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/korya/gotla/internal/testbinary"
)

func TestProofModels(t *testing.T) {
	t.Chdir("../..")
	bin := testbinary.Candidate(t, "./cmd/gotla")
	const header = "---- MODULE M ----\nVARIABLE x\nInit == x = FALSE\nNext == x' = ~x\nP(v) == v = TRUE \\/ v = FALSE\nSafe == P(x)\nSpec == Init /\\ [][Next]_x"
	const proof = "\nTHEOREM Safe\n<1> USE DEF P\n<1>a CASE x = TRUE\n <2>. SUFFICES ASSUME x = TRUE PROVE Safe\n OBVIOUS\n <2> QED BY DEF Safe, P\n<1> HIDE DEF P\n<1> QED BY <1>a\n===="
	for _, tc := range []struct {
		name, source, want, reason string
		exit                       int
	}{
		{"steps", header + proof, "pass", "", 0},
		{"invariant", strings.Replace(header, "P(x)", "~x", 1) + proof, "violation", "", 1},
		{"unknown", header + strings.Replace(proof, "USE DEF P", "USE DEF Unknown", 1), "input-error", "unknown operator", 3},
		{"arity", header + strings.Replace(proof, "BY <1>a", "BY P", 1), "input-error", "requires 1 arguments", 3},
		{"strong", header + " /\\ \\A i \\in {1,2} : SF_x(Next)\n====", "incomplete", "quantified fairness", 2},
		{"weak", header + " /\\ \\A i \\in {1,2} : (WF_x(Next))\n====", "incomplete", "quantified fairness", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			for file, data := range map[string]string{"M.tla": tc.source, "M.cfg": "SPECIFICATION Spec\nINVARIANT Safe\n"} {
				if err := os.WriteFile(filepath.Join(dir, file), []byte(data), 0600); err != nil {
					t.Fatal(err)
				}
			}
			cmd := exec.CommandContext(t.Context(), bin, "check", "M.tla", "--config", "M.cfg", "--json")
			cmd.Dir = dir
			data, _ := cmd.CombinedOutput()
			var o struct {
				Outcome, Message, Property string
				Count                      int
			}
			if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != tc.exit || json.Unmarshal(data, &o) != nil || o.Outcome != tc.want || !strings.Contains(o.Message, tc.reason) || tc.exit == 0 && o.Count != 2 || tc.exit == 1 && o.Property != "Safe" {
				t.Fatal(string(data))
			}
		})
	}
}
