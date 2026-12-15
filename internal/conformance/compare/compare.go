// Package compare evaluates previously captured observations. It neither
// invokes a checker nor depends on the format of its logs.
package compare

import (
	"fmt"
	"slices"
	"time"

	"github.com/korya/gotla/internal/conformance/record"
)

func covered(c record.Case, tool string, o record.Observation) bool {
	if len(o.Pending) > 0 {
		return false
	}
	if tool == "gotla" || o.Kind != "pass" {
		got, want := slices.Clone(o.Completed), slices.Clone(c.Checks)
		slices.Sort(got)
		slices.Sort(want)
		return len(o.Aggregate) == 0 && slices.Equal(got, want)
	}
	return len(o.Completed) == 0 && slices.Equal(o.Aggregate, c.Checks)
}

func Match(c record.Case, e record.Expectation, tool string, o record.Observation) error {
	want := e.Fact
	if special, ok := e.Differences[tool]; ok && (tool == "everystate" || tool == "manyan") {
		want = special
	}
	if want.Kind == "" || o.Kind != want.Kind || o.Property != want.Property || o.Count != want.Count || !slices.Equal(o.Values, want.Values) {
		return fmt.Errorf("expected %+v, observed %+v", want, o.Fact)
	}
	if o.Kind == "pass" && !covered(c, tool, o) {
		return fmt.Errorf("incomplete coverage")
	}
	if o.Violation() && len(o.Trace.States) == 0 {
		return fmt.Errorf("missing witness")
	}
	return nil
}

type Metrics struct{ WallNS, PeakBytes int64 }
type Series struct {
	CaseID, Tool string
	Valid        int
	Median       Metrics
	Gap          string `json:",omitempty"`
}

func Summarize(r record.Run, c record.Case, tool string) Series {
	s := Series{CaseID: c.ID, Tool: tool}
	toolPin := r.Tools[tool]
	if toolPin.SHA256 == "" || toolPin.Version == "" || r.Host == "" {
		s.Gap = "missing build or host"
		return s
	}
	var elapsed, peak []int64
	var seen [5]bool
	var first record.Invocation
	for _, t := range r.Trials {
		if t.CaseID != c.ID || t.Tool != tool {
			continue
		}
		reason := t.Gap
		switch {
		case reason != "":
		case t.Round < 1 || t.Round > 5 || seen[t.Round-1]:
			reason = "duplicate or out-of-range round"
		case t.Identity != c.Identity() || t.Command.Workers != 1:
			reason = "different inputs or worker count"
		case t.Command.Path == "" || (tool != "tlc" && t.Command.Path != toolPin.Path):
			reason = "unexpected executable"
		case t.Observation.Kind == "pass" && t.Capture.Exit != 0:
			reason = "unsuccessful process exit"
		case len(elapsed) > 0 && (first.Path != t.Command.Path || !slices.Equal(first.Args, t.Command.Args)):
			reason = "mixed builds or arguments"
		case t.Capture.Failure != "" || t.Capture.WallNS <= 0 || t.Capture.PeakBytes <= 0:
			reason = "failed capture or missing measurement"
		case t.Observation.Kind != r.Expected[c.ID].Kind || t.Observation.Property != r.Expected[c.ID].Property:
			reason = "verdict differs from reference"
		case !covered(c, tool, t.Observation):
			reason = "pending checks"
		default:
			if err := Match(c, r.Expected[c.ID], tool, t.Observation); err != nil {
				reason = err.Error()
			}
		}
		if reason != "" {
			if s.Gap == "" {
				s.Gap = fmt.Sprintf("round %d: %s", t.Round, reason)
			}
			continue
		}
		first = t.Command
		seen[t.Round-1] = true
		elapsed = append(elapsed, t.Capture.WallNS)
		peak = append(peak, t.Capture.PeakBytes)
	}
	s.Valid = len(elapsed)
	if s.Gap != "" {
		return s
	}
	if s.Valid != 5 {
		s.Gap = "missing trials"
		return s
	}
	slices.Sort(elapsed)
	slices.Sort(peak)
	s.Median = Metrics{elapsed[2], peak[2]}
	return s
}

// Subtract positive medians to avoid overflow. Integer division gives the
// largest whole nanosecond or byte allowance within the percentage limit.
func withinWallTime(actualNS, baseNS int64) bool {
	return actualNS > 0 && baseNS > 0 && actualNS-baseNS <= min(baseNS/4, int64(2*time.Second))
}

func withinMemory(actual, base int64) bool {
	return actual > 0 && base > 0 && actual-base <= base/10
}

// Release checks both medians against Manyan for every workload identity
// frozen before measurement.
func Release(r record.Run, pins map[string]string) error {
	if len(pins) != 4 || len(r.Cases) != 4 || r.Mode != "measure" || r.Suite != "full" {
		return fmt.Errorf("need four pinned workloads")
	}
	used := map[string]bool{}
	for _, c := range r.Cases {
		key := c.Identity()
		if !c.Workload || pins[c.ID] != key || used[key] {
			return fmt.Errorf("invalid workload %s", c.ID)
		}
		used[key] = true
		got, ref := Summarize(r, c, "gotla"), Summarize(r, c, "manyan")
		if got.Gap != "" || ref.Gap != "" {
			return fmt.Errorf("%s: missing comparison (%s, %s)", c.ID, got.Gap, ref.Gap)
		}
		if !withinWallTime(got.Median.WallNS, ref.Median.WallNS) {
			return fmt.Errorf("%s: wall time exceeds Manyan by more than 25%% or 2 s", c.ID)
		}
		if !withinMemory(got.Median.PeakBytes, ref.Median.PeakBytes) {
			return fmt.Errorf("%s: memory exceeds 110%%", c.ID)
		}
	}
	return nil
}
