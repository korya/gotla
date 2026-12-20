package eval

import (
	"testing"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

func recordFilter() *Worker {
	// Two comparisons against fields of the current element.
	c := &p.Program{Composite: true, Locals: 2, Variables: []string{"records"},
		Bounds: []p.Bound{{Domain: 0, Slots: []int{0}}}, Args: []int{5, 6, 0, 7},
		Locations: make([]source.Location, 9),
		Code: []p.Instr{
			{Op: p.Current}, {Op: p.Field, Value: value.Int(1)}, {Op: p.Field, Value: value.Int(2)},
			{Op: p.Literal, Value: value.Int(1)}, {Op: p.Local, A: 1},
			{Op: p.Equal, A: 1, B: 3, Path: p.CompareFieldLiteral, Test: p.CompareTest},
			{Op: p.NotEqual, A: 2, B: 4, Path: p.CompareFieldLocal, Test: p.CompareTest},
			{Op: p.And, B: 2, Test: p.LogicalTest}, {Op: p.Filter, A: 2, B: 4, Path: p.FilterFields},
		}}
	c.Locations[2].Line = 12
	c.Locations[6].Line = 16
	return NewPlanned(&p.Plan{Program: c, Fields: true})
}

func TestRecordFilter(t *testing.T) {
	w := recordFilter()
	w.locals[1] = value.Int(2)
	for _, tc := range []struct {
		a       []value.Word
		matches int
		line    int
	}{
		{[]value.Word{value.Int(0)}, 0, 0},
		{[]value.Word{value.Int(1)}, 0, 12},
		{[]value.Word{value.Int(1), value.True}, 0, 16},
		{[]value.Word{value.Int(1), value.Int(3)}, 1, 0},
		{[]value.Word{value.Int(1), value.Int(2)}, 0, 0},
	} {
		row := state.View{w.Pool.Set([]value.Word{w.Pool.Tuple(tc.a)})}
		err := func() (err error) {
			defer catch(&err)
			got := w.get(8, row)
			if len(w.Pool.Items(got)) != tc.matches {
				t.Fatal(tc, got)
			}
			return nil
		}()
		if tc.line == 0 {
			if err != nil {
				t.Fatal(err)
			}
		} else if e, ok := err.(*source.Error); !ok || int(e.Location.Line) != tc.line {
			t.Fatal(tc, err)
		}
		w.Pool.Reset(0)
	}
}

func sourcePredicateWorker() *Worker {
	c := &p.Program{Variables: []string{"x"}, Locals: 1, Code: []p.Instr{
		{Op: p.Local}, {Op: p.Current}, {Op: p.Equal, A: 0, B: 1, TestSlot: 1},
	}, Flow: []p.Instr{{Op: p.Bind, A: 0, B: 1}, {Op: p.Emit}}}
	return NewPlanned(&p.Plan{Program: c, Tests: [][2]int{{0, -1}}})
}

func BenchmarkSourcePredicate(b *testing.B) {
	w := sourcePredicateWorker()
	row := state.View{value.True}
	w.after = state.BorrowTarget(row, nil)
	w.exec.source = &row[0]
	for b.Loop() {
		for _, arg := range []value.Word{value.True, value.True, value.False} {
			w.locals[0] = arg
			if ok, err := w.test(2, row); err != nil || ok != (arg == value.True) {
				b.Fatal(ok, err)
			}
		}
	}
}

func TestSourcePredicateCache(t *testing.T) {
	w := sourcePredicateWorker()
	row := state.View{value.True}
	for index, x := range []value.Word{value.True, value.False, value.True} {
		if index > 0 {
			// Expanding a source without a cache lookup must leave the table untouched.
			before := *w.exec.results
			if err := w.Next(t.Context(), row, func(state.ActionID, state.View) error { return nil }); err != nil {
				t.Fatal(err)
			}
			if before == [256]answer{} || *w.exec.results != before {
				t.Fatal("unused expansion changed predicate cache")
			}
		}
		// Reuse the same slice for a different source each time.
		row[0] = x
		seen := false
		err := w.Next(t.Context(), row, func(_ state.ActionID, to state.View) error {
			seen = true
			// A different source bypasses the cache even with a target present.
			before := *w.exec.results
			w.locals[0] = x
			if ok, err := w.Pair(2, state.View{x}, to); err != nil || !ok || *w.exec.results != before {
				t.Fatal("bypass changed predicate cache", ok, err)
			}
			for _, arg := range []value.Word{value.True, value.True, value.False} {
				w.locals[0] = arg
				if ok, err := w.Pair(2, row, to); err != nil || ok != (x == arg) {
					t.Fatal(ok, err, x, arg)
				}
			}
			return nil
		})
		if err != nil || !seen || w.exec.source != nil {
			t.Fatal(err, seen)
		}
	}
}

func BenchmarkRecordFilter(b *testing.B) {
	w := recordFilter()
	words := make([]value.Word, 64)
	for i := range words {
		words[i] = w.Pool.Tuple([]value.Word{value.Int(i % 2), value.Int(i)})
	}
	w.locals[1] = value.Int(1)
	row := state.View{w.Pool.Set(words)}
	mark := w.Pool.Mark()
	for b.Loop() {
		v := w.get(8, row)
		if len(w.Pool.Items(v)) != 31 {
			b.Fatal(v)
		}
		w.Pool.Reset(mark)
	}
}
