package compare

import (
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/korya/gotla/internal/conformance/record"
)

func synthetic() (record.Run, map[string]string) {
	r := record.Run{Mode: "measure", Suite: "full", Host: "Mac", Expected: map[string]record.Expectation{}, Tools: map[string]record.Tool{}}
	pins := map[string]string{}
	for i := range 4 {
		name := fmt.Sprintf("model%d", i)
		c := record.Case{ID: name, Root: name, Config: name + ".cfg", Workload: true, Checks: []string{"Bounded"}, Files: map[string]record.File{name + ".cfg": {SHA256: record.Digest([]byte(name))}}}
		pins[name] = c.Identity()
		r.Cases = append(r.Cases, c)
		fact := record.Fact{Kind: "pass", Count: 3}
		r.Expected[name] = record.Expectation{Fact: fact}
		for _, tool := range []string{"gotla", "manyan"} {
			r.Tools[tool] = record.Tool{Name: tool, Path: tool, Version: "1", SHA256: record.Digest([]byte(tool))}
			wall, peak := int64(100), int64(100)
			if tool == "gotla" {
				wall, peak = 125, 250
			}
			obs := record.Observation{Fact: fact, Completed: c.Checks}
			if tool == "manyan" {
				obs.Completed = nil
				obs.Aggregate = c.Checks
			}
			for round := 1; round <= 5; round++ {
				r.Trials = append(r.Trials, record.Trial{CaseID: name, Identity: pins[name], Tool: tool, Round: round,
					Command: record.Invocation{Workers: 1, Path: tool}, Capture: record.Capture{WallNS: wall, PeakBytes: peak},
					Observation: obs})
			}
		}
	}
	return r, pins
}

func TestRelease(t *testing.T) {
	r, pins := synthetic()
	if err := Release(r, pins); err != nil {
		t.Fatal(err)
	}
	t.Run("peak memory limits", func(t *testing.T) {
		for _, tc := range []struct {
			actual, base int64
			want         bool
		}{
			{1, 1, true},
			{201, 100, true},
			{250, 100, true},
			{251, 100, false},
			{252, 101, true},
			{253, 101, false},
			{0, 1, false},
			{1, 0, false},
			{-1, 1, false},
			{1, -1, false},
			{math.MaxInt64, math.MaxInt64 / 5 * 2, false},
			{math.MaxInt64, math.MaxInt64/5*2 + 1, true},
			{math.MaxInt64, math.MaxInt64, true},
			{1, math.MaxInt64, true},
		} {
			if got := withinMemory(tc.actual, tc.base); got != tc.want {
				t.Errorf("withinMemory(%d, %d) = %t, want %t", tc.actual, tc.base, got, tc.want)
			}
		}
	})
	t.Run("wall time limits", func(t *testing.T) {
		const second = int64(time.Second)
		for _, tc := range []struct{ base, limit int64 }{
			{3, 3},
			{103, 128},
			{8 * second, 10 * second},
			{60 * second, 62 * second},
		} {
			if !withinWallTime(tc.limit, tc.base) || withinWallTime(tc.limit+1, tc.base) {
				t.Errorf("expected inclusive limit %d ns for %d ns", tc.limit, tc.base)
			}
		}
		if withinWallTime(0, 1) || withinWallTime(1, 0) || !withinWallTime(1, math.MaxInt64) ||
			!withinWallTime(math.MaxInt64, math.MaxInt64-2*second) {
			t.Error("invalid wall time comparison at range boundaries")
		}
	})
	r.Trials[0].Capture.WallNS = 999
	r.Trials[1].Capture.PeakBytes = 999
	if err := Release(r, pins); err != nil {
		t.Fatal("outlier changed median", err)
	}
	for name, edit := range map[string]func(*record.Run){
		"different args": func(r *record.Run) { r.Trials[1].Command.Args = []string{"other"} },
		"wrong count":    func(r *record.Run) { r.Trials[1].Observation.Count++ },
		"bad exit":       func(r *record.Run) { r.Trials[0].Capture.Exit = 1 },
		"swapped build": func(r *record.Run) {
			for i := range 5 {
				r.Trials[i].Command.Path = "other"
			}
		},
		"empty":      func(r *record.Run) { r.Cases = nil },
		"public":     func(r *record.Run) { r.Suite = "public" },
		"duplicate":  func(r *record.Run) { r.Cases[0] = r.Cases[1] },
		"substitute": func(r *record.Run) { r.Cases[0].Root = "other" },
		"time": func(r *record.Run) {
			for i := range 3 {
				r.Trials[i].Capture.WallNS++
			}
		},
		"memory": func(r *record.Run) {
			for i := range 3 {
				r.Trials[i].Capture.PeakBytes++
			}
		},
		"missing":        func(r *record.Run) { r.Trials = r.Trials[:39] },
		"repeat":         func(r *record.Run) { r.Trials[1].Round = 1 },
		"tool":           func(r *record.Run) { delete(r.Tools, "manyan") },
		"version":        func(r *record.Run) { r.Trials[3].Command.Path = "other" },
		"workers":        func(r *record.Run) { r.Trials[1].Command.Workers = 2 },
		"pending":        func(r *record.Run) { r.Trials[0].Observation.Pending = []string{"Bounded"} },
		"mismatch":       func(r *record.Run) { r.Trials[0].Observation.Kind = "error" },
		"missing metric": func(r *record.Run) { r.Trials[3].Capture.PeakBytes = 0 },
		"missing check":  func(r *record.Run) { r.Trials[0].Observation.Completed = nil },
		"gap":            func(r *record.Run) { r.Trials[3].Gap = "unverified" },
	} {
		t.Run(name, func(t *testing.T) {
			r, pins := synthetic()
			edit(&r)
			if Release(r, pins) == nil {
				t.Fatal("invalid comparison passed")
			}
		})
	}
}

func TestMatch(t *testing.T) {
	c := record.Case{Checks: []string{"Report"}}
	e := record.Expectation{Fact: record.Fact{Kind: "pass", Count: 3, Values: []string{"0", "1", "2"}}}
	o := record.Observation{Fact: e.Fact, Aggregate: c.Checks}
	if err := Match(c, e, "tlc", o); err != nil {
		t.Fatal(err)
	}
	if Match(c, e, "gotla", o) == nil {
		t.Fatal("native checker passed with aggregate evidence")
	}
	e.Differences = map[string]record.Fact{"everystate": {Kind: "invariant", Property: "Report"}, "gotla": {Kind: "invariant", Property: "Report"}}
	alt := record.Observation{Fact: e.Differences["everystate"]}
	if Match(c, e, "everystate", alt) == nil {
		t.Fatal("missing witness")
	}
	alt.Trace.States = []record.State{{"n": "0"}}
	if Match(c, e, "everystate", alt) != nil || Match(c, e, "gotla", alt) == nil {
		t.Fatal("reviewed exception leaked to the candidate")
	}
	o.Values = nil
	if Match(c, e, "tlc", o) == nil {
		t.Fatal("missed printed values")
	}
	o.Fact = e.Fact
	o.Count++
	if Match(c, e, "tlc", o) == nil {
		t.Fatal("missed state count")
	}
}

func BenchmarkRelease(b *testing.B) {
	r, pins := synthetic()
	for b.Loop() {
		if err := Release(r, pins); err != nil {
			b.Fatal(err)
		}
	}
}

func TestDecisions(t *testing.T) {
	r, pins := synthetic()
	for i, trial := range r.Trials {
		if trial.Tool == "gotla" {
			r.Trials[i].Capture.WallNS++
			r.Trials[i].Capture.PeakBytes++
		}
	}
	d, err := Decide(r, pins)
	if err == nil || len(d) != 4 {
		t.Fatal(d, err)
	}
	for _, result := range d {
		if result.WallOK || result.MemoryOK || result.Gap != "" {
			t.Fatal(result)
		}
	}
	r, pins = synthetic()
	id := r.Cases[0].ID
	e := r.Expected[id]
	diff := e.Fact
	diff.Count++
	e.Differences = map[string]record.Fact{"manyan": diff}
	r.Expected[id] = e
	for i, trial := range r.Trials {
		if trial.CaseID == id && trial.Tool == "manyan" {
			r.Trials[i].Observation.Fact = diff
			if err := Match(r.Cases[0], e, "manyan", r.Trials[i].Observation); err != nil {
				t.Fatal(err)
			}
		}
	}
	d, err = Decide(r, pins)
	if err == nil || len(d) != 4 || d[0].Gap == "" || !d[3].WallOK || !d[3].MemoryOK {
		t.Fatal(d, err)
	}
}
