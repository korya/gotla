package temporal

import (
	"context"
	"errors"
	"testing"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

// Compare each successful proof with the ordinary monitor on the four
// concrete states. Each orbit has two interchangeable members. Goals and
// enabledness vary independently, even between members of the same orbit.
func TestProgress(t *testing.T) {
	spec := &p.Temporal{
		Goals: []p.Goal{{}}, Predicates: []p.StatePredicate{{}},
		Assumptions: []p.Fairness{{}}, Actions: []p.FairAction{{}},
	}
	images := func(id state.ID, visit func(state.View) error) error {
		for j := range 2 {
			if err := visit(state.View{value.Word(2*(int(id)-1) + j)}); err != nil {
				return err
			}
		}
		return nil
	}
	proofs := 0
	for shape := range 4 {
		var rank Progress
		for id := state.ID(1); id <= 2; id++ {
			if err := rank.Record(id-1, id, 1, true); err != nil {
				t.Fatal(err)
			}
			if shape&(1<<(id-1)) != 0 {
				if err := rank.Record(id, id, 1, false); err != nil {
					t.Fatal(err)
				}
			}
		}
		if !errors.Is(rank.Record(2, 1, 1, false), ErrConcrete) {
			t.Fatal("back edge accepted")
		}
		for truth := range 16 {
			for enabled := range 16 {
				g := fixture{roots: []state.ID{1, 2}}
				for i := range 4 {
					on := enabled&(1<<i) != 0
					g.facts = append(g.facts, Facts{True: []bool{truth&(1<<i) != 0}, Enabled: []bool{on}})
					edges := []Edge{{To: state.ID(i + 1), Taken: []bool{false}}}
					if i < 2 {
						edges = append(edges, Edge{To: state.ID(i + 3), Taken: []bool{on}})
					}
					if shape&(1<<(i/2)) != 0 {
						edges = append(edges, Edge{To: state.ID((i ^ 1) + 1), Taken: []bool{on}})
					}
					g.edges = append(g.edges, edges)
				}
				e := Evaluator{
					Predicate: func(_ p.StatePredicate, v state.View) (bool, error) { return g.facts[v[0]].True[0], nil },
					Enabled:   func(_ p.FairAction, v state.View) (bool, error) { return g.facts[v[0]].Enabled[0], nil },
				}
				for _, kind := range []p.GoalKind{p.Eventually, p.Recurs, p.Stabilizes} {
					spec.Goals[0].Kind = kind
					for _, strong := range []bool{false, true} {
						spec.Assumptions[0].Strong = strong
						err := rank.Prove(t.Context(), spec, images, e)
						if errors.Is(err, ErrConcrete) {
							continue
						}
						proofs++
						w, monitorErr := Check(t.Context(), g, Monitor{Goal: spec.Goals[0], Assumptions: spec.Assumptions})
						if err != nil || monitorErr != nil || w != nil {
							t.Fatalf("shape %d truth %d enabled %d kind %d strong %v: %v %v %v", shape, truth, enabled, kind, strong, err, monitorErr, w)
						}
					}
				}
			}
		}
	}
	// Per orbit there are 3 valid (truth,enabled) pairs per member
	// without internal edges and 2 with them. Two independent orbits,
	// three goals and two strengths give 6*(3²+2²)² successful proofs.
	if proofs != 1014 {
		t.Fatalf("proved %d combinations", proofs)
	}
}

func TestProgressErrors(t *testing.T) {
	spec := &p.Temporal{Goals: []p.Goal{{}}, Predicates: []p.StatePredicate{{}}, Actions: []p.FairAction{{}}, Assumptions: []p.Fairness{{}}}
	rank := Progress{internal: []bool{false}}
	images := func(_ state.ID, visit func(state.View) error) error { return visit(nil) }
	failure := errors.New("invalid expression")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := rank.Prove(ctx, spec, images, Evaluator{}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	for _, predicate := range []bool{true, false} {
		e := Evaluator{
			Predicate: func(p.StatePredicate, state.View) (bool, error) {
				if predicate {
					return false, failure
				}
				return false, nil
			},
			Enabled: func(p.FairAction, state.View) (bool, error) { return false, failure },
		}
		if err := rank.Prove(t.Context(), spec, images, e); !errors.Is(err, failure) {
			t.Fatal(err)
		}
	}
}

func BenchmarkProgress(b *testing.B) {
	var rank Progress
	for i := state.ID(1); i <= 512; i++ {
		if err := rank.Record(i-1, i, 1, true); err != nil {
			b.Fatal(err)
		}
	}
	spec := &p.Temporal{Goals: []p.Goal{{}}, Predicates: []p.StatePredicate{{}}, Actions: []p.FairAction{{}}, Assumptions: []p.Fairness{{}}}
	row := state.View{0}
	images := func(id state.ID, visit func(state.View) error) error {
		row[0] = value.Word(id)
		for range 6 {
			if err := visit(row); err != nil {
				return err
			}
		}
		return nil
	}
	e := Evaluator{
		Predicate: func(_ p.StatePredicate, v state.View) (bool, error) { return v[0] == 512, nil },
		Enabled:   func(_ p.FairAction, v state.View) (bool, error) { return v[0] < 512, nil },
	}
	for b.Loop() {
		if err := rank.Prove(b.Context(), spec, images, e); err != nil {
			b.Fatal(err)
		}
	}
}
