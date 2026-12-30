package temporal

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"testing"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

func TestGraph(t *testing.T) {
	var g Graph
	for _, err := range []error{g.Record(0, 1, 0, true), g.Record(0, 1, 0, false), g.Record(0, 2, 0, true), g.Record(1, 3, 1, true), g.Record(1, 3, 2, false), g.Record(1, 1, 3, false), g.Record(3, 1, 4, false)} {
		if err != nil {
			t.Fatal(err)
		}
	}
	if !slices.Equal(g.Initial(), []state.ID{1, 2}) || g.Size() != 3 {
		t.Fatal(g)
	}
	if g.Record(1, 2, 1, false) == nil || g.Record(0, 5, 0, true) == nil {
		t.Fatal("invalid recorder ordering")
	}
	spec := &p.Temporal{Predicates: []p.StatePredicate{{Expr: 3}}, Actions: []p.FairAction{{Occurs: 2}}}
	row := state.View{0}
	calls := 0
	e := Evaluator{
		Lookup:    func(id state.ID) (state.View, error) { row[0] = value.Word(id); return row, nil },
		Predicate: func(test p.StatePredicate, v state.View) (bool, error) { return test.Expr == 3 && v[0] == 2, nil },
		Enabled:   func(a p.FairAction, v state.View) (bool, error) { return v[0] == 1, nil },
		Occurs: func(act p.FairAction, a, b state.View) (bool, error) {
			calls++
			return act.Occurs == 2 && a[0] == 1 && b[0] == 3, nil
		},
	}
	if err := g.Label(t.Context(), spec, e); err != nil {
		t.Fatal(err)
	}
	if !g.Facts(1).Enabled[0] || !g.Facts(2).True[0] || calls != 3 || g.OutDegree(1) != 4 || g.OutDegree(2) != 1 || g.Edge(2, 0).To != 2 || !g.Edge(1, 1).Taken[0] || g.Edge(3, 1).Taken[0] {
		t.Fatal(g, calls)
	}
	ctx, cancel := context.WithCancel(t.Context())
	e.Lookup = func(state.ID) (state.View, error) { cancel(); return row, nil }
	if err := g.Label(ctx, spec, e); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func ring(n, degree int) fixture {
	g := fixture{roots: []state.ID{1}, edges: make([][]Edge, n), facts: make([]Facts, n)}
	for j := range n {
		g.facts[j] = Facts{True: []bool{false}, Enabled: []bool{true}}
		for d := 1; d <= degree; d++ {
			g.edges[j] = append(g.edges[j], Edge{To: state.ID(1 + (j+d)%n), Via: 1, Taken: []bool{j == 0}})
		}
	}
	return g
}
func BenchmarkMonitor(b *testing.B) {
	g := ring(512, 2)
	for b.Loop() {
		x, err := prepare(b.Context(), g, Monitor{})
		if err != nil || x.pending[512].from == 0 {
			b.Fatal(err)
		}
	}
}
func BenchmarkRecurrence(b *testing.B) {
	g := ring(512, 2)
	// Each cycle of changing steps must visit a target. Weak fairness
	// rules out infinite stutters between targets.
	for j := range g.facts {
		g.facts[j].True[0] = j%32 < 2
		for i := range g.edges[j] {
			g.edges[j][i].Taken[0] = true
		}
		g.edges[j] = append(g.edges[j], Edge{To: state.ID(j + 1), Taken: []bool{false}})
	}
	m := Monitor{Goal: p.Goal{Kind: p.Recurs}, Assumptions: []p.Fairness{{}}}
	b.ReportAllocs()
	for b.Loop() {
		if w, err := Check(b.Context(), g, m); err != nil || w != nil {
			b.Fatal(w, err)
		}
	}
}
func BenchmarkStability(b *testing.B) {
	g := ring(512, 1)
	// A fair loop must take the edge at state 1 and visit the single
	// false state halfway around the ring.
	for j := range g.facts {
		g.facts[j].True[0] = j != 256
	}
	m := Monitor{Goal: p.Goal{Kind: p.Stabilizes}, Assumptions: []p.Fairness{{}}}
	b.ReportAllocs()
	for b.Loop() {
		if w, err := Check(b.Context(), g, m); err != nil || w == nil || len(w.States)-w.Loop+1 != 512 {
			b.Fatal(w, err)
		}
	}
}

func BenchmarkComponents(b *testing.B) {
	for name, d := range map[string]int{"sparse": 1, "dense": 64} {
		b.Run(name, func(b *testing.B) {
			g := ring(512, d)
			for j := range g.edges[0] {
				g.edges[0][j].Taken[0] = false
			}
			x, err := prepare(b.Context(), g, Monitor{Assumptions: []p.Fairness{{Action: 0}}})
			if err != nil || x.pending[512].from == 0 {
				b.Fatal(err)
			}
			for b.Loop() {
				if w, err := x.components(b.Context()); w != nil || err != nil {
					b.Fatal(w, err)
				}
			}
			b.ReportMetric(float64(512*d), "edges/op")
		})
	}
}
func BenchmarkWalk(b *testing.B) {
	g := ring(512, 1)
	x, err := prepare(b.Context(), g, Monitor{})
	if err != nil {
		b.Fatal(err)
	}
	mark := []link{{1, 0}}
	member := make([]bool, 513)
	for i := range member {
		member[i] = true
	}
	for b.Loop() {
		if w, err := x.walk(b.Context(), mark, member); err != nil || len(w.States) != 512 {
			b.Fatal(err)
		}
	}
}

func BenchmarkTinyRecord(b *testing.B)  { benchmarkRing(b, 1) }
func BenchmarkRecord(b *testing.B)      { benchmarkRing(b, 512) }
func BenchmarkBlockRecord(b *testing.B) { benchmarkRing(b, 4097) }

func benchmarkRing(b *testing.B, n state.ID) {
	for b.Loop() {
		var g Graph
		if err := g.Record(0, 1, 0, true); err != nil {
			b.Fatal(err)
		}
		for j := state.ID(1); j <= n; j++ {
			if err := g.Record(j, j%n+1, 1, j != n); err != nil {
				b.Fatal(err)
			}
		}
		if g.Size() != int(n) || g.edges.Len() != 2*int(n) {
			b.Fatal(g.Size())
		}
	}
}

func BenchmarkLabel(b *testing.B) { benchmarkLabel(b, false, nil) }

func BenchmarkFullNextLabel(b *testing.B) { benchmarkLabel(b, true, nil) }

func BenchmarkBatchLabel(b *testing.B) { benchmarkLabel(b, false, &testBatch{}) }

func benchmarkLabel(b *testing.B, fullNext bool, batch EdgeBatch) {
	var g Graph
	if err := g.Record(0, 1, 0, true); err != nil {
		b.Fatal(err)
	}
	for j := state.ID(1); j <= 512; j++ {
		if err := g.Record(j, j%512+1, 1, j != 512); err != nil {
			b.Fatal(err)
		}
	}
	row := state.View{0}
	spec := &p.Temporal{Actions: []p.FairAction{{FullNext: fullNext}}}
	e := Evaluator{Batch: batch, Lookup: func(id state.ID) (state.View, error) { row[0] = value.Word(id); return row, nil }, Enabled: func(p.FairAction, state.View) (bool, error) { return true, nil }, Occurs: func(_ p.FairAction, a, b state.View) (bool, error) { return a[0] != b[0], nil }}
	for b.Loop() {
		if err := g.Label(b.Context(), spec, e); err != nil || !g.Edge(512, 1).Taken[0] {
			b.Fatal(err)
		}
	}
}

func TestFairLabelLimit(t *testing.T) {
	var g Graph
	for _, err := range []error{g.Record(0, 1, 0, true), g.Record(1, 2, 1, true), g.Record(1, 1, 2, false)} {
		if err != nil {
			t.Fatal(err)
		}
	}
	a := []p.FairAction{{Domain: &p.TemporalDomain{}}, {}, {Domain: &p.TemporalDomain{}}}
	spec := &p.Temporal{Actions: a}
	if g.checkLabels(spec, 12) != nil || g.checkLabels(spec, 11) == nil || g.checkLabels(&p.Temporal{Actions: a[1:2]}, 0) != nil {
		t.Fatal("expected two extra columns at six bytes each")
	}
	spec.Predicates = []p.StatePredicate{{Domain: a[0].Domain}, {}}
	if g.checkLabels(spec, 14) != nil || g.checkLabels(spec, 13) == nil || g.checkLabels(spec, 1) == nil {
		t.Fatal("quantified predicates and actions must share a budget")
	}
}

func BenchmarkFairGraph(b *testing.B) {
	for _, n := range []int{1, 8, 65} {
		var g Graph
		if err := g.Record(0, 1, 0, true); err != nil {
			b.Fatal(err)
		}
		for i := state.ID(1); i <= 512; i++ {
			if err := g.Record(i, i%512+1, 1, i != 512); err != nil {
				b.Fatal(err)
			}
		}
		t := &p.Temporal{Predicates: []p.StatePredicate{{Expr: 0}}}
		var m Monitor
		for i := range n {
			t.Actions = append(t.Actions, p.FairAction{Domain: &p.TemporalDomain{}})
			m.Assumptions = append(m.Assumptions, p.Fairness{Action: i})
		}
		row := state.View{0}
		e := Evaluator{
			Lookup:    func(id state.ID) (state.View, error) { row[0] = value.Word(id); return row, nil },
			Predicate: func(p.StatePredicate, state.View) (bool, error) { return false, nil },
			Enabled:   func(p.FairAction, state.View) (bool, error) { return true, nil },
			Occurs:    func(_ p.FairAction, a, b state.View) (bool, error) { return a[0] != b[0], nil },
		}
		if err := g.Label(b.Context(), t, e); err != nil {
			b.Fatal(err)
		}
		b.Run("label/"+strconv.Itoa(n), func(b *testing.B) {
			for b.Loop() {
				if err := g.Label(b.Context(), t, e); err != nil {
					b.Fatal(err)
				}
			}
		})
		b.Run("monitor/"+strconv.Itoa(n), func(b *testing.B) {
			for b.Loop() {
				if w, err := Check(b.Context(), &g, m); err != nil || w == nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// Parallel concrete edges share a projected destination. Only the last
// occurrence satisfies fairness, even when the row spans several blocks.
func TestProjectedEdges(t *testing.T) {
	// The synthetic stutter precedes the n explicit edges in storage.
	for _, n := range []int{2, 1022, 1023, 1024, 1025, 2046, 2047, 2048, 2049, 4094, 4095, 4096, 4097} {
		t.Run(strconv.Itoa(n), func(t *testing.T) {
			var g Graph
			if err := g.Record(0, 1, 0, true); err != nil {
				t.Fatal(err)
			}
			for j := 1; j <= n; j++ {
				target := value.Word(4)
				if j == n {
					target = 8
				}
				if err := g.RecordView(1, 1, state.ActionID(j), false, state.View{target}); err != nil {
					t.Fatal(err)
				}
			}
			code := &p.Temporal{Predicates: []p.StatePredicate{{}}, Actions: []p.FairAction{{}}}
			ev := Evaluator{
				Lookup:    func(state.ID) (state.View, error) { return state.View{0}, nil },
				Enabled:   func(p.FairAction, state.View) (bool, error) { return true, nil },
				Occurs:    func(_ p.FairAction, from, to state.View) (bool, error) { return from[0] == 0 && to[0] == 8, nil },
				Predicate: func(p.StatePredicate, state.View) (bool, error) { return false, nil },
			}
			if err := g.Label(t.Context(), code, ev); err != nil {
				t.Fatal(err)
			}
			m := Monitor{Assumptions: []p.Fairness{{}}}
			w, err := Check(t.Context(), &g, m)
			if err != nil || w == nil || len(w.Edges) != 1 || w.Edges[0] != n {
				t.Fatal(w, err)
			}
			acts, targets := g.Transitions(w)
			if acts[0] != state.ActionID(n) || targets[0][0] != 8 {
				t.Fatal(acts, targets)
			}
			w.Edges[0]--
			if !errors.Is(validate(t.Context(), &g, m, w), invalid) {
				t.Fatal("accepted the wrong transition")
			}
		})
	}
	m := Monitor{Assumptions: []p.Fairness{{}}}
	// The same self-loop can be necessary even in a larger component.
	f := Facts{True: []bool{false}, Enabled: []bool{true}}
	other := fixture{roots: []state.ID{1}, facts: []Facts{f, f}, edges: [][]Edge{
		{{1, 1, []bool{true}}, {2, 1, []bool{false}}}, {{1, 1, []bool{false}}},
	}}
	if w, err := Check(t.Context(), other, m); err != nil || w == nil {
		t.Fatal(w, err)
	}
}

func BenchmarkViewRecord(b *testing.B) {
	target := state.View{4}
	for b.Loop() {
		var g Graph
		if err := g.Record(0, 1, 0, true); err != nil {
			b.Fatal(err)
		}
		for range 512 {
			if err := g.RecordView(1, 1, 1, false, target); err != nil {
				b.Fatal(err)
			}
		}
		if len(g.targets) != 512 {
			b.Fatal(len(g.targets))
		}
	}
}

func TestFullNextLabels(t *testing.T) {
	// The first state can move. The second admits only a self-loop.
	// The last has no admitted successors but can move outside the graph.
	var g Graph
	for _, err := range []error{g.Record(0, 1, 0, true), g.Record(1, 2, 1, true), g.Record(1, 1, 2, false), g.Record(1, 3, 3, true), g.Record(2, 2, 1, false)} {
		if err != nil {
			t.Fatal(err)
		}
	}
	spec := &p.Temporal{Actions: []p.FairAction{{FullNext: true}, {}}}
	var probes, occurrences int
	e := Evaluator{
		Lookup: func(id state.ID) (state.View, error) { return state.View{value.Int(int(id))}, nil },
		Enabled: func(a p.FairAction, row state.View) (bool, error) {
			if a.FullNext {
				probes++
				if row[0] == value.Int(1) {
					t.Fatal("repeated enabling search")
				}
			}
			return row[0] != value.Int(2), nil
		},
		Occurs: func(a p.FairAction, from, to state.View) (bool, error) {
			if a.FullNext {
				t.Fatal("reevaluated generated step")
			}
			occurrences++
			return to[0] == value.Int(3), nil
		},
	}
	if err := g.Label(t.Context(), spec, e); err != nil {
		t.Fatal(err)
	}
	if probes != 2 || occurrences != 2 || !g.Facts(1).Enabled[0] || g.Facts(2).Enabled[0] || !g.Facts(3).Enabled[0] {
		t.Fatal(probes, occurrences)
	}
	for k, want := range [][]bool{{false, false}, {true, false}, {false, false}, {true, true}} {
		if got := g.Edge(1, k).Taken; !slices.Equal(got, want) {
			t.Fatal(k, got)
		}
	}
	if g.Edge(2, 1).Taken[0] || g.Edge(3, 0).Taken[0] {
		t.Fatal("stutter changed the subscript")
	}
}

// Use the same source buffer for every lookup, including destinations.
type testBatch struct {
	from                state.View
	begins, ends, calls int
	err                 error
	cancel              context.CancelFunc
}

func (b *testBatch) Begin(from state.View) {
	b.from = from
	b.begins++
	if b.cancel != nil {
		b.cancel()
	}
}
func (b *testBatch) End() { b.from = nil; b.ends++ }
func (b *testBatch) Check(index int, a p.FairAction, to state.View) (bool, error) {
	b.calls++
	if a.Occurs != index {
		return false, errors.New("wrong action index")
	}
	return b.from[0] != to[0], b.err
}

func TestEdgeBatches(t *testing.T) {
	var g Graph
	for _, err := range []error{g.Record(0, 1, 0, true), g.Record(1, 2, 1, true), g.Record(1, 1, 2, false), g.Record(2, 1, 1, false)} {
		if err != nil {
			t.Fatal(err)
		}
	}
	spec := &p.Temporal{Actions: []p.FairAction{{FullNext: true}, {Occurs: 1, OccurrenceOnly: true}, {Occurs: 2}}, RequiredOnLoop: []int{1}}
	row := state.View{0}
	e := Evaluator{
		Lookup:  func(id state.ID) (state.View, error) { row[0] = value.Word(id); return row, nil },
		Enabled: func(p.FairAction, state.View) (bool, error) { return true, nil },
		Occurs:  func(_ p.FairAction, from, to state.View) (bool, error) { return from[0] != to[0], nil },
	}
	if err := g.Label(t.Context(), spec, e); err != nil {
		t.Fatal(err)
	}
	facts, taken := g.facts.data, g.taken.data
	b := &testBatch{}
	e.Batch = b
	e.Occurs = nil
	if err := g.Label(t.Context(), spec, e); err != nil || b.begins != 2 || b.ends != 2 || b.calls != 4 || b.from != nil || !slices.Equal(facts, g.facts.data) || !slices.Equal(taken, g.taken.data) {
		t.Fatal(err, b, g.facts, g.taken)
	}
	for _, where := range []string{"lookup", "occurrence", "cancellation"} {
		t.Run(where, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			want := errors.New(where)
			batch := &testBatch{}
			callbacks := e
			callbacks.Batch = batch
			switch where {
			case "lookup":
				callbacks.Lookup = func(id state.ID) (state.View, error) {
					if id == 2 {
						return nil, want
					}
					return e.Lookup(id)
				}
			case "occurrence":
				batch.err = want
			case "cancellation":
				batch.cancel = cancel
				want = context.Canceled
			}
			if err := g.Label(ctx, spec, callbacks); !errors.Is(err, want) || batch.begins != 1 || batch.ends != 1 || batch.from != nil {
				t.Fatal(err, batch)
			}
		})
	}
}

type testLabels struct {
	testBatch
	stateErr error
}

func (*testLabels) PrepareLabels(*p.Temporal, int) bool { return true }
func (b *testLabels) LabelState(row state.View, truth, enabled []bool) error {
	for i := range truth {
		truth[i] = row[0] == 1
	}
	enabled[0] = true
	return b.stateErr
}
func (b *testLabels) LabelEdge(to state.View, taken []bool) error {
	b.calls++
	taken[0] = b.from[0] != to[0]
	return b.err
}

func TestLabelBatch(t *testing.T) {
	var g Graph
	for _, err := range []error{g.Record(0, 1, 0, true), g.Record(1, 1, 1, false), g.Record(1, 2, 2, true)} {
		if err != nil {
			t.Fatal(err)
		}
	}
	spec := &p.Temporal{Actions: []p.FairAction{{}}, Predicates: []p.StatePredicate{{}}}
	row := state.View{0}
	b := new(testLabels)
	e := Evaluator{Batch: b, Lookup: func(id state.ID) (state.View, error) { row[0] = value.Word(id); return row, nil }}
	if err := g.Label(t.Context(), spec, e); err != nil {
		t.Fatal(err)
	}
	if b.calls != 1 || b.from != nil || !g.Facts(1).True[0] || g.Facts(2).True[0] || !g.Facts(2).Enabled[0] ||
		g.Edge(1, 0).Taken[0] || g.Edge(1, 1).Taken[0] || !g.Edge(1, 2).Taken[0] || g.Edge(2, 0).Taken[0] {
		t.Fatal("unexpected labels or borrowed source", g.facts, g.taken, b)
	}
	b.stateErr = errors.New("state")
	if err := g.Label(t.Context(), spec, e); err != b.stateErr || b.calls != 1 {
		t.Fatal(err, b)
	}
	b.stateErr = nil
	b.err = errors.New("edge")
	if err := g.Label(t.Context(), spec, e); err != b.err || b.calls != 2 || b.from != nil || b.begins != b.ends {
		t.Fatal(err, b)
	}
}
func BenchmarkLabelBatch(b *testing.B) { benchmarkLabel(b, false, new(testLabels)) }

func TestRenderingSelfEdge(t *testing.T) {
	var g Graph
	if err := g.Record(0, 1, 0, true); err != nil {
		t.Fatal(err)
	}
	if err := g.Record(1, 1, 1, false); err != nil {
		t.Fatal(err)
	}
	calls := 0
	spec := &p.Temporal{Actions: []p.FairAction{{}}}
	err := g.Label(t.Context(), spec, Evaluator{
		DirectSelf: true,
		Lookup:     func(id state.ID) (state.View, error) { return state.View{value.Int(int(id))}, nil },
		Enabled:    func(p.FairAction, state.View) (bool, error) { return true, nil },
		Occurs: func(_ p.FairAction, from, to state.View) (bool, error) {
			calls++
			if from[0] != value.Int(1) || to[0] != from[0] {
				t.Fatal(from, to)
			}
			return true, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if calls != 1 || g.Edge(1, 0).Taken[0] || !g.Edge(1, 1).Taken[0] {
		t.Fatal("only the explicit self-edge should reach the evaluator", calls)
	}
}
