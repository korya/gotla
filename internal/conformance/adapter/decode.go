package adapter

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/korya/gotla/internal/conformance/record"
)

// These three versions use TLC's text protocol. Keep tool-specific differences
// here rather than matching verdicts by process exit status alone.
var (
	summary    = regexp.MustCompile(`(?m)^[0-9,]+ states generated, ([0-9,]+) distinct states found, 0 states left on queue\.$`)
	diagnostic = regexp.MustCompile(`(?m)^Error: (.+)$`)
	named      = regexp.MustCompile(`^(Invariant|Property|Action property) (.+) is violated(\.| by the initial state:)$`)
	temporal   = regexp.MustCompile(`^Temporal property (\w+) was violated\.$`)
	number     = regexp.MustCompile(`(?m)^-?[0-9]+$`)
	header     = regexp.MustCompile(`^State ([0-9]+): (.+)$`)
	back       = regexp.MustCompile(`^Back to state ([0-9]+):`)
	assignment = regexp.MustCompile(`^(?:/\\ )?(\w+) = (.+)$`)
)

func Decode(c record.Case, tool string, raw record.Capture) (record.Observation, error) {
	var o record.Observation
	if raw.Failure != "" {
		return o, errors.New(raw.Failure)
	}
	text := strings.ReplaceAll(raw.Stdout+"\n"+raw.Stderr, "\r\n", "\n")
	if !slices.Contains([]string{"manyan", "everystate", "tlc", "gotla"}, tool) {
		return o, fmt.Errorf("unknown tool %s", tool)
	}
	configured, err := ConfiguredChecks(c)
	if err != nil {
		return o, err
	}
	if tool == "gotla" {
		return Native(c, raw)
	}
	first := diagnostic.FindStringSubmatch(text)
	if raw.Exit == 0 {
		matches := summary.FindAllStringSubmatch(text, -1)
		if first != nil || len(matches) != 1 || !strings.Contains(text, "Model checking completed. No error has been found.") {
			return o, errors.New("missing or contradictory completion evidence")
		}
		// A successful exhaustive run of the pinned configuration covers all
		// requested checks. Reject explicit indications that a check was skipped.
		lower := strings.ToLower(text)
		for _, marker := range []string{"unsupported", "not supported", "skipping", "skipped", "ignored property", "not checked"} {
			if strings.Contains(lower, marker) {
				return o, fmt.Errorf("uncertain coverage: %s", marker)
			}
		}
		// Only TLC and everystate emit this additional phase marker.
		if tool != "manyan" && (c.Root == "Progress" || c.Root == "Mixed" || c.Root == "EWD840") && !strings.Contains(text, "Finished checking temporal properties") {
			return o, errors.New("missing temporal completion evidence")
		}
		n, err := strconv.Atoi(strings.ReplaceAll(matches[0][1], ",", ""))
		if err != nil {
			return o, err
		}
		o.Kind = "pass"
		o.Count = n
		o.Aggregate = configured
		if slices.Contains(c.Checks, "Report") {
			values := number.FindAllString(text, -1)
			slices.Sort(values)
			o.Values = slices.Compact(values)
		}
		return o, nil
	}
	if first == nil {
		return o, fmt.Errorf("exit %d without a diagnostic", raw.Exit)
	}
	msg := first[1]
	o.Pending = slices.Clone(configured)
	switch {
	case raw.Exit == 150 && c.Root == "Syntax" && strings.Contains(msg, "Parsing or semantic analysis failed") && strings.Contains(text, "Syntax.tla") && (strings.Contains(text, "line 3, col 13") || strings.Contains(text, "line 3, column 13")):
		o.Kind, o.Property = "syntax-error", "Syntax.tla:3:13"
	case raw.Exit == 151 && strings.Contains(msg, "next state action Missing specified in the configuration file"):
		o.Kind, o.Property = "config-error", "Missing"
	case raw.Exit == 151 && msg == "The invariant of P is equal to FALSE":
		o.Kind, o.Property = "constant-false", "P"
	case raw.Exit == 75 && strings.Contains(msg, "Successor state is not completely specified") && strings.Contains(msg, ": y."):
		o.Kind, o.Property = "incomplete-assignment", "y"
	case raw.Exit == 11 && msg == "Deadlock reached.":
		o.Kind, o.Property = "deadlock", "deadlock"
	case raw.Exit == 13 && msg == "Temporal properties were violated.":
		o.Kind = "temporal"
		checks := slices.DeleteFunc(slices.Clone(c.Checks), func(s string) bool { return s == "deadlock" })
		if len(checks) != 1 {
			return o, errors.New("ambiguous temporal failure")
		}
		o.Property = checks[0]
	case raw.Exit == 13 && temporal.MatchString(msg):
		o.Kind, o.Property = "temporal", temporal.FindStringSubmatch(msg)[1]
	case named.MatchString(msg):
		parts := named.FindStringSubmatch(msg)
		o.Property = parts[2]
		switch parts[1] {
		case "Invariant":
			o.Kind = "invariant"
		case "Property":
			o.Kind = "initial"
		case "Action property":
			o.Kind = "action"
		}
		if (o.Kind == "invariant" && raw.Exit != 12) || (o.Kind != "invariant" && raw.Exit != 13) {
			return o, errors.New("inconsistent violation status")
		}
		// TLC reports a source range for conjuncts in the pinned Mixed model.
		switch o.Property {
		case "line 8, col 16 to line 8, col 23 of module Mixed":
			o.Property = "WrongStart"
		case "line 9, col 22 to line 9, col 30 of module Mixed":
			o.Property = "WrongStep"
		}
	default:
		return o, fmt.Errorf("unrecognized exit %d: %s", raw.Exit, msg)
	}
	if o.Violation() {
		if !slices.Contains(c.Checks, o.Property) {
			return o, fmt.Errorf("unrequested check %q", o.Property)
		}
		o.Completed = []string{o.Property}
		o.Pending = slices.DeleteFunc(o.Pending, func(s string) bool { return s == o.Property })
		var err error
		o.Trace, err = parseTrace(text, strings.HasSuffix(msg, "by the initial state:"))
		if err != nil {
			return o, err
		}
	}
	return o, nil
}

// parseTrace covers the scalar values used by the reviewed witness fixtures.
// A general TLA+ value reader belongs to a later milestone.
func parseTrace(text string, initial bool) (record.Witness, error) {
	var w record.Witness
	if initial {
		w.States = append(w.States, record.State{})
	}
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimSpace(line)
		if m := header.FindStringSubmatch(line); m != nil {
			if w.Loop != 0 || m[1] != strconv.Itoa(len(w.States)+1) {
				return w, errors.New("bad trace sequence")
			}
			if m[2] == "Stuttering" {
				if len(w.States) == 0 {
					return w, errors.New("stutter without state")
				}
				w.Loop = len(w.States)
			} else {
				w.States = append(w.States, record.State{})
			}
		} else if m := back.FindStringSubmatch(line); m != nil {
			if w.Loop != 0 {
				return w, errors.New("duplicate loop")
			}
			w.Loop, _ = strconv.Atoi(m[1])
			if w.Loop < 1 || w.Loop > len(w.States) {
				return w, errors.New("invalid loop target")
			}
		} else if m := assignment.FindStringSubmatch(line); m != nil && len(w.States) > 0 {
			state := w.States[len(w.States)-1]
			if _, exists := state[m[1]]; exists || w.Loop != 0 {
				return w, errors.New("unexpected assignment")
			}
			state[m[1]] = m[2]
		}
	}
	if len(w.States) == 0 {
		return w, errors.New("missing trace")
	}
	return w, nil
}
