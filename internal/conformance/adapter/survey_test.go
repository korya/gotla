package adapter

import (
	"fmt"
	"strings"
	"testing"
)

const lead = "Error: The behavior up to this point is:\nState 1: <Initial predicate>\n"
const footer = "3 states generated, 2 distinct states found, 0 states left on queue.\n"
const sample = lead + "x = [a |-> 1,\n b |-> 2]\n\nState 2: <Next>\n/\\ x = 2\n\nState 3: Stuttering\n" + footer

func TestSurveyTrace(t *testing.T) {
	w, labels, err := SurveyTrace(sample)
	if err != nil || len(labels) != 2 || w.Loop != 2 || w.States[0]["x"] != "[a |-> 1,\n b |-> 2]" {
		t.Fatal(w, err)
	}
	for _, tc := range []struct {
		line string
		loop int
	}{{"", 0}, {"Back to state 1: <Next>\n", 1}} {
		w, _, err = SurveyTrace(strings.Replace(sample, "State 3: Stuttering\n", tc.line, 1))
		if err != nil || w.Loop != tc.loop {
			t.Fatal(w, err)
		}
	}
	for _, bad := range []string{
		strings.Replace(sample, "State 2", "State 3", 1), strings.TrimSuffix(sample, footer),
		sample + lead, lead + "x = 1\nx = 2\n" + footer, lead + footer,
		strings.Replace(sample, "State 3: Stuttering", "Back to state 3:", 1),
		strings.Replace(sample, "State 3: Stuttering", "Back to state 0:", 1),
		strings.Replace(sample, "State 3: Stuttering", "State 3: Stuttering\nx = 3", 1),
	} {
		if _, _, err := SurveyTrace(bad); err == nil {
			t.Fatal("accepted", bad)
		}
	}
}

func TestSurveyEvents(t *testing.T) {
	const a = `<< "record: ]",
 [x |-> "a"] >>  TRUE`
	const b = "(a :> 1 @@\n b :> 2)"
	const text = "noise\nStarting... (time)\n" + a + "\nComputing initial states...\nComputed 2 initial states...\n" + b + "\nFinished computing initial states: 2\nTRUE\nModel checking completed. No error has been found."
	events, err := SurveyEvents(text, "", "")
	if err != nil || len(events) != 3 || events[0] != a || events[1] != b || events[2] != "TRUE" {
		t.Fatal(events, err)
	}
	for _, bad := range []string{"", strings.Replace(text, ">>  TRUE", "]", 1), strings.Replace(text, "2)", "2", 1)} {
		if _, err := SurveyEvents(bad, "", ""); err == nil {
			t.Fatal(bad)
		}
	}
}

func BenchmarkSurveyTrace(b *testing.B) {
	var text strings.Builder
	text.WriteString(lead + "board = <<1,2,3>>\n")
	for i := 2; i <= 117; i++ {
		fmt.Fprintf(&text, "\nState %d: <Move>\nboard = <<2,3,1>>\n", i)
	}
	text.WriteString(footer)
	in := text.String()
	b.ReportAllocs()
	for b.Loop() {
		if _, _, err := SurveyTrace(in); err != nil {
			b.Fatal(err)
		}
	}
}

func TestOutputPhase(t *testing.T) {
	const warning = "Warning: The sets Acceptor, and Value have been defined to be a symmetry set but contain less than two elements.\n(Use the -nowarning option to disable this warning.)\n"
	const prefix = "Starting... (time)\n"
	const start = "Computing initial states...\n"
	const done = "Finished computing initial states: 1\nModel checking completed. No error has been found."
	events, err := SurveyEvents(prefix+warning+start+"42\n"+done, "initial", "singleton")
	if err != nil || len(events) != 1 || events[0] != "42" {
		t.Fatal(events, err)
	}
	for _, bad := range []string{prefix + start + warning + done, prefix + warning + warning + start + done, prefix + start + done, prefix + warning + "42\n" + start + done} {
		if _, err := SurveyEvents(bad, "initial", "singleton"); err == nil {
			t.Fatal("accepted wrong event or warning phase")
		}
	}
}
