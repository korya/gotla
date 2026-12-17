package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	compat "github.com/korya/gotla/internal/conformance/compatibility"
	"github.com/korya/gotla/internal/conformance/record"
	"github.com/korya/gotla/internal/conformance/runner"
)

func TestSurveyContract(t *testing.T) {
	t.Chdir("../..")
	p := compat.Pair{Module: "specifications/m/M.tla", Config: "specifications/m/other.cfg"}
	tree := map[string][]byte{p.Module: []byte("M"), p.Config: nil, "specifications/m/nested/L.tla": nil}
	inv := compat.Inventory{Pairs: []compat.Pair{p}}
	tool := record.Tool{Name: "gotla", Path: "/bin/echo", SHA256: record.Digest(nil)}
	s := survey{Side: "candidate", Profile: "test", Revision: "1234567890123456789012345678901234567890", Inventory: inv, Trials: schedule(inv, "candidate"), Platform: "darwin/arm64", Tools: map[string]record.Tool{"gotla": tool}}
	dir := t.TempDir()
	for i := range s.Trials {
		surveyRequire(t, s.collect(t.Context(), dir, i, p, tree, runner.Run, nil))
		if s.Trials[i].Raw.Exit != 0 || s.Trials[i].Raw.Stdout == "" {
			t.Fatal("no output")
		}
	}
	surveyRequire(t, write(filepath.Join(dir, surveyFile), s))
	surveyRequire(t, seal(dir, surveyFile, record.Digest([]byte("test")), s.streams()))
	hash, err := fileDigest(filepath.Join(dir, "receipt.json"))
	surveyRequire(t, err)
	pin := runPin{dir, hash}
	load := func() error { _, err := loadSurvey(pin, "candidate", "test", ""); return err }
	surveyRequire(t, load())
	if _, err := loadSurvey(pin, "candidate", "test", "changed review"); err == nil {
		t.Fatal("stale review")
	}
	oversized := filepath.Join(t.TempDir(), "capture")
	surveyRequire(t, os.WriteFile(oversized, nil, 0600))
	surveyRequire(t, os.Truncate(oversized, runner.MaxLog+1))
	if _, err := readLog(oversized); err == nil {
		t.Fatal("oversized capture")
	}
	if _, err := loadSurvey(pin, "candidate", "retry", ""); err == nil {
		t.Fatal("mixed profiles")
	}
	log := filepath.Join(dir, s.Trials[0].Name, "stdout")
	surveyRequire(t, os.WriteFile(log, []byte(s.Trials[1].Raw.Stdout), 0600))
	if load() == nil {
		t.Fatal("log swap")
	}
	surveyRequire(t, os.Remove(log))
	if load() == nil {
		t.Fatal("missing capture")
	}
	s.Trials[0], s.Trials[1] = s.Trials[1], s.Trials[0]
	surveyRequire(t, write(filepath.Join(dir, surveyFile), s))
	if load() == nil {
		t.Fatal("reordered")
	}
	for _, side := range []string{"reference", "candidate"} {
		s.Side = side
		s.Tools["tlc"] = record.Tool{Name: "tlc"}
		s.Trials = schedule(inv, side)
		for _, name := range []string{"scratch", "nested/L.tla"} {
			start := func(_ context.Context, _ record.Invocation, cwd, _ string, _ []string) record.Capture {
				surveyRequire(t, os.WriteFile(filepath.Join(cwd, name), []byte("extra"), 0600))
				return record.Capture{Exit: -1, Failure: "context deadline exceeded"}
			}
			err := s.collect(t.Context(), t.TempDir(), 0, p, tree, start, nil)
			if (err == nil) != (side == "reference" && name == "scratch") || s.Trials[0].Raw.Failure == "" {
				t.Fatal(side, name, err)
			}
		}
	}
	if ratio(0, 0) != "unavailable" {
		t.Fatal("empty population")
	}
}

func TestSurveyReviews(t *testing.T) {
	t.Chdir("../..")
	cat, _, err := surveyInputs()
	surveyRequire(t, err)
	r := surveyReviews(t)
	if len(cat.Submodules) != 4 || len(cat.Libraries) != 6 {
		t.Fatal("missing pins")
	}
	p := compat.Pair{Module: "specifications/SpecificationRefinement/bad.tla", Config: "specifications/SpecificationRefinement/bad.cfg"}
	v := compat.Verdict{Kind: "action", Property: "line 28, col 17 to line 28, col 29 of module abstract"}
	if mapReferenceProperty(cat, p, v).Property != "Refinement" {
		t.Fatal("missing mapping")
	}
	delete(cat.Files, p.Module)
	if mapReferenceProperty(cat, p, v) != v {
		t.Fatal("mapped stale module")
	}
	const clock = "specifications/SpecifyingSystems/RealTime/"
	p = compat.Pair{Module: clock + "MCRealTimeHourClock.tla", Config: clock + "MCRealTimeHourClock.cfg"}
	v = compat.Verdict{Kind: "temporal"}
	if mapReferenceProperty(cat, p, v).Property != "ErrorTemporal" {
		t.Fatal("missing clock mapping")
	}
	for _, other := range []compat.Verdict{{Kind: "temporal", Property: "Other"}, {Kind: "action"}, {Gap: "timeout"}} {
		if mapReferenceProperty(cat, p, other) != other {
			t.Fatal("overwrote TLC evidence", other)
		}
	}
	for _, path := range []string{p.Module, p.Config, clock + "HourClock.tla"} {
		digest := cat.Files[path]
		delete(cat.Files, path)
		if mapReferenceProperty(cat, p, v) != v {
			t.Fatal("mapped changed input", path)
		}
		cat.Files[path] = digest
	}
	keys := []string{
		"DieHard/DieHard.tla|DieHard/DieHard.cfg",
		"DieHard/MCDieHarder.tla|DieHard/MCDieHarder.cfg",
		"PaxosHowToWinATuringAward/MCPaxos.tla|PaxosHowToWinATuringAward/MCPaxosTiny.cfg",
		"SpecificationRefinement/bad.tla|SpecificationRefinement/bad.cfg",
		"SpecifyingSystems/RealTime/MCRealTimeHourClock.tla|SpecifyingSystems/RealTime/MCRealTimeHourClock.cfg",
		"ewd840/EWD840.tla|ewd840/EWD840.cfg",
	}
	if len(r) != len(keys) {
		t.Fatal("different review set")
	}
	for _, key := range keys {
		x, y, _ := strings.Cut(key, "|")
		if r["specifications/"+x+"|specifications/"+y].Case.ID == "" {
			t.Fatal(key)
		}
	}
}

func TestSurveyEvidence(t *testing.T) {
	t.Chdir("../..")
	cat, _, err := surveyInputs()
	surveyRequire(t, err)
	r := surveyReviews(t)
	const base = "specifications/SpecifyingSystems/RealTime/MCRealTimeHourClock"
	p := compat.Pair{Module: base + ".tla", Config: base + ".cfg"}
	spec := r[p.Key()].Spec
	for _, edit := range []func(*reviewSpec){
		func(v *reviewSpec) { v.Pending = nil },
		func(v *reviewSpec) { v.Completed = []string{"ErrorTemporal", "ErrorTemporal"} },
		func(v *reviewSpec) { v.Modules = []string{v.Root, "Missing"} },
		func(v *reviewSpec) { v.Rule = "unknown" },
		func(v *reviewSpec) { v.Temporal = nil },
	} {
		v := spec
		edit(&v)
		if _, _, err := v.resolve(cat); err == nil {
			t.Fatal("malformed review")
		}
	}
	tool := record.Tool{Name: "tlc", Path: "/tlc.jar"}
	ref := survey{Side: "reference", Tools: map[string]record.Tool{"tlc": tool, "java": {Name: "java", Path: "/java"}}}
	const work = "/tmp/survey/103-1-tlc/work-123"
	b := observation{Name: "103-1-tlc", Round: 1, Stage: "tlc"}
	b.Command, b.Env, err = ref.invocation(p, b.Stage, work)
	surveyRequire(t, err)
	const prefix = "Parsing file /private" + work + "/"
	b.Raw.Stdout = prefix + "tree/" + p.Module + "\n" + prefix + "tree/specifications/SpecifyingSystems/RealTime/HourClock.tla\n" + prefix + "Naturals.tla\n"
	var f findings
	f.invocation(ref, p, b, spec)
	if len(f.problems)+len(f.missing) != 0 {
		t.Fatal(f)
	}
	b.Command.Args = append(b.Command.Args, "-deadlock")
	f.invocation(ref, p, b, spec)
	b.Command.Args = b.Command.Args[:len(b.Command.Args)-1]
	b.Raw.Stdout = strings.Replace(b.Raw.Stdout, "Naturals", "Other", 1)
	f.invocation(ref, p, b, spec)
	if len(f.problems) != 2 {
		t.Fatal(f)
	}

	const text = `Starting... (time)
Computing initial states...
Finished computing initial states: 72
Checking temporal properties for the complete state space
Error: Temporal properties were violated.
Error: The following behavior constitutes a counter-example:
State 1: <Initial predicate>
/\ now = 1
/\ hr = 2
/\ t = 0

State 2: <BigNext line 23, col 12 to line 27, col 43 of module MCRealTimeHourClock>
/\ now = 4
/\ hr = 2
/\ t = 3

State 3: Stuttering
Finished checking temporal properties in 00s
696 states generated, 216 distinct states found, 0 states left on queue.
Finished in 00s`
	b.Raw = record.Capture{Exit: 13, Stdout: text}
	result := mapReferenceProperty(cat, p, compat.Reference(b.Raw))
	f = findings{}
	f.reference(spec, b, result)
	if len(f.problems)+len(f.missing) != 0 {
		t.Fatal(f)
	}
	b.Raw.Stdout = strings.Replace(text, "Finished checking temporal properties in 00s\n", "", 1)
	f.reference(spec, b, result)
	if len(f.missing) != 1 {
		t.Fatal(f)
	}
	b.Raw.Stdout = strings.Replace(text, "t = 3", "t = 2", 1)
	f.reference(spec, b, result)
	if len(f.problems) != 1 {
		t.Fatal(f)
	}
	first := compat.Trial{TLC: result, Gotla: compat.Verdict{Gap: "timeout"}}
	second := first
	second.Review = f.problems[0]
	for _, r := range []compat.Result{compat.Compare(first, second), compat.Compare(second, first)} {
		if r.Class != compat.Discrepancy || !strings.Contains(r.Reason, "state 2") {
			t.Fatal(r)
		}
	}

	const native = `{"version":1,"outcome":"violation","kind":"temporal","property":"ErrorTemporal","file":"MCRealTimeHourClock.tla","line":43,"column":18,"pending":[],"completed":["ErrorTemporal","deadlock"],"trace":{"loop":2,"states":[{"hr":"2","now":"1","t":"0"},{"hr":"2","now":"4","t":"3"}],"steps":[{"action":"BigInit","file":"MCRealTimeHourClock.tla","line":29,"column":12},{"action":"BigNext","file":"MCRealTimeHourClock.tla","line":23,"column":12}]}}`
	for i, body := range []string{native, strings.Replace(native, `"line":43`, `"line":42`, 1), strings.Replace(native, `"line":23`, `"line":29`, 1), strings.Replace(native, `"pending":[],"completed":["ErrorTemporal","deadlock"]`, `"pending":["deadlock"],"completed":["ErrorTemporal"]`, 1), strings.Replace(native, `"loop":2`, `"loop":1`, 1)} {
		verdict, out := compat.Candidate(record.Capture{Exit: 1, Stdout: body}, spec.Checks)
		if verdict != result {
			t.Fatal(verdict)
		}
		f = findings{}
		f.candidate(spec, observation{Stage: "check", Round: 1}, out, nil)
		if (len(f.problems) == 0) != (i == 0) {
			t.Fatal(i, f)
		}
	}
}
