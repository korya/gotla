package temporal

import (
	"strconv"
	"testing"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

func TestGraphBlocks(t *testing.T) {
	for _, n := range []state.ID{1023, 1024, 1025, 2047, 2048, 2049, 4095, 4096, 4097} {
		t.Run(strconv.Itoa(int(n)), func(t *testing.T) { checkGraphBlocks(t, n) })
	}
}

func checkGraphBlocks(t *testing.T, n state.ID) {
	var g Graph
	for i := state.ID(1); i <= n; i++ {
		if err := g.Record(0, i, 0, true); err != nil {
			t.Fatal(err)
		}
	}
	// Mix terminal states, self-loops and changing steps. Label adds
	// the terminal stutters after allocating the action labels.
	for i := state.ID(1); i <= n; i++ {
		if i%3 == 0 {
			continue
		}
		dst := i
		if i%3 == 1 {
			dst = i%n + 1
		}
		if err := g.Record(i, dst, state.ActionID(i), false); err != nil {
			t.Fatal(err)
		}
	}
	code := &p.Temporal{
		Predicates:     []p.StatePredicate{{}},
		Actions:        []p.FairAction{{}, {OccurrenceOnly: true}},
		RequiredOnLoop: []int{1},
	}
	e := Evaluator{
		Lookup:    func(id state.ID) (state.View, error) { return state.View{value.Word(id)}, nil },
		Predicate: func(_ p.StatePredicate, v state.View) (bool, error) { return v[0]%2 == 0, nil },
		Enabled:   func(_ p.FairAction, v state.View) (bool, error) { return v[0]%3 == 1, nil },
		Occurs: func(a p.FairAction, from, to state.View) (bool, error) {
			return from[0] != to[0] && !a.OccurrenceOnly, nil
		},
	}
	if err := g.Label(t.Context(), code, e); err != nil {
		t.Fatal(err)
	}
	for i := state.ID(1); i <= n; i++ {
		f := g.Facts(i)
		if f.True[0] != (i%2 == 0) || f.Enabled[0] != (i%3 == 1) || f.Enabled[1] {
			t.Fatalf("wrong facts at %d: %v", i, f)
		}
		s := g.Edge(i, 0)
		if s.To != i || s.Via != 0 || s.Taken[0] || !s.Taken[1] {
			t.Fatalf("wrong stutter at %d: %v", i, s)
		}
		if i%3 == 0 {
			if g.OutDegree(i) != 1 {
				t.Fatalf("unexpected successor at %d", i)
			}
			continue
		}
		step := g.Edge(i, 1)
		dst := i
		if i%3 == 1 {
			dst = i%n + 1
		}
		if g.OutDegree(i) != 2 || step.To != dst || step.Via != state.ActionID(i) || step.Taken[0] != (dst != i) || step.Taken[1] != (dst == i) {
			t.Fatalf("wrong step at %d: %v", i, step)
		}
	}

	// The monitor reads the same rows repeatedly during component search.
	// Access across a block boundary must not materialize a row.
	allocs := testing.AllocsPerRun(100, func() {
		for id := n - 1; id <= n; id++ {
			_ = g.Facts(id)
			for i := range g.OutDegree(id) {
				_ = g.Edge(id, i)
			}
		}
	})
	if allocs != 0 {
		t.Fatalf("reading the graph allocated %v times", allocs)
	}
}
