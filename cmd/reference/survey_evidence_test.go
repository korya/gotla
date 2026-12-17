package main

import (
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"github.com/korya/gotla/internal/conformance/adapter"
	compat "github.com/korya/gotla/internal/conformance/compatibility"
	"github.com/korya/gotla/internal/conformance/record"
	"github.com/korya/gotla/internal/conformance/replay"
)

// Missing support withholds credit. Contradictory evidence takes priority,
// even when another tool failed or returned an incomplete result.
type findings struct {
	problems, missing []string
}

func (f *findings) add(o observation, missing bool, reason string) {
	msg := fmt.Sprintf("%s round %d: %s", o.Stage, o.Round, reason)
	if missing {
		f.missing = append(f.missing, msg)
	} else {
		f.problems = append(f.problems, msg)
	}
}

func (f *findings) invocation(s survey, p compat.Pair, o observation, v reviewSpec) {
	if len(o.Env) == 0 {
		f.add(o, true, "missing environment")
		return
	}
	work := strings.TrimPrefix(o.Env[0], "HOME=")
	cmd, env, err := s.invocation(p, o.Stage, work)
	if err != nil || !filepath.IsAbs(work) || filepath.Clean(work) != work ||
		filepath.Base(filepath.Dir(work)) != o.Name || !strings.HasPrefix(filepath.Base(work), "work-") ||
		!reflect.DeepEqual(cmd, o.Command) || !slices.Equal(env, o.Env) {
		f.add(o, false, "unexpected invocation")
		return
	}
	if s.Side != "reference" {
		return
	}
	// Java canonicalizes the macOS /tmp symlink. Never follow a path from a receipt.
	if strings.HasPrefix(work, "/tmp/") {
		work = "/private" + work
	}
	want := map[string]bool{}
	for _, m := range v.Modules {
		want[filepath.Join(work, "tree", filepath.Dir(p.Module), m+".tla")] = true
	}
	for _, m := range v.Builtins {
		want[filepath.Join(work, m+".tla")] = true
	}
	for line := range strings.SplitSeq(o.Raw.Stdout, "\n") {
		if path, ok := strings.CutPrefix(line, "Parsing file "); ok {
			if !want[path] {
				f.add(o, false, "unexpected module path")
				return
			}
			delete(want, path)
		}
	}
	if len(want) != 0 {
		f.add(o, true, "missing module diagnostics")
	}
}

func (f *findings) reference(v reviewSpec, b observation, result compat.Verdict) []string {
	if result.Gap != "" {
		return nil
	}
	if result != (compat.Verdict{Kind: v.Kind, Property: v.Property, Count: v.Count}) {
		f.add(b, false, "unexpected reference result")
	}
	text := b.Raw.Stdout
	if b.Raw.Stderr != "" {
		f.add(b, true, "unexpected stderr")
	}
	if strings.Contains(text, "skipped") || strings.Contains(text, "not checked") {
		f.add(b, false, "skipped work")
	}
	if v.Facts.ConstantsOnly && !strings.Contains(text, "\nFinished computing initial states: 0 distinct states generated at ") {
		f.add(b, true, "missing constant-only completion")
	}
	if *v.Temporal && (!strings.Contains(text, "temporal properties for the complete state space") || !strings.Contains(text, "\nFinished checking temporal properties in ")) {
		f.add(b, true, "missing temporal completion")
	}
	events, err := adapter.SurveyEvents(text, v.EventPhase, v.Warning)
	if err != nil {
		f.add(b, true, err.Error())
	} else if len(events) != len(v.Events) {
		f.add(b, false, "unexpected model output")
	}
	if v.Kind == "pass" {
		return events
	}
	w, labels, err := adapter.SurveyTrace(text)
	if err != nil {
		f.add(b, false, err.Error())
		return events
	}
	for i, label := range labels {
		if i > 0 && !slices.Contains(v.Labels, label) {
			f.add(b, false, fmt.Sprintf("state %d: unexpected action range", i+1))
			break
		}
	}
	if err := replay.Review(v.Rule, w); err != nil {
		f.add(b, false, err.Error())
	}
	return events
}

func coordinate(file string, line, col int) string {
	if !strings.HasSuffix(file, ".tla") {
		return ""
	}
	return fmt.Sprintf("%s:%d:%d", strings.TrimSuffix(file, ".tla"), line, col)
}

func (f *findings) candidate(v reviewSpec, d observation, o compat.Output, events []string) {
	if !slices.Equal(v.Completed, o.Completed) || !slices.Equal(v.Pending, o.Pending) {
		f.add(d, false, "wrong completed or pending checks")
	}
	if len(o.Values) != len(v.Events) {
		f.add(d, false, "unexpected model output")
	} else if len(events) == len(v.Events) {
		if err := replay.CompareEvents(events, o.Values, v.Events); err != nil {
			f.add(d, false, "output "+err.Error())
		}
	}
	if v.Kind == "pass" || o.Trace == nil {
		return
	}
	if coordinate(o.File, o.Line, o.Column) != v.Location {
		f.add(d, false, "wrong property location")
	}
	for i, step := range o.Trace.Steps {
		label := step.Action + " " + coordinate(step.File, step.Line, step.Column)
		if i == 0 && label != v.Actions[0] || i > 0 && !slices.Contains(v.Actions[1:], label) {
			f.add(d, false, fmt.Sprintf("state %d: wrong action location", i+1))
			break
		}
	}
	if err := replay.Review(v.Rule, record.Witness{States: o.Trace.States, Loop: *o.Trace.Loop}); err != nil {
		f.add(d, false, err.Error())
	}
}

func reviewRound(p compat.Pair, ref, got survey, v reviewSpec, i int, t *compat.Trial, o compat.Output) {
	if v.Root == "" {
		return
	}
	a, b, c, d := ref.Trials[i], ref.Trials[i+1], got.Trials[i], got.Trials[i+1]
	var f findings
	f.invocation(ref, p, a, v)
	f.invocation(ref, p, b, v)
	f.invocation(got, p, c, v)
	f.invocation(got, p, d, v)
	events := f.reference(v, b, t.TLC)
	if d.Binding == "" {
		f.add(d, true, "missing binding inspection")
	} else if d.Binding != "verified" && t.Gotla.Gap == "" {
		f.add(d, false, "binding mismatch")
	}
	if t.Gotla.Gap == "" {
		f.candidate(v, d, o, events)
	}
	t.Missing = strings.Join(f.missing, " / ")
	t.Review = strings.Join(f.problems, " / ")
	if t.Review == "" && t.Missing == "" && t.Gotla.Gap == "" && t.TLC.Gap == "" {
		t.Review = compat.Verified
	}
}
