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

// A conjunction over x[1]. Missing keys must remain observable on every miss.
func invariantPlan() *p.Plan {
	c := &p.Program{
		Composite: true, Variables: []string{"unrelated", "x"},
		Code: []p.Instr{
			{Op: p.Current, A: 1}, {Value: value.Int(1)}, {Op: p.Apply, A: 0, B: 1},
			{Op: p.And, A: 0, B: 4},
		},
		Locations: make([]source.Location, 4), Args: []int{2, 2, 2, 2},
		Invariants: []p.Rule{{Name: "Inv", Expr: 3}},
	}
	return &p.Plan{Program: c, InvariantMemo: &p.InvariantMemo{Expr: 3, Variable: 1}}
}

func TestInvariantMemo(t *testing.T) {
	plan := invariantPlan()
	w := NewPlanned(plan)
	row := state.View{0, w.Pool.Tuple([]value.Word{value.True})}
	check := func(want bool) {
		t.Helper()
		if ok, err := w.Predicate(3, row); err != nil || ok != want {
			t.Fatal(ok, err)
		}
	}
	check(true)
	if w.exec.invariant.passed != nil {
		t.Fatal("remembered a scratch handle")
	}
	first := w.Pool.Keep(row[1])
	check(true)
	if w.exec.invariant.passed == nil || w.exec.invariant.passed[0] != 1 {
		t.Fatal("missed a promoted scratch handle")
	}
	row[0] = value.Int(99)
	row[1] = first
	check(true)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	w.Context = ctx
	if ok, err := w.Predicate(3, row); ok || !errors.Is(err, context.Canceled) {
		t.Fatal(ok, err)
	}
	w.Context = t.Context()
	// Reject stale hits when the same ordinal is assigned to a new tuple.
	w.Pool.Rollback(0)
	row[1] = w.Pool.Keep(w.Pool.Tuple([]value.Word{value.False}))
	if row[1] != first {
		t.Fatal("fixture did not reuse ordinal")
	}
	check(false)
	check(false)
	row[1] = w.Pool.Keep(w.Pool.Tuple(nil))
	for range 2 {
		if ok, err := w.Predicate(3, row); ok || err == nil {
			t.Fatal(ok, err)
		}
	}
	if w.exec.invariant.passed[0] != 0 {
		t.Fatal("cached a false result or diagnostic")
	}
	row[1] = w.Pool.Keep(w.Pool.Tuple([]value.Word{value.True}))
	check(true)
	w.Pool = &value.Pool{}
	// Recreate the old revision too so only pool identity distinguishes them.
	w.Pool.Keep(w.Pool.Tuple(nil))
	w.Pool.Rollback(0)
	for i := range 3 {
		row[1] = w.Pool.Keep(w.Pool.Tuple([]value.Word{value.Int(i)}))
	}
	// Ordinal two now holds a number in place of a boolean.
	if ok, err := w.Predicate(3, row); ok || err == nil {
		t.Fatal(ok, err)
	}
	other := NewPlanned(plan)
	if other.exec.invariant.passed != nil {
		t.Fatal("shared worker cache")
	}
}

func TestInvariantMemoBoundary(t *testing.T) {
	w := NewPlanned(invariantPlan())
	for i := range 65535 {
		w.Pool.Keep(w.Pool.Tuple([]value.Word{value.Int(i)}))
		w.Pool.Reset(0)
	}
	row := state.View{0, w.Pool.Keep(w.Pool.Tuple([]value.Word{value.True}))}
	if ok, err := w.Predicate(3, row); !ok || err != nil {
		t.Fatal(ok, err)
	}
	passed := w.exec.invariant.passed
	if passed == nil || passed[len(passed)-1] != 1<<63 {
		t.Fatal("did not cache last representable ordinal")
	}
	row[1] = w.Pool.Keep(w.Pool.Tuple([]value.Word{value.False}))
	if ok, err := w.Predicate(3, row); ok || err != nil {
		t.Fatal(ok, err)
	}
}

func BenchmarkInvariantMemo(b *testing.B) {
	for _, mode := range []string{"evaluate", "reuse"} {
		b.Run(mode, func(b *testing.B) {
			plan := invariantPlan()
			if mode == "evaluate" {
				plan.InvariantMemo = nil
			}
			w := NewPlanned(plan)
			row := state.View{0, w.Pool.Keep(w.Pool.Tuple([]value.Word{value.True}))}
			b.ReportAllocs()
			for b.Loop() {
				if ok, err := w.Predicate(3, row); err != nil || !ok {
					b.Fatal(ok, err)
				}
			}
		})
	}
}
