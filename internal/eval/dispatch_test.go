package eval

import (
	"slices"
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

func TestInstructionDispatch(t *testing.T) {
	// The forward owns the predicate cache slot and the outer Boolean check.
	// Errors evaluating the target itself belong to the target.
	code := &p.Program{
		Locals: 1, Variables: []string{"flag"}, Args: []int{3, 13, 1, 3, 5},
		Code: []p.Instr{
			{Op: p.Current}, {Op: p.Literal, Value: value.True},
			{Op: p.Equal, B: 1, Path: p.CompareLiteral, Test: p.CompareTest},
			{Op: p.Forward, A: 2, TestSlot: 1},
			{Op: p.Literal, Value: value.Int(7)}, {Op: p.Forward, A: 4},
			{Op: p.CachedCall, Value: 4, Test: p.CallTest}, {Op: p.Forward, A: 6},
			{Op: p.Conditional, B: 3}, {Op: p.Scope, Value: 8},
			{Op: p.Forward, A: 9},
			{Op: p.And, A: 3, B: 5, Test: p.LogicalTest}, {Op: p.Forward, A: 11},
			{Op: p.Add, A: 4, B: 1},
		},
	}
	code.Locations = make([]source.Location, len(code.Code))
	for id := range code.Locations {
		code.Locations[id].Line = id + 1
	}
	plan := &p.Plan{Program: code, Tests: [][2]int{{-1, -1}}}
	before := slices.Clone(code.Code)
	t.Cleanup(func() {
		if !slices.Equal(code.Code, before) {
			t.Error("shared instructions changed")
		}
	})
	for _, flag := range []value.Word{value.True, value.False} {
		t.Run(flag.Text(nil), func(t *testing.T) {
			t.Parallel()
			w := NewPlanned(plan)
			row := state.View{flag}
			w.beginSource(row)
			for _, reads := range []uint8{1, sourceReads} {
				w.reads = 0
				got, err := w.Pair(3, row, row)
				if err != nil || got != (flag == value.True) || w.reads != reads {
					t.Fatalf("predicate = %v, %v, reads %d, want reads %d", got, err, w.reads, reads)
				}
			}
			w.endSource()
			// IF flag THEN 7 + TRUE ELSE TRUE must skip the type error
			// when false, as must the second operand of flag /\ 7.
			if flag == value.False {
				if got, err := w.Predicate(10, row); err != nil || !got {
					t.Fatal(got, err)
				}
				if got, err := w.Predicate(12, row); err != nil || got {
					t.Fatal(got, err)
				}
			}
			for _, tc := range []struct {
				id      int
				input   value.Word
				line    int
				message string
			}{
				{3, value.Int(7), 3, "incompatible equality operands"},
				{5, flag, 6, "expected Boolean predicate"},
				{7, flag, 8, "expected Boolean predicate"},
				{10, value.True, 14, "expected integer operands"},
				{12, value.True, 6, "expected Boolean predicate"},
			} {
				_, err := w.Predicate(tc.id, state.View{tc.input})
				if e, ok := err.(*source.Error); !ok || e.Location.Line != tc.line || e.Message != tc.message {
					t.Fatalf("instruction %d: got %v, want %s on line %d", tc.id, err, tc.message, tc.line)
				}
			}
		})
	}
}

func BenchmarkInstructionDispatch(b *testing.B) {
	// {m[k] : k in keys} subseteq IF flag THEN both ELSE one
	code := &p.Program{
		Composite: true, Locals: 1, Strings: []string{"a", "b"},
		Variables: []string{"m", "keys", "flag", "both", "one"},
		Bounds:    []p.Bound{{Domain: 1, Slots: []int{0}}}, Args: []int{0, 3, 5, 6, 7},
		Code: []p.Instr{
			{Op: p.Current}, {Op: p.Current, A: 1}, {Op: p.Local},
			{Op: p.Apply, B: 2}, {Op: p.Image, B: 2},
			{Op: p.Current, A: 2}, {Op: p.Current, A: 3}, {Op: p.Current, A: 4},
			{Op: p.Conditional, A: 2, B: 5}, {Op: p.Subset, A: 4, B: 8},
		},
	}
	for _, mode := range []string{"control", "planned"} {
		b.Run(mode, func(b *testing.B) {
			w := New(code)
			if mode == "planned" {
				view := *code
				view.Code = slices.Clone(code.Code)
				view.Code[3].Path = p.CurrentLocal
				w = NewPlanned(&p.Plan{Program: &view})
			}
			words := []value.Word{value.String(0), value.String(1)}
			row := state.View{w.Pool.Tuple(words), w.Pool.Set([]value.Word{value.Int(1), value.Int(2)}),
				value.False, w.Pool.Set(words), w.Pool.Set(words[:1])}
			want := false
			b.ReportAllocs()
			for b.Loop() {
				want = !want
				row[2] = value.Bool(want)
				// Predicate restores the pool mark after each call.
				if got, err := w.Predicate(9, row); err != nil || got != want {
					b.Fatal(got, err)
				}
			}
		})
	}
}
