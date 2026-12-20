package temporal

import (
	"context"
	"errors"
	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/state"
	"slices"
	"testing"
)

func TestGeneratedLabels(t *testing.T) {
	var g Graph
	var mask uint32
	record := g.Recorder(func(bool) (uint32, bool) { return mask, true })
	for _, step := range []struct {
		from, to state.ID
		mask     uint32
		fresh    bool
	}{
		{0, 1, 0, true}, {0, 2, 0, true}, {1, 1, 3, false}, {1, 2, 1, false}, {1, 2, 2, false}, {1, 3, 0, true}, {2, 2, 3, false}, {2, 3, 1, false},
	} {
		mask = step.mask
		if err := record(step.from, step.to, state.ActionID(mask), step.fresh); err != nil {
			t.Fatal(err)
		}
	}
	code := &p.Temporal{Actions: make([]p.FairAction, 2), Predicates: []p.StatePredicate{{}}}
	e := Evaluator{Lookup: func(id state.ID) (state.View, error) { return nil, nil }, Predicate: func(p.StatePredicate, state.View) (bool, error) { return true, nil }}
	if err := g.Label(t.Context(), code, e); err != nil {
		t.Fatal(err)
	}
	for k, want := range [][]bool{{true, true}, {true, false}, {false, false}} {
		f := g.Facts(state.ID(k + 1))
		if !f.True[0] || !slices.Equal(f.Enabled, want) {
			t.Fatal(k, f)
		}
	}
	for k, want := range [][]bool{{false, false}, {false, false}, {true, true}, {true, true}, {false, false}} {
		if got := g.Edge(1, k); !slices.Equal(got.Taken, want) {
			t.Fatal(k, got)
		}
	}
	if g.Edge(1, 2).Via != 1 || g.Edge(1, 3).Via != 2 || g.OutDegree(3) != 1 || g.Edge(3, 0).To != 3 {
		t.Fatal("lost trace or stutter")
	}
	slots, headers := g.generated.masks.Reserved()
	last := 1<<23 - 1 - slots - headers*6
	if !g.generated.fits(last) || g.generated.fits(last+1) {
		t.Fatal("scratch exceeds budget")
	}
}
func TestGeneratedFallback(t *testing.T) {
	var g Graph
	record := g.Recorder(func(seed bool) (uint32, bool) { return 0, seed })
	if err := record(0, 1, 0, true); err != nil {
		t.Fatal(err)
	}
	if err := record(1, 2, 1, true); err != nil {
		t.Fatal(err)
	}
	if g.generated != nil {
		t.Fatal("retained incomplete evidence")
	}
	sentinel := errors.New("enabledness error")
	e := Evaluator{Lookup: func(state.ID) (state.View, error) { return nil, nil }, Enabled: func(p.FairAction, state.View) (bool, error) { return false, sentinel }}
	code := &p.Temporal{Actions: make([]p.FairAction, 2)}
	if err := g.Label(t.Context(), code, e); err != sentinel {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := g.Label(ctx, code, e); err != context.Canceled {
		t.Fatal(err)
	}
}

func BenchmarkGeneratedLabels(b *testing.B) {
	var g Graph
	record := g.Recorder(func(bool) (uint32, bool) { return 3, true })
	if err := record(0, 1, 0, true); err != nil {
		b.Fatal(err)
	}
	for i := state.ID(1); i <= 512; i++ {
		for j := range 4 {
			if err := record(i, i%512+1, 1, i < 512 && j == 0); err != nil {
				b.Fatal(err)
			}
		}
	}
	e := Evaluator{Lookup: func(state.ID) (state.View, error) { return nil, nil }}
	code := &p.Temporal{Actions: make([]p.FairAction, 20)}
	for b.Loop() {
		if err := g.Label(b.Context(), code, e); err != nil {
			b.Fatal(err)
		}
	}
}
