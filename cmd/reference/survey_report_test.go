package main

import (
	"encoding/csv"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/korya/gotla/internal/conformance/adapter"
	compat "github.com/korya/gotla/internal/conformance/compatibility"
	"github.com/korya/gotla/internal/conformance/corpus"
	"github.com/korya/gotla/internal/conformance/record"
	"github.com/korya/gotla/internal/conformance/replay"
	"github.com/korya/gotla/internal/conformance/sany"
)

func loadSurvey(pin runPin, side, profile, review string) (survey, error) {
	var s survey
	if err := corpus.Read(filepath.Join(pin.Dir, surveyFile), &s); err != nil {
		return s, err
	}
	if s.Profile != profile || s.Side != side || s.Reviews != review || s.Platform != "darwin/arm64" || len(s.Inventory.Pairs) == 0 {
		return s, fmt.Errorf("wrong profile or review")
	}
	want := schedule(s.Inventory, side)
	if len(want) != len(s.Trials) {
		return s, fmt.Errorf("incomplete survey")
	}
	for i, t := range s.Trials {
		w := want[i]
		if w.Key != t.Key || w.Stage != t.Stage || w.Round != t.Round || w.Name != t.Name {
			return s, fmt.Errorf("wrong trial %d", i)
		}
	}
	if err := pin.check(surveyFile, record.Digest([]byte(profile+review)), s.streams()); err != nil {
		return s, err
	}
	if side == "reference" {
		var pins []record.Tool
		if err := corpus.Read("testdata/tools.json", &pins); err != nil {
			return s, err
		}
		for _, p := range pins {
			if (p.Name == "java" || p.Name == "tlc") && s.Tools[p.Name].SHA256 != p.SHA256 {
				return s, fmt.Errorf("wrong %s", p.Name)
			}
		}
	} else if len(s.Tools["gotla"].SHA256) != 64 || len(s.Revision) != 40 {
		return s, fmt.Errorf("missing candidate identity")
	}
	for i, t := range s.Trials {
		raw, err := readCapture(pin.Dir, t.Name, t.Raw)
		if err != nil {
			return s, err
		}
		s.Trials[i].Raw = raw
	}
	return s, nil
}

func confirm(v surveyReview, ref, got observation, o compat.Output) string {
	if v.Case.ID == "" {
		return ""
	}
	if got.Binding != "verified" {
		return "binding mismatch"
	}
	if len(o.Values) != 0 {
		return "unexpected output"
	}
	switch v.Case.ID {
	case "DieHard":
		c := v.Case
		c.Directives = "SPECIFICATION Spec\nINVARIANTS TypeOK NotSolved\n"
		r, err := adapter.Decode(c, "tlc", ref.Raw)
		if err != nil || r.Kind != "invariant" || r.Property != "NotSolved" || !replay.DieHard(r.Trace) {
			return "reference witness"
		}
		if o.Kind != "invariant" || o.Property != "NotSolved" || o.Trace == nil || o.Trace.Loop == nil || !replay.DieHard(record.Witness{States: o.Trace.States, Loop: *o.Trace.Loop}) {
			return "candidate witness"
		}
	case "EWD840-EWD840", "MCPaxos-MCPaxosTiny":
		if o.Outcome != "pass" || o.Count == nil || *o.Count <= 0 || len(v.Case.Checks) == 0 {
			return "incomplete review"
		}
		if v.Case.Root == "EWD840" && !strings.Contains(ref.Raw.Stdout, "Finished checking temporal properties") {
			return "missing temporal completion"
		}
	default:
		return ""
	}
	return "verified"
}

// Interpret TLC diagnostics only for reviewed, byte-identical inputs.
// The candidate verdict is never used to infer a property.
func mapReferenceProperty(cat compat.Catalog, p compat.Pair, v compat.Verdict) compat.Verdict {
	// TLC reports an unnamed temporal failure. This configuration has
	// exactly one active property. Fairness and the other two goals
	// are inside block comments.
	const clock = "specifications/SpecifyingSystems/RealTime/"
	if p.Module == clock+"MCRealTimeHourClock.tla" && p.Config == clock+"MCRealTimeHourClock.cfg" &&
		cat.Files[p.Module] == "1228de54f974e17a0f9ce400ecc45464f7183eec8539f416a65cf60e8a4b61fd" &&
		cat.Files[p.Config] == "b26012ee5ada7f610272add600fcc72d536df7136937428a38d5a3587a4230d8" &&
		cat.Files[clock+"HourClock.tla"] == "985903176db4725f9cf25df84ad84dcd53ba94be80d26298b87ec86fbc9b08b3" &&
		v == (compat.Verdict{Kind: "temporal"}) {
		v.Property = "ErrorTemporal"
	}
	// Only the pinned bad.cfg selects Mapping!Spec as its sole property.
	// The TLC range covers the boxed action. The candidate points inside it.
	const dir = "specifications/SpecificationRefinement/"
	if p.Module == dir+"bad.tla" && p.Config == dir+"bad.cfg" &&
		cat.Files[p.Module] == "2b2a04194adb60126c3f0c58a03fd604190c9e1da33c969fa652d73686b1fd73" &&
		cat.Files[p.Config] == "835c76a4fff8916e63830fb65f3e90170587cdda4344c5e5cbb565e7117381ac" &&
		cat.Files[dir+"abstract.tla"] == "febd70639a256896e677f5d923a9ac01aa6eef03c5fe2a7596bc7bda6040a5db" &&
		v.Kind == "action" && v.Property == "line 28, col 17 to line 28, col 29 of module abstract" {
		v.Property = "Refinement"
	}
	return v
}

func scoreSurvey(cat compat.Catalog, p compat.Pair, ref, got survey, v surveyReview, i int) (compat.Trial, string) {
	root := filepath.Base(p.Module)
	a, b, c, d := ref.Trials[i], ref.Trials[i+1], got.Trials[i], got.Trials[i+1]
	native, out := compat.Candidate(d.Raw, v.Case.Checks)
	trial := compat.Trial{SANY: sany.Check(strings.TrimSuffix(root, ".tla"), a.Raw, "") == nil, Validated: compat.Validated(c.Raw, root), TLC: mapReferenceProperty(cat, p, compat.Reference(b.Raw)), Gotla: native, Completed: out.Completed, Pending: out.Pending, Values: out.Values}
	if native.Gap == "" {
		trial.Review = confirm(v, b, d, out)
	}
	detail := out.Cause
	if detail == "" {
		detail = out.Message
	}
	if native.Gap == "unsupported" && strings.HasPrefix(detail, "unsupported temporal component") {
		trial.Blocker = "temporal component"
		if strings.Contains(detail, "quantified fairness") {
			trial.Blocker = "quantified fairness"
		} else if strings.Contains(detail, "quantified formula") {
			trial.Blocker = "quantified formula"
		}
	}
	if native.Gap == "unsupported" && trial.Blocker == "" && detail != "" {
		trial.Blocker = detail
	}
	if native.Gap == "syntax-error" && strings.Contains(detail, "found \"<1>") {
		trial.Blocker = "proof step"
	}
	return trial, detail
}

func surveyPin(base, env string) runPin {
	id, sha, _ := strings.Cut(os.Getenv(env), ":")
	if filepath.Base(id) != id || id == "." || id == ".." {
		return runPin{}
	}
	return runPin{Dir: filepath.Join(base, id), SHA256: sha}
}

func display(v compat.Verdict) string {
	if v.Gap != "" {
		return v.Gap
	}
	return strings.TrimSpace(v.Kind + " " + v.Count + v.Property)
}
func ratio(a, b int) string {
	if b == 0 {
		return "unavailable"
	}
	return fmt.Sprintf("%d/%d (%.1f%%)", a, b, 100*float64(a)/float64(b))
}

func reportSurvey(t *testing.T, base, profile string, cat compat.Catalog) {
	r := surveyReviews(t)
	rp, cp := surveyPin(base, "GOTLA_REFERENCE_RUN"), surveyPin(base, "GOTLA_CANDIDATE_RUN")
	ref, err := loadSurvey(rp, "reference", profile, "")
	surveyRequire(t, err)
	got, err := loadSurvey(cp, "candidate", profile, r.digest())
	surveyRequire(t, err)
	if !reflect.DeepEqual(ref.Inventory, got.Inventory) {
		t.Fatal("different inventory")
	}
	dir, err := os.MkdirTemp(base, "report-")
	surveyRequire(t, err)
	t.Log(dir)
	file, err := os.Create(filepath.Join(dir, "pairs.csv"))
	surveyRequire(t, err)
	w := csv.NewWriter(file)
	surveyRequire(t, w.Write([]string{"module", "config", "declared", "sany1", "sany2", "validate1", "validate2", "tlc1", "tlc2", "gotla1", "gotla2", "class", "reason", "diagnostic"}))
	groups := map[string][]string{}
	add := func(k string, p compat.Pair) { groups[k] = append(groups[k], p.Module) }
	n := len(ref.Inventory.Pairs)
	last := ""
	for i, p := range ref.Inventory.Pairs {
		if p.Key() <= last {
			t.Fatal("duplicate or unordered key")
		}
		last = p.Key()
		a, detail := scoreSurvey(cat, p, ref, got, r[p.Key()], i*2)
		b, _ := scoreSurvey(cat, p, ref, got, r[p.Key()], (i+n)*2)
		result := compat.Compare(a, b)
		add("inventory", p)
		add(result.Class, p)
		if result.Class != compat.ReferenceGap {
			add("reference", p)
		}
		if result.Class == compat.CandidateGap {
			add("gap / "+result.Reason, p)
		}
		if result.Class == compat.Discrepancy {
			add("review / "+result.Reason, p)
		}
		if a.Gotla.Gap == "" {
			detail = ""
		}
		if strings.Contains(detail, base) || strings.Contains(detail, "/Users/") || strings.Contains(detail, "/private/") {
			t.Fatal("local path in report")
		}
		yes := strconv.FormatBool
		surveyRequire(t, w.Write([]string{p.Module, p.Config, p.Expected, yes(a.SANY), yes(b.SANY), yes(a.Validated), yes(b.Validated), display(a.TLC), display(b.TLC), display(a.Gotla), display(b.Gotla), result.Class, result.Reason, detail}))
	}
	w.Flush()
	surveyRequire(t, w.Error())
	surveyRequire(t, file.Close())
	m, k := len(groups[compat.Verified]), len(groups["reference"])
	var md strings.Builder
	fmt.Fprintf(&md, "# Compatibility survey\n\n[All model pairs](pairs.csv) at Examples %s and gotla %s.\n\n", cat.Revision, got.Revision)
	fmt.Fprintf(&md, "Reference coverage %s. Verified compatibility %s. Verified reach %s.\n\n", ratio(k, n), ratio(m, k), ratio(m, n))
	md.WriteString("| Group | Pairs | Distinct roots |\n| --- | ---: | ---: |\n")
	for _, key := range []string{compat.Discrepancy, compat.Agreement, compat.Verified, compat.CandidateGap, compat.ReferenceGap} {
		if _, ok := groups[key]; !ok {
			groups[key] = nil
		}
	}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		roots := groups[key]
		slices.Sort(roots)
		if strings.Contains(key, " / ") {
			key = strings.ReplaceAll(key, "|", "&#124;")
		}
		fmt.Fprintf(&md, "| %s | %d | %d |\n", key, len(roots), len(slices.Compact(roots)))
	}
	fmt.Fprintf(&md, "\nRoots may occur in multiple groups. Gap and review rows break down candidate gaps and discrepancies.\n\n- Profile %s\n- Reference %s at %s\n- Candidate %s at %s\n- Binary SHA256 %s\n- Review SHA256 %s\n", profile, os.Getenv("GOTLA_REFERENCE_RUN"), ref.Started, os.Getenv("GOTLA_CANDIDATE_RUN"), got.Started, got.Tools["gotla"].SHA256, got.Reviews)
	surveyRequire(t, os.WriteFile(filepath.Join(dir, "summary.md"), []byte(md.String()), 0600))
}
