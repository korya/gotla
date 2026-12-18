package temporal

import (
	"context"
	"errors"
	"slices"
	"testing"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/state"
)

type fixture struct {
	roots []state.ID
	facts []Facts
	edges [][]Edge
}

func (f fixture) Size() int                   { return len(f.facts) }
func (f fixture) Initial() []state.ID         { return f.roots }
func (f fixture) Facts(v state.ID) Facts      { return f.facts[v-1] }
func (f fixture) OutDegree(v state.ID) int    { return len(f.edges[v-1]) }
func (f fixture) Edge(v state.ID, i int) Edge { return f.edges[v-1][i] }

// A bit denotes a source state. Each has a self-loop and at most one
// changing edge. Occurrences can only originate at enabled sources.
type action struct {
	enabled, taken int
	strong         bool
}

func actions(edges int) []action {
	var out []action
	for en := range 4 {
		for hit := range 4 {
			if hit & ^(en&edges) == 0 {
				out = append(out, action{en, hit, false}, action{en, hit, true})
			}
		}
	}
	return out
}

type tiny struct {
	edges, trigger, target int
	assume                 []action
	checked                action
	kind                   p.GoalKind
}

func (c tiny) model() (fixture, Monitor) {
	m := Monitor{Goal: p.Goal{Kind: c.kind, Trigger: 0, Target: 1, Fairness: p.Fairness{Action: len(c.assume), Strong: c.checked.strong}}}
	for j, a := range c.assume {
		m.Assumptions = append(m.Assumptions, p.Fairness{Action: j, Strong: a.strong})
	}
	g := fixture{roots: []state.ID{1}}
	for j := range 2 {
		bit := 1 << j
		f := Facts{True: []bool{c.trigger&bit != 0, c.target&bit != 0}}
		e := Edge{To: state.ID(2 - j), Via: 1}
		for _, a := range append(slices.Clone(c.assume), c.checked) {
			f.Enabled = append(f.Enabled, a.enabled&bit != 0)
			e.Taken = append(e.Taken, a.taken&bit != 0)
		}
		g.facts = append(g.facts, f)
		out := []Edge{{To: state.ID(j + 1), Taken: make([]bool, len(e.Taken))}}
		if c.edges&bit != 0 {
			out = append(out, e)
		}
		g.edges = append(g.edges, out)
	}
	return g, m
}

// A separate oracle checks the states and transitions of a repeating
// sequence directly. It uses neither product states nor acceptance sets.
func (c tiny) fails(path []state.ID, loop int) bool {
	if loop < 0 || loop >= len(path) || path[0] != 1 {
		return false
	}
	var seen, repeating, changes int
	for j, v := range path {
		if v != 1 && v != 2 {
			return false
		}
		next := loop
		if j+1 < len(path) {
			next = j + 1
		}
		bit := int(v)
		seen |= bit
		if v != path[next] && c.edges&bit == 0 {
			return false
		}
		if j >= loop {
			repeating |= bit
			if v != path[next] {
				changes |= bit
			}
		}
	}
	fair := func(a action) bool {
		if changes&a.taken != 0 {
			return true
		}
		if a.strong {
			return repeating&a.enabled == 0
		}
		return repeating & ^a.enabled != 0
	}
	for _, a := range c.assume {
		if !fair(a) {
			return false
		}
	}
	switch c.kind {
	case p.Eventually:
		return seen&c.target == 0
	case p.Recurs:
		return repeating&c.target == 0
	case p.StabilizesAfter:
		return seen&c.trigger != 0 && repeating&^c.target != 0
	case p.Stabilizes:
		return repeating&^c.target != 0
	case p.RecurringAction:
		return changes&c.checked.taken == 0
	case p.InitialEventually:
		return c.trigger&1 != 0 && seen&c.target == 0
	case p.InitialAlways:
		return c.trigger&1 != 0 && seen & ^c.target != 0
	case p.AlwaysAfter:
		future := repeating
		for i := len(path) - 1; i >= 0; i-- {
			future |= int(path[i])
			if c.trigger&int(path[i]) != 0 && future & ^c.target != 0 {
				return true
			}
		}
		return false
	case p.Fair:
		return !fair(c.checked)
	default:
		future := repeating
		for i := len(path) - 1; i >= 0; i-- {
			future |= int(path[i])
			if c.trigger&int(path[i]) != 0 && future&c.target == 0 {
				return true
			}
		}
		return false
	}
}

func (c tiny) enumerate() bool {
	for n := 1; n <= 5; n++ {
		path := make([]state.ID, n)
		path[0] = 1
		for bits := range 1 << (n - 1) {
			for j := 1; j < n; j++ {
				path[j] = 1 + state.ID((bits>>(j-1))&1)
			}
			for loop := range path {
				if c.fails(path, loop) {
					return true
				}
			}
		}
	}
	return false
}

func (c tiny) check(t *testing.T) {
	t.Helper()
	g, m := c.model()
	w, err := Check(t.Context(), g, m)
	if err != nil || (w != nil) != c.enumerate() || w != nil && !c.fails(w.States, w.Loop-1) {
		t.Fatalf("%+v: %+v %v", c, w, err)
	}
}

func TestBoundedLoops(t *testing.T) {
	counts := [2]int{}
	check := func(c tiny) {
		counts[len(c.assume)-1]++
		c.check(t)
	}
	for edges := range 4 {
		options := actions(edges)
		for _, a := range options {
			for q := range 4 {
				base := tiny{edges: edges, target: q, assume: []action{a}}
				check(base)
				for _, b := range options {
					check(tiny{edges: edges, target: q, assume: []action{a, b}})
				}
				base.kind = p.LeadsTo
				for trigger := range 4 {
					base.trigger = trigger
					check(base)
				}
			}
			for _, b := range options {
				check(tiny{edges: edges, assume: []action{a}, checked: b, kind: p.Fair})
			}
		}
	}
	if counts != [2]int{1676, 2704} {
		t.Fatal(counts)
	}
}

func TestStability(t *testing.T) {
	// Compare every two-state target and edge pattern with direct
	// enumeration, including zero, one and two fairness assumptions.
	count := 0
	check := func(c tiny) {
		c.check(t)
		count++
	}
	for edges := range 4 {
		options := actions(edges)
		for target := range 4 {
			c := tiny{edges: edges, target: target, kind: p.Stabilizes}
			check(c)
			for _, a := range options {
				c.assume = []action{a}
				check(c)
				for _, b := range options {
					c.assume = []action{a, b}
					check(c)
				}
			}
		}
	}
	if count != 2920 {
		t.Fatal(count)
	}
}

func TestStabilityWitness(t *testing.T) {
	// Only the left branch visits a false state. Only the right branch
	// takes the continuously enabled action. The loop must include both.
	m := Monitor{Goal: p.Goal{Kind: p.Stabilizes}, Assumptions: []p.Fairness{{}}}
	g := fixture{
		roots: []state.ID{1},
		facts: []Facts{
			{True: []bool{true}, Enabled: []bool{true}},
			{True: []bool{false}, Enabled: []bool{true}},
			{True: []bool{true}, Enabled: []bool{true}},
		},
		edges: [][]Edge{
			{{2, 1, []bool{false}}, {3, 2, []bool{true}}},
			{{1, 3, []bool{false}}}, {{1, 4, []bool{false}}},
		},
	}
	w, err := Check(t.Context(), g, m)
	if err != nil || w == nil {
		t.Fatal(w, err)
	}
	loop := w.States[w.Loop-1:]
	if !slices.Contains(loop, 2) || !slices.Contains(loop, 3) {
		t.Fatal(w)
	}
	// Moving the only false state into the prefix invalidates this trace.
	prefix := &Witness{States: []state.ID{1, 2, 1, 3}, Edges: []int{0, 0, 1, 0}, Loop: 3}
	if !errors.Is(validate(t.Context(), g, m, prefix), invalid) {
		t.Fatal("accepted a true suffix")
	}
	// Strong fairness can remove the sole false state and leave a fair
	// all-true subcycle. Recompute the stability requirement on retry.
	m.Assumptions[0].Strong = true
	g.facts[0].Enabled[0], g.facts[2].Enabled[0] = false, false
	g.edges[0][1].Taken[0] = false
	if w, err := Check(t.Context(), g, m); err != nil || w != nil {
		t.Fatal(w, err)
	}
}

func TestTemporalPatterns(t *testing.T) {
	for edges := range 4 {
		for _, a := range actions(edges) {
			for q := range 4 {
				c := tiny{edges: edges, target: q, assume: []action{a}, kind: p.Recurs}
				c.check(t)
				c.kind = p.RecurringAction
				c.checked = action{taken: q}
				c.check(t)
				for _, kind := range []p.GoalKind{p.InitialAlways, p.InitialEventually, p.AlwaysAfter, p.StabilizesAfter} {
					c.kind = kind
					for trigger := range 4 {
						c.trigger = trigger
						c.check(t)
					}
				}
			}
		}
	}
}

func TestWitness(t *testing.T) {
	ctx := t.Context()
	m := Monitor{Assumptions: []p.Fairness{{Action: 0}, {Action: 1}}}
	f := Facts{True: []bool{false}, Enabled: []bool{true, true}}
	g := fixture{roots: []state.ID{1}, facts: []Facts{f, f, f},
		edges: [][]Edge{
			{{2, 1, []bool{true, false}}, {3, 2, []bool{false, true}}},
			{{1, 3, []bool{false, false}}}, {{1, 4, []bool{false, false}}},
		}}
	w, err := Check(ctx, g, m)
	if err != nil || w == nil || len(w.States)-w.Loop+1 != 4 {
		t.Fatal(w, err)
	}
	w.Edges[len(w.Edges)-1] = 99
	if !errors.Is(validate(ctx, g, m, w), invalid) {
		t.Fatal("bad closing action")
	}
	if validate(ctx, g, m, &Witness{[]state.ID{1, 2}, []int{0, 0}, 1}) == nil {
		t.Fatal("missing the second mark")
	}
	if w, err = Check(ctx, fixture{}, m); w != nil || err != nil {
		t.Fatal(w, err)
	}
	// An isolated graph supplied without stuttering has no infinite behavior.
	g.edges = [][]Edge{nil, nil, nil}
	if w, err = Check(ctx, g, Monitor{}); w != nil || err != nil {
		t.Fatal(w, err)
	}
	// Both paths reach vertex 3. Only the longer one visits the trigger.
	g.edges = [][]Edge{{{To: 3, Via: 1}, {To: 2, Via: 2}}, {{To: 3, Via: 3}}, {{To: 3}}}
	for j := range g.facts {
		g.facts[j].True = []bool{j == 1, false}
	}
	m = Monitor{Goal: p.Goal{Kind: p.LeadsTo, Target: 1}}
	w, err = Check(ctx, g, m)
	if err != nil || w == nil || !slices.Equal(w.States, []state.ID{1, 2, 3}) || w.Loop != 3 {
		t.Fatal(w, err)
	}
	g.facts[2].True[1] = true
	if validate(ctx, g, m, w) == nil {
		t.Fatal("obligation discharged")
	}
	cancelCtx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err = Check(cancelCtx, g, m); err != context.Canceled {
		t.Fatal(err)
	}
	if _, err = (&product{g: g}).walk(cancelCtx, []link{{from: 1}}, nil); err != context.Canceled {
		t.Fatal(err)
	}
}

func TestStrongRefinement(t *testing.T) {
	// Twenty independent strong assumptions need no subset enumeration.
	// A single enabled state with no occurrence rules out the only loop.
	g := fixture{roots: []state.ID{1}, facts: []Facts{{True: []bool{false}, Enabled: make([]bool, 20)}}, edges: [][]Edge{{{To: 1, Taken: make([]bool, 20)}}}}
	m := Monitor{}
	for i := range 20 {
		m.Assumptions = append(m.Assumptions, p.Fairness{Action: i, Strong: true})
		g.facts[0].Enabled[i] = true
	}
	x, err := prepare(t.Context(), g, m)
	if err != nil {
		t.Fatal(err)
	}
	if w, err := x.components(t.Context()); err != nil || w != nil || !x.retry || !x.excluded[1] {
		t.Fatal(w, err)
	}
	if w, err := Check(t.Context(), g, m); err != nil || w != nil {
		t.Fatal(w, err)
	}
	clear(g.facts[0].Enabled)
	if w, err := Check(t.Context(), g, m); err != nil || w == nil || w.Loop != 1 {
		t.Fatal(w, err)
	}
}

type interruptedGraph struct {
	fixture
	stop context.CancelFunc
}

func (g interruptedGraph) OutDegree(v state.ID) int { g.stop(); return g.fixture.OutDegree(v) }

func TestInterruptedAnalysis(t *testing.T) {
	g := ring(32, 2)
	x, err := prepare(t.Context(), g, Monitor{})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	x.g = interruptedGraph{g, cancel}
	if w, err := x.components(ctx); w != nil || err != context.Canceled {
		t.Fatal(w, err)
	}
	ctx, cancel = context.WithCancel(t.Context())
	defer cancel()
	x.g = interruptedGraph{g, cancel}
	member := make([]bool, 33)
	for j := range member {
		member[j] = true
	}
	if w, err := x.walk(ctx, []link{{1, 0}}, member); w != nil || err != context.Canceled {
		t.Fatal(w, err)
	}
}

func TestSuffixAction(t *testing.T) {
	f := Facts{True: []bool{false}}
	g := fixture{roots: []state.ID{1}, facts: []Facts{f, f},
		edges: [][]Edge{
			{{To: 2, Via: 1, Taken: []bool{false}}},
			{{To: 1, Via: 2, Taken: []bool{false}}, {To: 2, Taken: []bool{true}}},
		}}
	m := Monitor{RequiredOnLoop: []int{0}}
	w, err := Check(t.Context(), g, m)
	if err != nil || w == nil || w.Loop != 2 || !slices.Equal(w.States, []state.ID{1, 2}) {
		t.Fatal(w, err)
	}
	w.Loop = 1
	w.Edges[1] = 0
	if !errors.Is(validate(t.Context(), g, m, w), invalid) {
		t.Fatal("accepted a forbidden closing edge")
	}
	g.edges[1] = g.edges[1][:1]
	if w, err = Check(t.Context(), g, m); err != nil || w != nil {
		t.Fatal(w, err)
	}
}

func TestAlternativeWitness(t *testing.T) {
	// The trigger occurs once. Each branch supplies only one of two
	// required failures. A valid loop must visit both branches.
	m := Monitor{Goal: p.Goal{Kind: p.SomeStabilizes, Alternatives: 2, Trigger: 0, Target: 1}}
	g := fixture{roots: []state.ID{1}, facts: []Facts{
		{True: []bool{true, true, true, true}},
		{True: []bool{false, false, true, true}},
		{True: []bool{true, true, false, false}},
	}, edges: [][]Edge{{{To: 2}, {To: 3}}, {{To: 1}}, {{To: 1}}}}
	w, err := Check(t.Context(), g, m)
	if err != nil || w == nil || !slices.Contains(w.States[w.Loop-1:], 2) || !slices.Contains(w.States[w.Loop-1:], 3) {
		t.Fatal(w, err)
	}
	for _, i := range []int{0, 1} {
		if err := validate(t.Context(), g, m, &Witness{States: []state.ID{1, state.ID(2 + i)}, Edges: []int{i, 0}, Loop: 1}); !errors.Is(err, invalid) {
			t.Fatal("accepted partial loop")
		}
	}
	g.facts[0].True[0] = false
	if w, err := Check(t.Context(), g, m); err != nil || w != nil {
		t.Fatal("combined different trigger states", w, err)
	}
}
