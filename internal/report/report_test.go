package report

import (
	"bytes"
	"encoding/json"
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/korya/gotla/internal/result"
)

func example() result.Result {
	return result.Result{Version: 1, Outcome: "incomplete", Cause: "exploration unavailable", Pending: []string{"P", "deadlock"}}
}

func TestRender(t *testing.T) {
	for _, r := range []result.Result{example(), {Version: 1, Outcome: "validated", File: "M.tla"}, {Version: 1, Outcome: "input-error", Message: "M.tla:2:9: unknown \"x\""}} {
		for _, machine := range []bool{true, false} {
			var b bytes.Buffer
			if e := Write(&b, r, machine); e != nil {
				t.Fatal(e)
			}
			if machine {
				var got result.Result
				if json.Unmarshal(b.Bytes(), &got) != nil || got.Outcome != r.Outcome || got.Message != r.Message {
					t.Fatal(b.String())
				}
			} else if !strings.Contains(strings.ToLower(b.String()), r.Outcome) {
				t.Fatal(b.String())
			}
		}
	}
}

func BenchmarkRender(b *testing.B) {
	r := example()
	for b.Loop() {
		if err := Write(io.Discard, r, true); err != nil {
			b.Fatal(err)
		}
	}
}

func TestJSONContract(t *testing.T) {
	r := result.Result{Version: 1, Outcome: "input-error", Kind: "config-error", File: "a😀.cfg", Line: 5, Column: 1, Message: "\"escape\" \n\u0001", Property: "Missing", Cause: "cause", Pending: []string{"A", "B"}, Completed: []string{"x"}}
	r.Translations = []result.Translation{{File: "M.tla", Line: 3, Column: 5, Algorithm: "mismatch", Body: "match", Source: "not-run", Hint: "Use gotla translate --check."}}
	var got result.Result
	if err := json.Unmarshal(encode(r), &got); err != nil || !reflect.DeepEqual(got, r) {
		t.Fatal(err, got)
	}
}

type shortWriter struct{}

func (shortWriter) Write(b []byte) (int, error) { return len(b) - 1, nil }
func TestCheckerResults(t *testing.T) {
	inputs := []result.Result{
		{Outcome: "pass", Exhaustive: true},
		{Outcome: "violation", Kind: "initial", Property: "Start", Completed: []string{"Start"}, Trace: &result.Trace{
			States: []map[string]string{{"x": `"bad\nstring"`}},
			Steps:  []result.Step{{Action: "Enter", File: "With spaces.tla", Line: 5, Column: 4}},
		}},
		{Outcome: "execution-error", Cause: "write", Message: "cannot write"},
	}
	for _, r := range inputs {
		r.Version = 1
		var fields map[string]any
		var got result.Result
		data := encode(r)
		if json.Unmarshal(data, &fields) != nil || json.Unmarshal(data, &got) != nil || got.Outcome != r.Outcome || !reflect.DeepEqual(got.Trace, r.Trace) {
			t.Fatal(string(data))
		}
		if r.Outcome == "pass" && (fields["count"] != float64(0) || fields["exhaustive"] != true) {
			t.Fatal(fields)
		}
		for _, machine := range []bool{true, false} {
			if Write(shortWriter{}, r, machine) != io.ErrShortWrite {
				t.Fatal("short write lost")
			}
		}
	}
}

func looping() result.Result {
	return result.Result{Outcome: "violation", Version: 1, Kind: "temporal", Property: "Response", Trace: &result.Trace{States: []map[string]string{{"x": "0"}, {"x": "1"}, {"x": "2"}}, Steps: []result.Step{{Action: "Init"}, {Action: "Move"}, {Action: "Move"}}, Loop: 2}}
}
func TestLoopRendering(t *testing.T) {
	r := looping()
	for _, want := range []string{"Back to state 2", "Stutter forever at state 3"} {
		var buf bytes.Buffer
		if err := Write(&buf, r, false); err != nil || !strings.Contains(buf.String(), want) {
			t.Fatal(buf.String(), err)
		}
		buf.Reset()
		var got result.Result
		if err := Write(&buf, r, true); err != nil || json.Unmarshal(buf.Bytes(), &got) != nil || !reflect.DeepEqual(got.Trace, r.Trace) {
			t.Fatal(buf.String(), err)
		}
		r.Trace.Loop++
	}
}
func BenchmarkLoopJSON(b *testing.B) {
	r := looping()
	for b.Loop() {
		if err := Write(io.Discard, r, true); err != nil {
			b.Fatal(err)
		}
	}
}
