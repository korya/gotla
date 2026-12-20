package eval

import (
	"context"
	"errors"
	"slices"
	"testing"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

// {i in 0..x : i <= x' /\ i = k}. Each of the three inputs can change
// the answer. The current and destination variables share a slot number.
func projectionFixture() *p.Plan {
	c := &p.Program{Composite: true, Locals: 2, Variables: []string{"x"},
		Args: []int{5, 7, 0, 8}, Bounds: []p.Bound{{Domain: 2, Slots: []int{1}}},
		Code: []p.Instr{
			{Op: p.Literal}, {Op: p.Current}, {Op: p.Range, A: 0, B: 1},
			{Op: p.Local, A: 1}, {Op: p.After}, {Op: p.LessEqual, A: 3, B: 4},
			{Op: p.Local}, {Op: p.Equal, A: 3, B: 6}, {Op: p.And, B: 2},
			{Op: p.Filter, A: 2, B: 4}, {Op: p.Size, A: 9}, {Op: p.Equal, A: 10, B: 0},
		}, Locations: make([]source.Location, 12)}
	q := p.Projection{Count: 3}
	q.Inputs[0] = p.Input{Op: p.Current}
	q.Inputs[1] = p.Input{Op: p.After}
	q.Inputs[2] = p.Input{Op: p.Local}
	return &p.Plan{Program: c, FilterInputs: map[int]p.Projection{9: q}}
}

func TestFilterProjection(t *testing.T) {
	plan := projectionFixture()
	w, plain := NewPlanned(plan), New(plan.Program)
	hits, misses := 0, 0
	for range 2 {
		for x := range 4 {
			for y := range 4 {
				for k := range 4 {
					row := state.View{value.Int(x)}
					for _, v := range []*Worker{w, plain} {
						v.locals[0] = value.Int(k)
						v.after = state.BorrowTarget(state.View{value.Int(y)}, nil)
						v.Pool.Reset(0)
					}
					key, h, _ := w.projectionKey(9, plan.FilterInputs[9], row)
					if entries := w.exec.reuse.filters; entries != nil && entries[h%filterBuckets].key == key {
						hits++
					} else {
						misses++
					}
					w.reads = 0
					got, want := w.get(9, row), plain.get(9, row)
					if got.Temporary() || !slices.Equal(w.Pool.Items(got), plain.Pool.Items(want)) || w.reads != 1|(1<<labelWidth) {
						t.Fatal(x, y, k, w.reads, got, want)
					}
				}
			}
		}
	}
	if hits == 0 || misses == 0 || NewPlanned(plan).exec.reuse.filters != nil {
		t.Fatal(hits, misses)
	}
	row := state.View{value.Int(3)}
	key, h, _ := w.projectionKey(9, plan.FilterInputs[9], row)
	slot := &w.exec.reuse.filters[h%filterBuckets]
	slot.key = key
	slot.key.args[2] = 0
	slot.set = w.Pool.Keep(w.Pool.Set(nil))
	if len(w.Pool.Items(w.get(9, row))) != 1 {
		t.Fatal("collision")
	}
	w.Context = cancelledProjectionContext(t)
	if _, err := w.Pair(11, row, row); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func cancelledProjectionContext(t *testing.T) context.Context {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	return ctx
}

func TestProjectionLifetime(t *testing.T) {
	plan := projectionFixture()
	w := NewPlanned(plan)
	row := state.View{value.Int(2)}
	w.after = state.BorrowTarget(row, nil)
	w.locals[0] = value.Int(1)
	for range 2 {
		if set := w.get(9, row); set.Temporary() || len(w.Pool.Items(set)) != 1 {
			t.Fatal(set)
		}
		w.Pool.Reset(0)
		w.Pool.Rollback(0)
	}
	w.Pool = &value.Pool{}
	if len(w.Pool.Items(w.get(9, row))) != 1 {
		t.Fatal("stale result")
	}
	q := plan.FilterInputs[9]
	w.locals[0] = w.Pool.Tuple(row)
	if _, _, ok := w.projectionKey(9, q, row); ok {
		t.Fatal("borrowed local")
	}
	w.locals[0] = 0
	w.exec.reuse.spent = filterBudget
	tmp := w.Pool.Tuple(row)
	if _, _, ok := w.projectionKey(9, q, state.View{tmp}); ok {
		t.Fatal("over budget")
	}
	if w.keepFilter(tmp, maxObjectWords).Temporary() || w.exec.filterWords == 0 {
		t.Fatal("powerset budget")
	}
}

func TestSuccessorProjection(t *testing.T) {
	c := &p.Program{Composite: true, Variables: []string{"x", "y"}, Code: []p.Instr{{Op: p.Current}, {Op: p.Current, A: 1}, {Op: p.Equal, A: 0, B: 1}}, Locations: make([]source.Location, 3)}
	q := p.Projection{Count: 2}
	q.Inputs[0] = p.Input{Op: p.Current}
	q.Inputs[1] = p.Input{Op: p.Current, Slot: 1}
	plan := &p.Plan{Program: c, InvariantInputs: map[int]p.Projection{2: q}}
	w, plain := NewPlanned(plan), New(c)
	row := state.View{0, 0}
	for range 2 {
		for x := range 4 {
			for y := range 4 {
				row[0], row[1] = value.Int(x), value.Int(y)
				got, err := w.SuccessorPredicate(2, row)
				want, e := plain.Predicate(2, row)
				if err != nil || e != nil || got != want {
					t.Fatal(x, y, got, err)
				}
			}
		}
	}
	count := 0
	for _, k := range w.exec.reuse.passed {
		if k.site != 0 {
			count++
			if k.args[0] != k.args[1] {
				t.Fatal("stored false result")
			}
		}
	}
	if count == 0 {
		t.Fatal("no cached passes")
	}
	w.Context = cancelledProjectionContext(t)
	if _, err := w.SuccessorPredicate(2, row); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	w = NewPlanned(plan)
	w.Pool = nil
	if ok, err := w.SuccessorPredicate(2, row); !ok || err != nil || w.exec.reuse.passed != nil {
		t.Fatal(ok, err)
	}
}

func BenchmarkFilterProjection(b *testing.B) {
	plan := projectionFixture()
	for _, name := range []string{"plain", "hit", "miss"} {
		b.Run(name, func(b *testing.B) {
			w := NewPlanned(plan)
			if name == "plain" {
				w = New(plan.Program)
			}
			row := state.View{value.Int(32)}
			w.after = state.BorrowTarget(row, nil)
			w.get(9, row)
			for b.Loop() {
				if name == "miss" {
					w.locals[0] += value.Int(1)
				}
				w.Pool.Reset(0)
				w.get(9, row)
			}
		})
	}
}

func BenchmarkSuccessorProjection(b *testing.B) {
	// Compare a retained composite repeatedly. Varying the second input
	// exercises the miss path with the same number of state reads.
	plan := invariantPlan()
	c := plan.Program
	c.Code = append(c.Code, p.Instr{Op: p.Current}, p.Instr{Op: p.Equal, A: 4, B: 4}, p.Instr{Op: p.And, A: 4, B: 6})
	c.Args = append(c.Args, 3, 5)
	q := p.Projection{Count: 2}
	q.Inputs[0] = p.Input{Op: p.Current, Slot: 1}
	q.Inputs[1] = p.Input{Op: p.Current}
	plan.InvariantInputs = map[int]p.Projection{6: q}
	for _, name := range []string{"plain", "hit", "miss"} {
		b.Run(name, func(b *testing.B) {
			w := NewPlanned(plan)
			test := w.SuccessorPredicate
			if name == "plain" {
				test = w.Predicate
			}
			row := state.View{0, w.Pool.Keep(w.Pool.Tuple([]value.Word{value.True}))}
			for b.Loop() {
				if name == "miss" {
					row[0] += value.Int(1)
				}
				if ok, err := test(6, row); err != nil || !ok {
					b.Fatal(ok, err)
				}
			}
		})
	}
}
