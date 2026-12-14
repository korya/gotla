package adapter

import (
	"slices"
	"strings"
	"testing"

	"github.com/korya/gotla/internal/conformance/record"
)

const success = "Model checking completed. No error has been found.\n4 states generated, 3 distinct states found, 0 states left on queue.\n"
const failure = `Error: Action property NoWrap is violated.
Error: The behavior up to this point is:
State 1: <Initial predicate>
n = 0
State 2: <Next>
n = 1
State 3: <Next>
n = 2
State 4: <Next>
n = 0
`

func configured(text string, checks ...string) record.Case {
	return record.Case{Root: "Counter", Config: "NoWrap.cfg", Checks: checks, Directives: text, Files: map[string]record.File{"NoWrap.cfg": {SHA256: record.Digest([]byte(text))}}}
}

var counter = configured("INIT Init\nNEXT Next\nPROPERTY NoWrap\n", "NoWrap", "deadlock")

func TestContract(t *testing.T) {
	for _, tool := range []string{"tlc", "everystate", "manyan"} {
		t.Run(tool, func(t *testing.T) {
			in, err := Prepare(counter, record.Tool{Name: tool, Path: "checker"}, "java")
			if err != nil || !slices.Equal(in.Args[len(in.Args)-5:], []string{"-workers", "1", "-config", "NoWrap.cfg", "Counter"}) || in.Workers != 1 {
				t.Fatal(in, err)
			}
			if (in.Path == "java") != (tool == "tlc") {
				t.Fatal(in)
			}
			for _, tc := range []struct {
				exit      int
				log, kind string
			}{
				{0, success, "pass"}, {13, failure, "action"}, {13, "Error: Action property NoWrap is violated.\n", ""},
				{0, "Model checking completed. No error has been found.\n", ""}, {0, success + "Error: bad\n", ""},
				{0, success + "Warning: unsupported check", ""}, {12, failure, ""}, {13, "", ""},
			} {
				o, err := Decode(counter, tool, record.Capture{Exit: tc.exit, Stdout: tc.log})
				if tc.kind == "" {
					if err == nil {
						t.Errorf("accepted %q", tc.log)
					}
					continue
				}
				if err != nil || o.Kind != tc.kind {
					t.Fatal(o, err)
				}
				if tc.kind == "action" && (o.Property != "NoWrap" || len(o.Trace.States) != 4 || o.Trace.States[3]["n"] != "0" || len(o.Pending) != 1) {
					t.Fatal(o)
				}
				if tc.kind == "pass" && (o.Count != 3 || len(o.Pending) != 0) {
					t.Fatal(o)
				}
			}
		})
	}
}

func TestDiagnostics(t *testing.T) {
	if _, err := Decode(func() record.Case { c := counter; c.Root = "Progress"; return c }(), "tlc", record.Capture{Stdout: success}); err == nil {
		t.Fatal("missing temporal phase")
	}
	o, err := Decode(configured("INVARIANT Report CHECK_DEADLOCK FALSE", "Report"), "tlc", record.Capture{Stdout: "0\n1\n1\n2\n" + success})
	if err != nil || !slices.Equal(o.Values, []string{"0", "1", "2"}) {
		t.Fatal(o, err)
	}
	trace := "Error: Temporal properties were violated.\nState 1: <Init>\nx = FALSE\nState 2: Stuttering\n"
	c := configured("PROPERTY Termination CHECK_DEADLOCK FALSE", "Termination")
	o, err = Decode(c, "tlc", record.Capture{Exit: 13, Stdout: trace})
	if err != nil || o.Trace.Loop != 1 || o.Kind != "temporal" {
		t.Fatal(o, err)
	}
	c = configured("PROPERTIES Termination Other CHECK_DEADLOCK FALSE", "Termination", "Other")
	if _, err = Decode(c, "tlc", record.Capture{Exit: 13, Stdout: trace}); err == nil {
		t.Fatal("guessed a property")
	}
	for _, line := range []string{"Back to state 0:", "Back to state 2:", "State 3: <Next>", "x = TRUE"} {
		if _, err := parseTrace("State 1: <Init>\nx = FALSE\n"+line, false); err == nil {
			t.Fatal(line)
		}
	}
	if _, err = Decode(counter, "manyan", record.Capture{Failure: "timeout", Stdout: success}); err == nil {
		t.Fatal("timeout passed")
	}
	if _, err = Decode(counter, "manyan", record.Capture{Exit: 13, Stdout: strings.Replace(failure, "NoWrap", "Unknown", 1)}); err == nil {
		t.Fatal("unknown property")
	}
}

func BenchmarkDecode(b *testing.B) {
	raw := record.Capture{Exit: 13, Stdout: failure}
	for b.Loop() {
		o, err := Decode(counter, "tlc", raw)
		if err != nil || len(o.Trace.States) != 4 {
			b.Fatal(err)
		}
	}
}

func TestPhantomCheck(t *testing.T) {
	c := counter
	c.Directives = "INIT Init\nNEXT Next\nPROPERTY NoWrap\n"
	c.Files = map[string]record.File{c.Config: {SHA256: record.Digest([]byte(c.Directives))}}
	c.Checks = []string{"NoWrap", "NonexistentInvariant", "deadlock"}
	for _, tool := range []string{"tlc", "manyan", "everystate"} {
		if got, err := Decode(c, tool, record.Capture{Stdout: success}); err == nil {
			t.Errorf("%s falsely completed %v", tool, got.Completed)
		}
	}
}
