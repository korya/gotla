package compatibility

import (
	"strings"
	"testing"

	"github.com/korya/gotla/internal/conformance/record"
)

func TestEvidence(t *testing.T) {
	const saved = `{"version":1,"outcome":"pass","pending":[],"completed":[],"translations":[{"file":"M.tla","line":7,"column":1,"algorithm":"mismatch","body":"match","source":"saved-tla","hint":"check translation"}]}`
	if _, ok := decode(record.Capture{Stdout: saved}, true); !ok {
		t.Fatal(saved)
	}
	for _, bad := range []string{strings.Replace(saved, "mismatch", "current", 1), strings.Replace(saved, "hint", "other", 1), strings.Replace(saved, "pass", "validated", 1)} {
		if _, ok := decode(record.Capture{Stdout: bad}, true); ok {
			t.Fatal(bad)
		}
	}
	const valid = `{"version":1,"outcome":"validated","file":"M.tla","pending":[],"completed":[]}`
	for _, s := range []string{valid + valid, strings.Replace(valid, "validated", "pass", 1), strings.Replace(valid, "[]", "null", 1), strings.Replace(valid, "{", `{"Version":1,`, 1), strings.Replace(valid, "{", `{"unexpected":1,`, 1)} {
		if Validation(record.Capture{Stdout: s}, "M.tla").Gap != malformed {
			t.Fatal(s)
		}
	}
	if Validation(record.Capture{Stdout: valid}, "M.tla").Kind != "validated" {
		t.Fatal("validation")
	}
	for _, tc := range []struct {
		exit        int
		fields, gap string
	}{
		{2, `"outcome":"incomplete","kind":"unsupported","cause":"operator"`, "unsupported"},
		{3, `"outcome":"input-error","kind":"syntax-error","message":"unexpected","line":1,"column":2,"file":"M.tla"`, "syntax-error"},
		{4, `"outcome":"execution-error","cause":"read"`, "execution-error"},
		{4, `"outcome":"execution-error"`, malformed},
		{3, `"outcome":"execution-error","cause":"read"`, malformed},
		{2, `"outcome":"incomplete","kind":"unsupported"`, malformed},
	} {
		raw := record.Capture{Exit: tc.exit, Stdout: `{"version":1,"pending":[],"completed":[],` + tc.fields + "}"}
		v, _ := Candidate(raw, nil)
		if v.Gap != tc.gap || Validation(raw, "M.tla") != v {
			t.Fatal(tc, v)
		}
	}
	for _, extra := range []string{`"version":1`, `"scope":"view"`, `"message":"sampled"`, `"trace":{"states":[{"x":"1","\u0078":"2"}]}`} {
		v, _ := Candidate(record.Capture{Stdout: "{" + extra + "," + pass[1:]}, []string{"deadlock", "@deadlock"})
		if v.Gap != malformed {
			t.Fatal(extra, v)
		}
	}
	if StrictJSON([]byte(`{"a":{"x":1,"X":2}}`), new(any)) == nil {
		t.Fatal("duplicate in nested object")
	}
}

func TestReviewPriority(t *testing.T) {
	match := Verdict{Kind: "pass", Count: "1"}
	a := Trial{TLC: match, Gotla: match, SANY: true, Validation: Verdict{Kind: "validated"}}
	b := a
	b.Review = "tlc round 2: illegal step"
	for _, gap := range []string{"", "timeout", "execution-error"} {
		a.Gotla.Gap = gap
		b.Gotla.Gap = gap
		for _, r := range []Result{Compare(a, b), Compare(b, a)} {
			if r.Class != Discrepancy || r.Reason != b.Review {
				t.Fatal(r)
			}
		}
	}
	if Compare(a, a).Class != CandidateGap {
		t.Fatal("valid failed operation")
	}
	a.Validation.Gap = malformed
	if Compare(a, a).Class != Discrepancy {
		t.Fatal("malformed validation")
	}
	a.TLC.Gap = "timeout"
	if Compare(a, b).Class != ReferenceGap {
		t.Fatal("changed reference population")
	}
}
