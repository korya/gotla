package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/korya/gotla/internal/conformance/adapter"
	"github.com/korya/gotla/internal/conformance/record"
	"github.com/korya/gotla/internal/conformance/replay"
)

// Run the real binary independently of the canned release contract tests.
func TestSafetyCLI(t *testing.T) {
	t.Chdir("../..")
	cache := t.TempDir()
	bin := filepath.Join(cache, "gotla")
	if out, err := exec.Command("go", "build", "-o", bin, "./cmd/gotla").CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	ids := []string{"Counter-Bounded", "Counter-BelowTwo", "Seeds-Seeds", "Terminal-Terminal", "Terminal-Allow",
		"Switch-Pass", "Switch-Switch", "Inner-Layout", "Outer-Layout", "Bad-Bad", "Syntax-Bounded", "Counter-Wrong",
		"Counter-NoWrap", "Counter-Combined", "Clip-Clip", "Clip-Invariant", "Clip-Action", "Counter-Report",
		"Choices-Choices", "Values-Values", "UseLimit-UseLimit", "UseLimit-Override", "implicit", "implicit-violation", "explicit", "interrupt", "limit", "unsupported", "write-error"}
	if len(ids) != 29 {
		t.Fatal(ids)
	}
	seen := map[string]bool{}
	for _, id := range ids {
		if seen[id] {
			t.Fatal("duplicate", id)
		}
		seen[id] = true
		t.Run(id, func(t *testing.T) {
			dir := t.TempDir()
			if err := run(t.Context(), []string{"accept", "-candidate", bin, "-cache", dir, "-case", id}); err != nil {
				t.Fatal(err)
			}
			paths, err := filepath.Glob(filepath.Join(dir, "accept-*", "acceptance.json"))
			if err != nil || len(paths) != 1 {
				t.Fatal(paths, err)
			}
			var r struct{ Trials []acceptanceTrial }
			data, err := os.ReadFile(paths[0])
			if err != nil || json.Unmarshal(data, &r) != nil || len(r.Trials) != 2 {
				t.Fatal(string(data), err)
			}
			for i, tr := range r.Trials {
				if tr.Round != i+1 || tr.Case != id || tr.Failure != "" {
					t.Fatal(tr)
				}
				raw, err := os.ReadFile(filepath.Join(filepath.Dir(paths[0]), trialName(i+1, id, "gotla"), "stdout"))
				if err != nil {
					t.Fatal(err)
				}
				switch id {
				case "Counter-Report", "Counter-Combined", "Counter-NoWrap", "Clip-Action", "Clip-Invariant":
					var a rawSafety
					if json.Unmarshal(raw, &a) != nil || !a.matches(id) {
						t.Fatal(string(raw))
					}
					switch id {
					case "Counter-Report":
						for _, bad := range [][]string{{"0", "1"}, {"0", "1", "1", "2"}, {"2", "1", "0"}} {
							a.Values = bad
							if a.matches(id) {
								t.Fatal(bad)
							}
						}
					default:
						original := a
						a.Completed = append(a.Completed, "deadlock")
						if a.matches(id) {
							t.Fatal("fabricated completion")
						}
						a = original
						a.Trace.States = a.Trace.States[:len(a.Trace.States)-1]
						if a.matches(id) {
							t.Fatal("omitted final edge")
						}
						a = original
						a.Trace.Steps[1].Column++
						if a.matches(id) {
							t.Fatal("wrong source position")
						}
					}
				case "implicit-violation":
					if err := replaySwitchText(string(raw)); err != nil {
						t.Fatal(err)
					}
				case "limit", "interrupt", "unsupported":
					var a adapter.NativeResult
					if json.Unmarshal(raw, &a) != nil || !completePending(a, []string{"Nonnegative", "deadlock"}) {
						t.Fatal(string(raw))
					}
				}
			}
		})
	}
}

func TestSafetyEvidence(t *testing.T) {

	c := record.Case{Root: "Counter", Checks: []string{"BelowTwo", "deadlock"}}
	o := record.Observation{Fact: record.Fact{Kind: "invariant", Property: "BelowTwo"}, Trace: record.Witness{States: []record.State{{"n": "0"}, {"n": "2"}}}}
	if replay.Check(c, o) == nil {
		t.Fatal("shortcut")
	}
	for _, v := range []adapter.NativeResult{
		{Pending: []string{"Nonnegative"}},
		{Pending: []string{"Nonnegative", "deadlock"}, Completed: []string{"deadlock"}},
	} {
		if completePending(v, []string{"Nonnegative", "deadlock"}) {
			t.Fatal(v)
		}
	}
	s := "Violation: NeverSet\nState 1: flag = FALSE, pc = \"SetFlag\"\nState 2: flag = TRUE, pc = \"Done\"\n"
	for _, bad := range []string{"NeverSet", strings.Replace(s, "Done", "SetFlag", 1)} {
		if replaySwitchText(bad) == nil {
			t.Fatal(bad)
		}
	}
	if err := replaySwitchText(s); err != nil {
		t.Fatal(err)
	}
}

func replaySwitchText(text string) error {
	c := record.Case{Root: "Switch", Checks: []string{"NeverSet", "deadlock"}}
	o := record.Observation{Fact: record.Fact{Kind: "invariant", Property: "NeverSet"}}
	for _, line := range strings.Split(text, "\n") {
		if !strings.HasPrefix(line, "State ") {
			continue
		}
		prefix := fmt.Sprintf("State %d: ", len(o.Trace.States)+1)
		if !strings.HasPrefix(line, prefix) {
			return fmt.Errorf("bad step %q", line)
		}
		state := record.State{}
		for _, pair := range strings.Split(strings.TrimPrefix(line, prefix), ", ") {
			key, val, ok := strings.Cut(pair, " = ")
			if !ok || state[key] != "" {
				return fmt.Errorf("bad variable %q", pair)
			}
			state[key] = val
		}
		o.Trace.States = append(o.Trace.States, state)
	}
	return replay.Check(c, o)
}

// rawSafety checks evidence lost during normalization, including output
// multiplicity and each source location. The harness also replays the states.
type rawSafety struct {
	Outcome, Kind, Property, File string
	Count, Line, Column           int
	Completed, Pending, Values    []string
	Trace                         struct {
		States []record.State
		Steps  []struct {
			Action, File string
			Line, Column int
		}
	}
}

func (a rawSafety) matches(id string) bool {
	if id == "Counter-Report" {
		return a.Outcome == "pass" && a.Count == 3 && slices.Equal(a.Values, []string{"0", "1", "2"})
	}
	file, key, kind, name, line, col := "Counter.tla", "n", "action", "NoWrap", 8, 13
	path := []string{"0", "1", "2", "0"}
	pending := []string{"deadlock"}
	switch id {
	case "Counter-Combined":
		pending = []string{"Bounded", "deadlock"}
	case "Counter-NoWrap":
	case "Clip-Action", "Clip-Invariant":
		file, key, name, line, col = "Clip.tla", "x", "Stay", 7, 11
		path = path[:2]
		if id == "Clip-Invariant" {
			kind, name, line, col = "invariant", "Small", 6, 12
		}
	default:
		return false
	}
	if a.Outcome != "violation" || a.Kind != kind || a.Property != name || a.File != file || a.Line != line || a.Column != col || !slices.Equal(a.Completed, []string{name}) || !slices.Equal(a.Pending, pending) {
		return false
	}
	if len(a.Trace.Steps) != len(path) || len(a.Trace.States) != len(path) {
		return false
	}
	for i, val := range path {
		x := a.Trace.Steps[i]
		action, l, c := "Next", 5, 12
		if i == 0 {
			action, l, c = "Init", 4, 11
		}
		if a.Trace.States[i][key] != val || x.Action != action || x.Line != l || x.Column != c || x.File != file {
			return false
		}
	}
	return true
}
