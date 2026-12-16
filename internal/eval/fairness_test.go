package eval

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

// The bound value determines the successor. From 1 only the second
// participant is enabled and only it can take the edge to 2.
func fairFixture(n int) *p.Program {
	d := &p.TemporalDomain{At: source.Location{File: "Fair.tla", Line: 7}, Groups: []int{0}, Slots: []int{0}}
	return &p.Program{TemporalDomains: []*p.TemporalDomain{d}, Composite: true, Locations: make([]source.Location, 6), Variables: []string{"x"}, Locals: 1,
		Code:   []p.Instr{{Value: value.Int(1)}, {Value: value.Int(n)}, {Op: p.Range, A: 0, B: 1}, {Op: p.Local}, {Op: p.After}, {Op: p.Equal, A: 3, B: 4}},
		Flow:   []p.Instr{{Op: p.Bind, B: 3}, {Op: p.TestEnabled}},
		Bounds: []p.Bound{{Domain: 2, Slots: d.Slots}},
		Temporal: &p.Temporal{Predicates: []p.StatePredicate{{}}, Actions: []p.FairAction{{Domain: d, Occurs: 5, Changed: []int{0}}, {}},
			Assumptions: []p.Fairness{{Strong: true}, {Action: 1}},
			Goals:       []p.Goal{{Name: "Goal"}}}}
}

func TestFairExpansion(t *testing.T) {
	c := fairFixture(2)
	w := New(c)
	w.locals[0] = value.Int(9)
	for _, tc := range []struct {
		work, instances int
		cause           string
	}{{4, 2, "expansion"}, {5, 1, "action"}, {5, 2, ""}} {
		run, err := w.prepareTemporal(c, temporalBudget{work: tc.work, instances: tc.instances})
		if w.locals[0] != value.Int(9) || w.Pool.Mark() != 0 {
			t.Fatal("leaked binding")
		}
		if tc.cause != "" {
			var e *source.Error
			if !errors.As(err, &e) || e.Location.Line != 7 || e.Kind != "unsupported" || !strings.Contains(e.Message, tc.cause) {
				t.Fatal(tc, err)
			}
			continue
		}
		if err != nil || run == c || len(run.Temporal.Actions) != 3 || len(c.Temporal.Actions) != 2 || c.Temporal.Actions[0].Values != nil {
			t.Fatal(err)
		}
		for _, i := range []int{0, 1, 0, 1} {
			a := run.Temporal.Actions[i]
			if run.Temporal.Assumptions[i] != (p.Fairness{Action: i, Strong: true}) || run.Temporal.Assumptions[2].Action != 2 {
				t.Fatal(run.Temporal)
			}
			from, to := state.View{value.Int(1)}, state.View{value.Int(2)}
			enabled, e := w.Enabled(a, from)
			taken, f := w.Occurs(a, from, to)
			if e != nil || f != nil || enabled != (i == 1) || taken != enabled || w.locals[0] != value.Int(9) {
				t.Fatal(i, enabled, taken, e, f)
			}
		}
	}
	c.Bounds[0].Tuple = true
	if _, err := w.PrepareTemporal(c); err == nil || w.locals[0] != value.Int(9) {
		t.Fatal("invalid tuple", err)
	}
	c.Bounds[0].Tuple = false
	c.Temporal = nil
	if run, err := w.prepareTemporal(c, temporalBudget{work: 3, instances: 2}); err != nil || run != c || run.Temporal != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	w.Context = ctx
	if _, err := w.PrepareTemporal(c); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestTemporalBindings(t *testing.T) {
	c := fairFixture(2)
	d := c.TemporalDomains[0]
	c.Temporal.Assumptions = nil
	c.Temporal.Actions = nil
	c.Code[4] = p.Instr{Op: p.Current}
	c.Temporal.Predicates = []p.StatePredicate{{Domain: d, Expr: 5}, {Domain: d, Expr: 5}}
	c.Temporal.Goals = []p.Goal{{Domain: d, Kind: p.LeadsTo, Target: 1}}
	w := New(c)
	w.locals[0] = value.Int(9)
	run, err := w.PrepareTemporal(c)
	if err != nil || len(run.Temporal.Goals) != 2 || len(run.Temporal.Predicates) != 4 || c.Temporal.Predicates[0].Values != nil {
		t.Fatal(err)
	}
	for j, g := range run.Temporal.Goals {
		if g.Trigger != 2*j || g.Target != 2*j+1 {
			t.Fatal(g)
		}
		for _, id := range []int{g.Trigger, g.Target} {
			ok, err := w.TemporalPredicate(run.Temporal.Predicates[id], state.View{value.Int(1)})
			if err != nil || ok != (j == 0) || w.locals[0] != value.Int(9) {
				t.Fatal(g, id, ok, err)
			}
		}
	}
	bad := run.Temporal.Predicates[0]
	bad.Expr = 3 // A number is not a predicate.
	if _, err := w.TemporalPredicate(bad, nil); err == nil || w.locals[0] != value.Int(9) {
		t.Fatal("binding leaked after evaluation failure", err)
	}
}

func TestFairRetention(t *testing.T) {
	c := fairFixture(3)
	c.Args = []int{2}
	c.Code = append(c.Code, p.Instr{Op: p.Set, A: 0, B: 1})
	c.Bounds[0].Domain = 6 // {1..3}
	w := New(c)
	if _, err := w.prepareTemporal(c, temporalBudget{work: 5, instances: 1}); err == nil || !strings.Contains(err.Error(), "expansion") {
		t.Fatal(err)
	}
	run, err := w.prepareTemporal(c, temporalBudget{work: 6, instances: 1})
	if err != nil {
		t.Fatal(err)
	}
	x := run.Temporal.Actions[0].Values[0]
	if x.Temporary() || len(w.Pool.Items(x)) != 3 || w.Pool.Mark() != 0 {
		t.Fatal(x)
	}
}

func BenchmarkFairExpansion(b *testing.B) {
	for _, n := range []int{1, 8, 65} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			c := fairFixture(n)
			w := New(c)
			b.ReportAllocs()
			for b.Loop() {
				if x, err := w.PrepareTemporal(c); err != nil || len(x.Temporal.Actions) != n+1 {
					b.Fatal(err)
				}
			}
		})
	}
}
