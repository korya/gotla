package compatibility

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/korya/gotla/internal/conformance/record"
)

const (
	ReferenceGap = "reference-gap"
	CandidateGap = "candidate-gap"
	Discrepancy  = "discrepancy"
	Agreement    = "unverified"
	Verified     = "verified"
)

type Verdict struct {
	Kind, Property, Count, Gap string
}

var (
	countLine    = regexp.MustCompile("(?m)^[0-9,]+ states generated, ([0-9,]+) distinct states found, 0 states left on queue\\.$")
	failureLine  = regexp.MustCompile("(?m)^Error: (.+)$")
	namedFailure = regexp.MustCompile("^(Invariant|Property|Action property) (.+) is violated(\\.| by the initial state:)$")
	missing      = regexp.MustCompile("Cannot find source file for module (\\w+)")
)

func failure(raw record.Capture) string {
	switch raw.Failure {
	case "":
		return ""
	case "context deadline exceeded":
		return "timeout"
	case "external executable dependency":
		return raw.Failure
	default:
		return "process failure"
	}
}

// Reference deliberately has no candidate or manifest expectation input.
func Reference(raw record.Capture) Verdict {
	if gap := failure(raw); gap != "" {
		return Verdict{Gap: gap}
	}
	text := strings.ReplaceAll(raw.Stdout+"\n"+raw.Stderr, "\r\n", "\n")
	if m := missing.FindStringSubmatch(text); m != nil {
		return Verdict{Gap: "missing " + m[1]}
	}
	errors := failureLine.FindAllStringSubmatch(text, -1)
	success := strings.Contains(text, "Model checking completed. No error has been found.")
	unknown := Verdict{Gap: fmt.Sprintf("TLC exit %d", raw.Exit)}
	if !strings.Contains(text, "\nFinished in ") {
		return unknown
	}
	if raw.Exit == 0 {
		counts := countLine.FindAllStringSubmatch(text, -1)
		if len(errors) != 0 || !success || len(counts) != 1 {
			return unknown
		}
		for _, mark := range []string{"unsupported", "not supported", "skipping", "skipped", "ignored property", "not checked"} {
			if strings.Contains(strings.ToLower(text), mark) {
				return Verdict{Gap: "uncertain coverage"}
			}
		}
		n, err := strconv.Atoi(strings.ReplaceAll(counts[0][1], ",", ""))
		if err != nil {
			return unknown
		}
		return Verdict{Kind: "pass", Count: strconv.Itoa(n)}
	}
	if success || len(errors) == 0 {
		return unknown
	}
	for _, e := range errors[1:] {
		if e[1] != "The behavior up to this point is:" && e[1] != "The following behavior constitutes a counter-example:" {
			return unknown
		}
	}
	msg := errors[0][1]
	if raw.Exit == 11 && msg == "Deadlock reached." {
		return Verdict{Kind: "deadlock", Property: "deadlock"}
	}
	if raw.Exit == 13 && msg == "Temporal properties were violated." {
		return Verdict{Kind: "temporal"}
	}
	if m := namedFailure.FindStringSubmatch(msg); m != nil {
		kind := map[string]string{"Invariant": "invariant", "Property": "initial", "Action property": "action"}[m[1]]
		if kind == "invariant" && raw.Exit == 12 || kind != "invariant" && raw.Exit == 13 {
			return Verdict{Kind: kind, Property: m[2]}
		}
	}
	return unknown
}

type Output struct {
	Version, Line, Column                         int
	Outcome, Kind, Property, File, Cause, Message string
	Pending, Completed, Values                    []string
	Exhaustive                                    bool
	Count                                         *int
	Trace                                         *struct {
		Loop   *int
		States []record.State
		Steps  []struct {
			Action, File string
			Line, Column int
		}
	}
}

func decode(raw record.Capture) (Output, bool) {
	var o Output
	ok := raw.Failure == "" && json.Unmarshal([]byte(raw.Stdout), &o) == nil && o.Version == 1 && o.Completed != nil && o.Pending != nil
	return o, ok
}

func Validated(raw record.Capture, root string) bool {
	o, ok := decode(raw)
	return ok && raw.Exit == 0 && o.Outcome == "validated" && o.File == root && len(o.Completed)+len(o.Pending) == 0
}

func (o Output) partition(checks []string) bool {
	names := append(slices.Clone(o.Completed), o.Pending...)
	slices.Sort(names)
	if slices.Contains(names, "") || len(slices.Compact(names)) != len(names) {
		return false
	}
	if checks == nil {
		return true
	}
	want := slices.Clone(checks)
	slices.Sort(want)
	return slices.Equal(names, want)
}

func (o Output) traceValid() bool {
	w := o.Trace
	if w == nil || w.Loop == nil || len(w.States) == 0 || len(w.Steps) != len(w.States) {
		return false
	}
	if o.Kind == "temporal" {
		if *w.Loop < 1 || *w.Loop > len(w.States) {
			return false
		}
	} else if *w.Loop != 0 {
		return false
	}
	for i, step := range w.Steps {
		if step.Action == "" || step.File == "" || step.Line < 1 || step.Column < 1 || w.States[i] == nil {
			return false
		}
	}
	return true
}

func Candidate(raw record.Capture, checks []string) (Verdict, Output) {
	if gap := failure(raw); gap != "" {
		return Verdict{Gap: gap}, Output{}
	}
	o, ok := decode(raw)
	invalid := Verdict{Gap: "invalid evidence"}
	if !ok || strings.TrimSpace(raw.Stderr) != "" {
		return invalid, o
	}
	switch o.Outcome {
	case "input-error", "incomplete":
		if o.Outcome == "input-error" && raw.Exit != 3 || o.Outcome == "incomplete" && raw.Exit != 2 || o.Kind == "" {
			return invalid, o
		}
		return Verdict{Gap: o.Kind}, o
	case "pass":
		if raw.Exit != 0 || !o.Exhaustive || o.Count == nil || *o.Count < 0 || len(o.Pending) != 0 || o.Trace != nil || o.Property != "" || o.Kind != "" || !o.partition(checks) {
			return invalid, o
		}
		return Verdict{Kind: "pass", Count: strconv.Itoa(*o.Count)}, o
	case "violation":
		if raw.Exit != 1 || o.Exhaustive || !slices.Contains([]string{"initial", "action", "invariant", "deadlock", "temporal"}, o.Kind) || !slices.Contains(o.Completed, o.Property) || !o.partition(checks) || !o.traceValid() {
			return invalid, o
		}
		return Verdict{Kind: o.Kind, Property: o.Property}, o
	}
	return invalid, o
}

type Trial struct {
	TLC, Gotla                 Verdict
	SANY, Validated            bool
	Blocker                    string
	Completed, Pending, Values []string
	// Review is empty without a reviewed model-specific proof of coverage.
	Review string
}
type Result struct{ Class, Reason string }

func Compare(a, b Trial) Result {
	if a.TLC.Gap != "" {
		return Result{ReferenceGap, a.TLC.Gap}
	}
	if b.TLC.Gap != "" {
		return Result{ReferenceGap, b.TLC.Gap}
	}
	if a.TLC != b.TLC || a.TLC.Kind == "" || a.TLC.Kind == "pass" && a.TLC.Count == "" {
		return Result{ReferenceGap, "reference disagreement"}
	}
	if a.Gotla != b.Gotla || a.Validated != b.Validated || a.Blocker != b.Blocker ||
		!slices.Equal(a.Completed, b.Completed) || !slices.Equal(a.Pending, b.Pending) || !slices.Equal(a.Values, b.Values) {
		return Result{Discrepancy, "candidate disagreement"}
	}
	if a.Gotla.Gap == "invalid evidence" {
		return Result{Discrepancy, a.Gotla.Gap}
	}
	if a.Gotla.Gap != "" {
		if a.Blocker != "" {
			return Result{CandidateGap, a.Blocker}
		}
		return Result{CandidateGap, a.Gotla.Gap}
	}
	if a.Gotla.Kind != a.TLC.Kind {
		return Result{Discrepancy, "verdict"}
	}
	if a.Gotla.Count != a.TLC.Count {
		return Result{Discrepancy, "state count"}
	}
	if a.Gotla.Property != a.TLC.Property || a.TLC.Kind != "pass" && a.TLC.Property == "" {
		return Result{Discrepancy, "property mapping needs review"}
	}
	if !a.SANY || !b.SANY || !a.Validated {
		return Result{CandidateGap, "load"}
	}
	for _, v := range []Trial{a, b} {
		switch v.Review {
		case "verified":
		case "":
			return Result{Agreement, "missing independent review"}
		default:
			return Result{Discrepancy, v.Review}
		}
	}
	return Result{Verified, ""}
}
