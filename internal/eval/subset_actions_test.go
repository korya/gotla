package eval

import (
	"context"
	"errors"
	"slices"
	"testing"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

// Emit r for every r in SUBSET (1..n) with r ⊆ x.
func subsetWorker(n int, prune bool) *Worker {
	c := &p.Program{Composite: true, Locals: 1, Variables: []string{"x"},
		Bounds: []p.Bound{{Domain: 3, Slots: []int{0}}},
		Code:   []p.Instr{{Value: value.Int(1)}, {Value: value.Int(n)}, {Op: p.Range, A: 0, B: 1}, {Op: p.Power, A: 2}, {Op: p.Local}, {Op: p.Current}, {Op: p.Subset, A: 4, B: 5}},
		Flow:   []p.Instr{{Op: p.Each}, {Op: p.Guard, B: 6}, {Op: p.Bind, B: 4}, {Op: p.Emit}},
	}
	plan := &p.Plan{Program: c}
	if prune {
		plan.SubsetGuards = map[int]bool{0: true}
	}
	return NewPlanned(plan)
}

func TestGuardedSubsets(t *testing.T) {
	for n := 0; n <= 10; n++ {
		scan, pruned := subsetWorker(n, false), subsetWorker(n, true)
		for mask := 0; mask < 1<<n; mask++ {
			var allowed []value.Word
			for i := range n {
				if mask&(1<<i) != 0 {
					allowed = append(allowed, value.Int(i+1))
				}
			}
			collect := func(w *Worker) []string {
				row := state.View{w.Pool.Set(allowed)}
				var got []string
				err := w.Next(t.Context(), row, func(_ state.ActionID, v state.View) error {
					got = append(got, w.Pool.Text(v[0]))
					return nil
				})
				if err != nil {
					t.Fatal(err)
				}
				return got
			}
			if want, got := collect(scan), collect(pruned); len(want) != 1<<len(allowed) || !slices.Equal(got, want) {
				t.Fatal(n, mask, got, want)
			}
		}
	}
}

func TestGuardedSubsetStop(t *testing.T) {
	w := subsetWorker(8, true)
	row := state.View{w.Pool.Set([]value.Word{value.Int(1), value.Int(3), value.Int(7)})}
	stop := errors.New("stop on a pair")
	calls := 0
	err := w.Next(t.Context(), row, func(_ state.ActionID, v state.View) error {
		calls++
		if len(w.Pool.Items(v[0])) == 2 {
			return stop
		}
		return nil
	})
	if err != stop || calls != 5 {
		t.Fatal(err, calls)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	calls = 0
	err = w.Next(ctx, row, func(state.ActionID, state.View) error { calls++; cancel(); return nil })
	if !errors.Is(err, context.Canceled) || calls != 1 {
		t.Fatal(err, calls)
	}
	calls = 0
	err = w.Next(t.Context(), row, func(state.ActionID, state.View) error { calls++; return nil })
	if err != nil || calls != 8 {
		t.Fatal(err, calls)
	}
}

func BenchmarkGuardedSubsets(b *testing.B) {
	for _, name := range []string{"scan", "pruned"} {
		b.Run(name, func(b *testing.B) {
			w := subsetWorker(8, name == "pruned")
			row := state.View{w.Pool.Set([]value.Word{value.Int(1), value.Int(3), value.Int(4), value.Int(5), value.Int(7)})}
			ctx := b.Context()
			count := 0
			emit := func(state.ActionID, state.View) error { count++; return nil }
			for b.Loop() {
				count = 0
				if err := w.Next(ctx, row, emit); err != nil || count != 32 {
					b.Fatal(err, count)
				}
			}
		})
	}
}
