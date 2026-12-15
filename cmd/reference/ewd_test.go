package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/korya/gotla/internal/conformance/corpus"
	"github.com/korya/gotla/internal/conformance/record"
)

// Run with pinned public inputs on the reference job. The positive
// configuration alone cannot distinguish a pass from an ignored property.
func TestEWD840Controls(t *testing.T) {
	inputs := os.Getenv("GOTLA_PUBLIC_INPUTS")
	if inputs == "" {
		t.Skip("set GOTLA_PUBLIC_INPUTS to the pinned inputs directory")
	}
	t.Chdir("../..")
	var pub corpus.Manifest
	if err := corpus.Read("testdata/suites/public.json", &pub); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(t.TempDir(), "gotla")
	if out, err := exec.Command("go", "build", "-o", bin, "./cmd/gotla").CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	for _, name := range []string{"Liveness", "TDSpec"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			for _, file := range []string{"EWD840.cfg", "EWD840.tla", "SyncTerminationDetection.tla", "TLAPS.tla"} {
				data, err := os.ReadFile(filepath.Join(inputs, file))
				if err != nil || record.Digest(data) != pub.Files[file].SHA256 {
					t.Fatal(file, err)
				}
				text := string(data)
				switch file {
				case "EWD840.tla":
					text = strings.Replace(text, `Spec == Init /\ [][Next]_vars /\ WF_vars(System)`, `Spec == Init /\ [][Next]_vars`, 1)
				case "EWD840.cfg":
					text = strings.Replace(text, "Liveness\n    TDSpec", name, 1)
				}
				if err = os.WriteFile(filepath.Join(dir, file), []byte(text), 0600); err != nil {
					t.Fatal(err)
				}
			}
			cmd := exec.CommandContext(t.Context(), bin, "check", "EWD840.tla", "--json")
			cmd.Dir = dir
			cmd.Env = []string{"PATH=/nonexistent"}
			raw, err := cmd.CombinedOutput()
			var r rawSafety
			if err == nil || cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 1 || json.Unmarshal(raw, &r) != nil || !replayEWD(r, name) {
				t.Fatal(err, string(raw))
			}
			r.Trace.Steps[0].Column++
			if replayEWD(r, name) {
				t.Fatal("accepted wrong source")
			}
			r.Trace.Steps[0].Column--
			r.Trace.States[0]["tcolor"] = `"white"`
			if replayEWD(r, name) {
				t.Fatal("accepted illegal initial state")
			}
			r.Trace.States[0]["tcolor"] = `"black"`
			r.Trace.States[r.Trace.Loop-1]["active"] = "(0 :> TRUE @@ 1 :> TRUE @@ 2 :> TRUE)"
			if replayEWD(r, name) {
				t.Fatal("accepted nonterminated loop")
			}
		})
	}
}

// Bit i names node i. Derive steps from the three-node algorithm rather
// than accepting the candidate's action name as evidence of occurrence.
type ewd struct {
	active, black, pos int
	tokenBlack         bool
}

func (s ewd) detected() bool { return s.pos == 0 && !s.tokenBlack && s.black&1 == 0 && s.active&1 == 0 }

func (s ewd) step(to ewd) string {
	bit := 1 << s.pos
	if s.pos == 0 && (s.tokenBlack || s.black&1 != 0) && to == (ewd{s.active, s.black &^ 1, 2, false}) {
		return "InitiateProbe"
	}
	if s.pos != 0 && (s.active&bit == 0 || s.tokenBlack || s.black&bit != 0) && to == (ewd{s.active, s.black &^ bit, s.pos - 1, s.tokenBlack || s.black&bit != 0}) {
		return "System"
	}
	for i := range 3 {
		if s.active&(1<<i) == 0 {
			continue
		}
		next := s
		next.active &^= 1 << i
		if next == to {
			return "Environment"
		}
		for j := range 3 {
			if j == i {
				continue
			}
			next = s
			next.active |= 1 << j
			if j > i {
				next.black |= 1 << i
			}
			if next == to {
				return "Environment"
			}
		}
	}
	return ""
}

func ewdBits(text string, no, yes string) int {
	for mask := range 8 {
		vals := [3]string{no, no, no}
		for i := range vals {
			if mask&(1<<i) != 0 {
				vals[i] = yes
			}
		}
		if text == fmt.Sprintf("(0 :> %s @@ 1 :> %s @@ 2 :> %s)", vals[0], vals[1], vals[2]) {
			return mask
		}
	}
	return -1
}

func replayEWD(r rawSafety, name string) bool {
	tr := r.Trace
	if r.Outcome != "violation" || r.Kind != "temporal" || r.Property != name || tr.Loop < 1 || tr.Loop > len(tr.States) || len(tr.Steps) != len(tr.States) || len(r.Pending) != 0 || !slices.Equal(r.Completed, []string{"TypeOK", "TerminationDetection", "Inv", name}) {
		return false
	}
	at := map[string][2]int{"Init": {30, 3}, "System": {69, 25}, "InitiateProbe": {41, 3}, "Environment": {94, 16}}
	rows := make([]ewd, len(tr.States))
	for j, s := range tr.States {
		pos, err := strconv.Atoi(s["tpos"])
		v := ewd{ewdBits(s["active"], "FALSE", "TRUE"), ewdBits(s["color"], `"white"`, `"black"`), pos, s["tcolor"] == `"black"`}
		if err != nil || len(s) != 4 || v.active < 0 || v.black < 0 || pos < 0 || pos > 2 || !v.tokenBlack && s["tcolor"] != `"white"` {
			return false
		}
		rows[j] = v
		action := "Init"
		if j > 0 {
			action = rows[j-1].step(v)
		} else if !v.tokenBlack {
			return false
		}
		step := tr.Steps[j]
		if action == "" || step.Action != action || step.File != "EWD840.tla" || at[action] != [2]int{step.Line, step.Column} {
			return false
		}
	}
	last, start := rows[len(rows)-1], rows[tr.Loop-1]
	if last != start && last.step(start) == "" {
		return false
	}
	// Termination is stable. On a violating loop the abstract detection
	// step stays enabled, yet the flag never becomes true.
	for _, s := range rows[tr.Loop-1:] {
		if s.active != 0 || s.detected() {
			return false
		}
	}
	return true
}
