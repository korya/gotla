package eval

import (
	"context"
	"errors"
	"testing"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

// Search for x' in 0..3 with x' > x, leaving y' unspecified.
func probeWorker() *Worker {
	return New(&p.Program{
		Variables: []string{"x", "y"}, Locals: 1, Composite: true, PostArgs: true,
		Locations: make([]source.Location, 8),
		Code: []p.Instr{
			{Op: p.Current}, {Op: p.Candidate}, {Op: p.Greater, A: 1, B: 0},
			{Value: value.Int(0)}, {Value: value.Int(3)}, {Op: p.Range, A: 3, B: 4},
			{Op: p.Local}, {Op: p.Probe, B: int(p.Current)},
		},
		Bounds: []p.Bound{{Domain: 5, Slots: []int{0}}},
		Flow:   []p.Instr{{Op: p.Each}, {Op: p.Bind, B: 6}, {Op: p.Guard, B: 2}, {Op: p.TestEnabled}},
	})
}

func TestEnabledPredicate(t *testing.T) {
	w := probeWorker()
	w.set[0], w.row[0] = true, value.Int(42)
	w.undo = append(w.undo, 0)
	w.choices = []choice{{pc: 17}}
	w.postSaved[0] = 2
	w.after = state.BorrowTarget(state.View{value.Int(9), value.Int(8)}, nil)
	for _, x := range []int{2, 3, -1, 10, 1} {
		ok, err := w.Predicate(7, state.View{value.Int(x), value.Int(1)})
		if err != nil || ok != (x < 3) {
			t.Fatal(x, ok, err)
		}
		if len(w.undo) != 1 || !w.set[0] || w.row[0] != value.Int(42) || len(w.choices) != 1 || w.choices[0].pc != 17 || w.postSaved[0] != 2 || w.after.Read()[0] != value.Int(9) || w.Pool.Mark() != 0 {
			t.Fatal("probe changed the enclosing search")
		}
	}
	if _, err := w.Predicate(7, state.View{value.False, 0}); err == nil || w.probe.set[0] {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	w.Context = ctx
	if _, err := w.Predicate(7, state.View{0, 0}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	w.Context = t.Context()
	if ok, err := w.Predicate(7, state.View{0, 0}); err != nil || !ok {
		t.Fatal(ok, err)
	}
}

func BenchmarkEnabledPredicate(b *testing.B) {
	w := probeWorker()
	row := state.View{value.Int(2), 0}
	b.ReportAllocs()
	for b.Loop() {
		if ok, err := w.Predicate(7, row); err != nil || !ok {
			b.Fatal(ok, err)
		}
	}
}
