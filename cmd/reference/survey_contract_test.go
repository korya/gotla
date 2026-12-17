package main

import (
	"context"
	"os"
	"path/filepath"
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
	if len(cat.Submodules) != 4 || len(cat.Libraries) != 6 || len(r) != 3 {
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
	for _, review := range r {
		if review.Case.Root != "EWD840" {
			continue
		}
		count := 302
		out := compat.Output{Outcome: "pass", Count: &count}
		checked := observation{Binding: "verified"}
		if confirm(review, observation{}, checked, out) == "verified" {
			t.Fatal("missing temporal completion")
		}
		ref := observation{Raw: record.Capture{Stdout: "Finished checking temporal properties"}}
		if confirm(review, ref, checked, out) != "verified" {
			t.Fatal("missing review")
		}
		out.Values = []string{"a", "a"}
		if confirm(review, ref, checked, out) == "verified" {
			t.Fatal("unexpected output")
		}
	}
}
