package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/korya/gotla/internal/optimize"
)

// check compares the CLI with the unplanned evaluator and repeated planned runs.
func testFilterOutput(t *testing.T,
	project func(*testing.T, string, string) *projectCLI,
	check func(*testing.T, *projectCLI, int, ...string) observation,
) {
	// Each x occurs twice. Changing t alone permits reuse, changing x must
	// invalidate the result. Repeated comparisons exceed the planning threshold.
	const model = `VARIABLES t,x
Init == t=0 /\ x=1
Next == t'=(t+1)%4 /\ x'=IF t%2=0 THEN x ELSE 3-x
Show(i) == PrintT(i)
Accept(v) == v
`
	filter := func(domain, predicate string) string {
		return `{i \in ` + domain + ` : ` + strings.Repeat(`i <= 2 /\ `, 34) + "(" + predicate + ")}"
	}
	pure := filter("1..2", "i <= x")
	prepare := func(t *testing.T, defs, cfg string, sites int) *projectCLI {
		t.Helper()
		c := project(t, model+defs, cfg)
		code := compileModel(t, c.path("Probe.tla"), c.path("Probe.cfg"))
		plan, err := optimize.Analyze(t.Context(), code)
		if err != nil {
			t.Fatal(err)
		}
		if !code.Effects || len(plan.FilterInputs) != sites || len(plan.InvariantClauses) != 0 {
			t.Fatalf("effects=%v, want %d filters, got %v, clauses %v", code.Effects, sites, plan.FilterInputs, plan.InvariantClauses)
		}
		return c
	}
	const log = "\nLog == PrintT(Cardinality(S))"
	cardinalities := []string{"1", "1", "2", "2"}
	// Each state emits both elements followed by its filtered cardinality.
	withElements := []string{"1", "2", "1", "1", "2", "1", "1", "2", "2", "1", "2", "2"}
	for _, tc := range []struct {
		name, set string
		events    []string
		sites     int
	}{
		{"outside", pure, cardinalities, 1},
		{"predicate", filter("1..2", `PrintT(i) /\ i <= x`), withElements, 0},
		{"nested", filter("1..2", `Show(i) /\ i <= x`), withElements, 0},
		{"argument", filter("1..2", `Accept(PrintT(i)) /\ i <= x`), withElements, 0},
		{"domain", filter("Print(x, 1..2)", "i <= x"), []string{"1  {1, 2}", "1", "1  {1, 2}", "1", "2  {1, 2}", "2", "2  {1, 2}", "2"}, 0},
		{"lazy", filter("1..2", `i <= x \/ (Show(i) /\ FALSE)`), []string{"2", "1", "2", "1", "2", "2"}, 0},
		{"unreachable", filter("1..2", `IF i <= 2 THEN i <= x ELSE Show(i)`), cardinalities, 0},
		{"mixed", pure + ` \cup ` + filter("1..2", `Show(i) /\ i <= x`), withElements, 1},
	} {
		t.Run("filter output "+tc.name, func(t *testing.T) {
			c := prepare(t, "S == "+tc.set+log, "INVARIANT Log", tc.sites)
			r := check(t, c, 0)
			if r.Count != 4 || !slices.Equal(r.Values, tc.events) {
				t.Fatal(r.Count, r.Values)
			}
		})
	}
	t.Run("filter output late edge", func(t *testing.T) {
		c := prepare(t, "S == "+pure+log+`
Edge == [][S' = S]_<<t,x>>`, "INVARIANT Log\nPROPERTY Edge", 3)
		r := check(t, c, 1)
		if r.Kind != "action" || r.Property != "Edge" || r.Trace == nil || len(r.Trace.States) != 3 || r.Trace.States[2]["x"] != "2" ||
			!slices.Equal(r.Values, []string{"1", "1", "2"}) {
			t.Fatal(r)
		}
	})
	t.Run("filter output lazy error", func(t *testing.T) {
		set := filter("1..2", `IF x=1 THEN i <= x ELSE (1 \div 0)=0`)
		r := check(t, prepare(t, "S == "+set+log, "INVARIANT Log", 1), 3)
		if r.Kind != "evaluation" || !strings.Contains(r.Message, "division by zero") || !slices.Equal(r.Values, []string{"1", "1"}) {
			t.Fatal(r)
		}
	})
	t.Run("filter output limit", func(t *testing.T) {
		payload := strings.Repeat("a", 2048)
		c := prepare(t, "S == "+pure+`
Log == \A j \in 1..5000 : PrintT(IF Cardinality(S)=1 THEN "`+payload+`" ELSE "")`, "INVARIANT Log", 1)
		r := check(t, c, 2)
		// Each encoded value includes two escaped quotes, two JSON quotes
		// and a separator. The array brackets replace the last separator.
		want := (8<<20 - 1) / (len(payload) + 7)
		if r.Cause != "output-limit" || r.Trace != nil || len(r.Values) != want {
			t.Fatal(r.Cause, len(r.Values), want)
		}
		for j, v := range r.Values {
			if v != `"`+payload+`"` {
				t.Fatalf("unexpected event %d", j)
			}
		}
	})
}
