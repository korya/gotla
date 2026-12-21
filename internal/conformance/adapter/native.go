package adapter

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/korya/gotla/internal/conformance/record"
)

// NativeResult is a provisional wire contract used only by the acceptance
// driver. A future product package must not import this type.
type NativeResult struct {
	Translations       []record.Translation
	Version            int
	Outcome            string
	Exhaustive         bool
	Completed, Pending []string
	Kind, Property     string
	Count              int
	Values             []string
	Trace              record.Witness
	File               string
	Line, Column       int
	Cause              string
}

func Native(c record.Case, raw record.Capture) (record.Observation, error) {
	var result NativeResult
	var o record.Observation
	if raw.Failure != "" {
		return o, errors.New(raw.Failure)
	}
	decoder := json.NewDecoder(bytes.NewBufferString(raw.Stdout))
	if err := decoder.Decode(&result); err != nil {
		return o, fmt.Errorf("decode result: %w", err)
	}
	if decoder.Decode(new(any)) != io.EOF || result.Version != 1 {
		return o, errors.New("expected one version 1 JSON result")
	}
	for _, n := range result.Translations {
		if !n.Valid() {
			return o, errors.New("invalid translation evidence")
		}
	}
	code, ok := map[string]int{"pass": 0, "violation": 1, "incomplete": 2, "input-error": 3, "execution-error": 4}[result.Outcome]
	if !ok || raw.Exit != code {
		return o, fmt.Errorf("outcome %q disagrees with exit %d", result.Outcome, raw.Exit)
	}
	if result.Exhaustive != (result.Outcome == "pass") {
		return o, errors.New("contradictory exhaustion status")
	}
	if result.Outcome != "violation" && (len(result.Trace.States) > 0 || result.Trace.Loop != 0) {
		return o, errors.New("unexpected witness")
	}
	o.Completed = result.Completed
	o.Pending = result.Pending
	switch result.Outcome {
	case "pass":
		if result.Property != "" || result.Cause != "" || result.Kind != "" {
			return o, errors.New("pass includes failure data")
		}
		o.Kind = "pass"
		o.Count = result.Count
		slices.Sort(result.Values)
		o.Values = slices.Compact(result.Values)
	case "violation":
		o.Kind, o.Property, o.Trace = result.Kind, result.Property, result.Trace
		if !o.Violation() || !slices.Contains(o.Completed, o.Property) || len(o.Trace.States) == 0 {
			return o, errors.New("missing failed check or witness")
		}
	case "input-error":
		if result.Line < 1 || result.Column < 1 {
			return o, errors.New("missing input location")
		}
		o.Kind, o.Property = result.Kind, result.Property
		switch result.Kind {
		case "syntax-error":
			o.Property = fmt.Sprintf("%s:%d:%d", result.File, result.Line, result.Column)
			if result.File != c.Root+".tla" {
				return o, errors.New("incorrect module")
			}
		case "config-error":
			if result.File != c.Config || result.Line != 2 || result.Column != 6 {
				return o, errors.New("incorrect configuration location")
			}
		case "constant-false", "incomplete-assignment":
			if result.File != c.Root+".tla" {
				return o, errors.New("incorrect source location")
			}
		default:
			return o, errors.New("unknown input error")
		}
	case "incomplete", "execution-error":
		if strings.TrimSpace(result.Cause) == "" {
			return o, errors.New("missing cause")
		}
		o.Kind, o.Property = result.Outcome, result.Cause
	}
	if result.Outcome == "pass" || result.Outcome == "violation" {
		if !sameChecks(append(slices.Clone(o.Completed), o.Pending...), c.Checks) {
			return o, errors.New("missing, duplicate or unknown check")
		}
		if result.Outcome == "pass" {
			if len(o.Pending) > 0 {
				return o, errors.New("pass with pending checks")
			}
			// Keep a deterministic order after validating the actual names.
			slices.Sort(o.Completed)
		}
	}
	return o, nil
}

func sameChecks(got, want []string) bool {
	want = slices.Clone(want)
	slices.Sort(want)
	slices.Sort(got)
	return slices.Equal(got, want)
}
