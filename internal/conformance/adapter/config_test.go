package adapter

import (
	"slices"
	"testing"

	"github.com/korya/gotla/internal/conformance/record"
)

func TestConfiguredChecks(t *testing.T) {
	for _, tc := range []struct {
		text           string
		checks         []string
		disable, valid bool
	}{
		{"INVARIANT A PROPERTY B", []string{"A", "B", "deadlock"}, false, true},
		{"INIT I\nNEXT N\nINVARIANTS A B\nPROPERTIES\nC\nD\nCHECK_DEADLOCK FALSE", []string{"A", "B", "C", "D"}, false, true},
		{"CHECK_DEADLOCK TRUE", nil, true, true},
		{"INVARIANT A", []string{"A"}, false, false},
		{"INVARIANTS A B", []string{"A", "deadlock"}, false, false},
		{"INVARIANT A", []string{"A", "A", "deadlock"}, false, false},
		{"PROPERTY A PROPERTY A", []string{"A", "A", "deadlock"}, false, false},
		{"PROPERTY deadlock", nil, false, false},
		{"PROPERTY A + B", nil, false, false},
		{"CONSTANT x = \"PROPERTY Fake\"\n(* (* INVARIANT Fake *) *)\n\\* PROPERTY Fake\nINIT I", []string{"deadlock"}, false, true},
		{"CHECK_DEADLOCK FALSE CHECK_DEADLOCK TRUE", nil, false, false},
		{"CHECK_DEADLOCK no", nil, false, false},
		{"CHECK_DEADLOCK FALSE", []string{"deadlock"}, false, false},
		{"INVARIANT", nil, false, false},
		{"UNKNOWN x", nil, false, false},
		{"(* unclosed", nil, false, false},
		{"*)", nil, false, false},
		{"\"unclosed", nil, false, false},
		{"", nil, false, false},
	} {
		c := configured(tc.text, tc.checks...)
		c.DisableDeadlock = tc.disable
		got, err := ConfiguredChecks(c)
		if (err == nil) != tc.valid || tc.valid && !slices.Equal(got, tc.checks) {
			t.Errorf("%q: got %v, %v", tc.text, got, err)
		}
	}
	c := counter
	c.Directives += " "
	if _, err := ConfiguredChecks(c); err == nil {
		t.Fatal("changed snapshot accepted")
	}
	o, err := Decode(counter, "tlc", record.Capture{Stdout: success})
	if err != nil || len(o.Completed) > 0 || !slices.Equal(o.Aggregate, counter.Checks) {
		t.Fatal("aggregate success lost or overclaimed", o, err)
	}
}

func BenchmarkConfiguredChecks(b *testing.B) {
	for b.Loop() {
		checks, err := ConfiguredChecks(counter)
		if err != nil || len(checks) != 2 {
			b.Fatal(checks, err)
		}
	}
}
