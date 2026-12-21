package adapter

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/korya/gotla/internal/conformance/record"
)

const nativePass = `{"version":1,"outcome":"pass","exhaustive":true,"count":3,"completed":["deadlock","NoWrap"],"values":["2","1","1"]}`

func TestNative(t *testing.T) {
	o, err := Decode(counter, "gotla", record.Capture{Stdout: nativePass})
	if err != nil || !slices.Equal(o.Values, []string{"1", "2"}) || !slices.Equal(o.Completed, counter.Checks) || len(o.Aggregate) != 0 {
		t.Fatal(o, err)
	}
	for _, raw := range []record.Capture{{Failure: "timeout"}, {Stdout: "{"}, {Stdout: nativePass + nativePass}, {Stdout: nativePass, Exit: 1}} {
		if _, err := Native(counter, raw); err == nil {
			t.Fatal(raw)
		}
	}
	withNotice := nativePass[:len(nativePass)-1] + `,"translations":[{"file":"M.tla","line":7,"column":1,"algorithm":"mismatch","body":"match","source":"saved-tla","hint":"check translation"}]}`
	if _, err := Decode(counter, "gotla", record.Capture{Stdout: withNotice}); err != nil {
		t.Fatal(err)
	}
	pass := NativeResult{Version: 1, Outcome: "pass", Count: 3, Exhaustive: true, Completed: counter.Checks}
	for name, edit := range map[string]func(*NativeResult){
		"version":    func(a *NativeResult) { a.Version = 0 },
		"unknown":    func(a *NativeResult) { a.Outcome = "unsure" },
		"unfinished": func(a *NativeResult) { a.Exhaustive = false },
		"error":      func(a *NativeResult) { a.Cause = "timeout" },
		"trace":      func(a *NativeResult) { a.Trace.Loop = 1 },
		"duplicate":  func(a *NativeResult) { a.Completed = []string{"NoWrap", "NoWrap"} },
		"omission":   func(a *NativeResult) { a.Completed = nil },
		"pending":    func(a *NativeResult) { a.Completed = counter.Checks[:1]; a.Pending = counter.Checks[1:] },
	} {
		t.Run(name, func(t *testing.T) {
			a := pass
			edit(&a)
			data, err := json.Marshal(a)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := Native(counter, record.Capture{Stdout: string(data)}); err == nil {
				t.Fatal(a)
			}
		})
	}
	for _, tc := range []struct {
		exit            int
		outcome, fields string
		valid           bool
	}{
		{1, "violation", `"Kind":"action","Property":"NoWrap","Completed":["NoWrap"],"Pending":["deadlock"],"Trace":{"States":[{"n":"0"}]}`, true},
		{1, "violation", `"Kind":"action","Property":"NoWrap","Completed":["NoWrap"]`, false},
		{2, "incomplete", `"Cause":"cancelled"`, true},
		{2, "incomplete", `"Cause":" "`, false},
		{3, "input-error", `"Kind":"unknown","File":"Counter.tla","Line":3,"Column":6`, false},
		{3, "input-error", `"Kind":"syntax-error","File":"Counter.tla","Line":3,"Column":6`, true},
		{3, "input-error", `"Kind":"syntax-error","File":"Other.tla","Line":3,"Column":6`, false},
		{3, "input-error", `"Kind":"syntax-error","File":"Counter.tla"`, false},
		{3, "input-error", `"Kind":"config-error","File":"NoWrap.cfg","Line":2,"Column":6`, true},
		{3, "input-error", `"Kind":"config-error","File":"NoWrap.cfg","Line":1,"Column":6`, false},
		{3, "input-error", `"Kind":"constant-false","File":"Counter.tla","Line":5,"Column":1`, true},
		{3, "input-error", `"Kind":"incomplete-assignment","File":"Other.tla","Line":4,"Column":1`, false},
		{4, "execution-error", `"Cause":"write"`, true},
	} {
		raw := record.Capture{Exit: tc.exit, Stdout: `{"Version":1,"Outcome":"` + tc.outcome + `",` + tc.fields + "}"}
		if _, err := Native(counter, raw); (err == nil) != tc.valid {
			t.Errorf("%s: %v", raw.Stdout, err)
		}
	}
}

func BenchmarkNative(b *testing.B) {
	for b.Loop() {
		o, err := Native(counter, record.Capture{Stdout: nativePass})
		if err != nil || o.Count != 3 || len(o.Completed) != 2 {
			b.Fatal(o, err)
		}
	}
}
