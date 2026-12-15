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

// Both groups draw from the input set. Print each pair until the first
// equal pair for Exists or the first unequal pair for ForAll.
func pairTest(op p.Op) *p.Program {
	return &p.Program{
		Composite: true, Locals: 2, Variables: []string{"s"},
		Bounds: []p.Bound{{Domain: 0, Slots: []int{0}}, {Domain: 0, Slots: []int{1}}},
		Args:   []int{1, 2, 4, 5, 0, 1, 6},
		Code: []p.Instr{
			{Op: p.Current}, {Op: p.Local}, {Op: p.Local, A: 1},
			{Op: p.Tuple, B: 2}, {Op: p.Print, A: 3, Effect: true},
			{Op: p.Equal, A: 1, B: 2}, {Op: p.And, A: 2, B: 4, Effect: true},
			{Op: op, A: 4, B: 7, Effect: true},
		},
		Locations: make([]source.Location, 8),
	}
}

func TestSimpleBounds(t *testing.T) {
	code := pairTest(p.Exists)
	w := NewPlanned(&p.Plan{Program: code})
	if !w.simpleBounds([]int{0, 1}) {
		t.Fatal("two independent groups should use direct loops")
	}
	code.Code = append(code.Code, p.Instr{Op: p.Range})
	for _, bound := range []p.Bound{
		{Domain: 0, Slots: []int{1}, Tuple: true},
		{Domain: 0, Slots: []int{1, 2}},
		{Domain: 8, Slots: []int{1}},
	} {
		code.Bounds[1] = bound
		if w.simpleBounds([]int{0, 1}) {
			t.Fatal("expected general iterator", bound)
		}
	}
}

func TestDirectQuantifiers(t *testing.T) {
	for _, op := range []p.Op{p.ForAll, p.Exists} {
		code := pairTest(op)
		for _, w := range []*Worker{New(code), NewPlanned(&p.Plan{Program: code})} {
			var pairs []value.Word
			w.Print = func(x value.Word) error {
				a := w.Pool.Items(x)
				pairs = append(pairs, a[1], a[3])
				return nil
			}
			empty := state.View{w.Pool.Set(nil)}
			if ok, err := w.Predicate(7, empty); err != nil || ok != (op == p.ForAll) || len(pairs) != 0 {
				t.Fatal(op, ok, err, pairs)
			}
			row := state.View{w.Pool.Set([]value.Word{value.Int(2), value.Int(1)})}
			want := []value.Word{value.Int(1), value.Int(1)}
			if op == p.ForAll {
				want = append(want, value.Int(1), value.Int(2))
			}
			if ok, err := w.Predicate(7, row); err != nil || ok != (op == p.Exists) || !slices.Equal(pairs, want) {
				t.Fatal(op, ok, err, pairs)
			}
			ctx, cancel := context.WithCancel(t.Context())
			w.Context = ctx
			cancel()
			if _, err := w.Predicate(7, row); !errors.Is(err, context.Canceled) {
				t.Fatal(err)
			}
		}
	}
}

func scanProgram(op p.Op) *p.Program {
	return &p.Program{
		Composite: true, Locals: 1, Variables: []string{"s"},
		Bounds: []p.Bound{{Domain: 0, Slots: []int{0}}},
		Args:   []int{0, 2},
		Code: []p.Instr{
			{Op: p.Current}, {Op: p.Local}, {Op: p.Print, A: 1, Effect: true},
			{Op: op, B: 2, Effect: true},
		},
		Locations: []source.Location{{}, {}, {}, {Line: 17}},
	}
}

func TestCollectionScan(t *testing.T) {
	// The input outlives the scratch reset. Cancel after the first result.
	for _, op := range []p.Op{p.Image, p.Filter, p.Choose} {
		code := scanProgram(op)
		w := NewPlanned(&p.Plan{Program: code})
		ctx, cancel := context.WithCancel(t.Context())
		w.Context = ctx
		defer cancel()
		row := state.View{w.Pool.Set([]value.Word{value.False, value.True})}
		mark := w.Pool.Mark()
		calls := 0
		w.Print = func(x value.Word) error {
			calls++
			cancel()
			return nil
		}
		ok, err := w.Predicate(3, row)
		if op == p.Choose {
			if err != nil || ok {
				t.Fatal("expected first witness FALSE", ok, err)
			}
			w.Context = t.Context()
			if _, err := w.Predicate(3, state.View{w.Pool.Set(nil)}); err == nil || err.(*source.Error).Location.Line != 17 {
				t.Fatal("missing CHOOSE error", err)
			}
		} else if !errors.Is(err, context.Canceled) || w.Pool.Mark() != mark {
			t.Fatal(op, err, w.Pool.Mark())
		}
		if calls != 1 {
			t.Fatal(op, calls)
		}
		if op != p.Choose {
			w.Context = t.Context()
			w.Print = func(value.Word) error { return nil }
			want := []value.Word{value.False, value.True}
			if op == p.Image {
				want = []value.Word{value.True}
			}
			if got := w.Pool.Items(w.get(3, row)); !slices.Equal(got, want) {
				t.Fatal(op, got)
			}
		}
	}
}

func TestImageLimit(t *testing.T) {
	code := scanProgram(p.Image)
	code.Args[1] = 1
	code.Code[3].Effect = false
	w := NewPlanned(&p.Plan{Program: code})
	x, items := w.Pool.Alloc(value.Set, maxElements+1)
	for i := range items {
		items[i] = value.Int(i)
	}
	_, err := w.Predicate(3, state.View{x})
	var problem *source.Error
	if !errors.As(err, &problem) || problem.Kind != "unsupported" || problem.Location.Line != 17 {
		t.Fatal(err)
	}
}

func BenchmarkQuantifiers(b *testing.B) {
	// Search all 8 x 8 pairs for a sum greater than the maximum possible.
	code := &p.Program{
		Composite: true, Locals: 2, Variables: []string{"s"},
		Bounds: []p.Bound{{Domain: 0, Slots: []int{0}}, {Domain: 0, Slots: []int{1}}},
		Args:   []int{0, 1, 5},
		Code: []p.Instr{
			{Op: p.Current}, {Op: p.Local}, {Op: p.Local, A: 1},
			{Op: p.Add, A: 1, B: 2}, {Op: p.Literal, Value: value.Int(15)},
			{Op: p.Equal, A: 3, B: 4}, {Op: p.Exists, B: 3},
		},
	}
	for _, name := range []string{"control", "planned"} {
		b.Run(name, func(b *testing.B) {
			w := New(code)
			if name == "planned" {
				w = NewPlanned(&p.Plan{Program: code})
			}
			var items [8]value.Word
			for i := range items {
				items[i] = value.Int(i)
			}
			row := state.View{w.Pool.Set(items[:])}
			b.ReportAllocs()
			for b.Loop() {
				if ok, err := w.Predicate(6, row); err != nil || ok {
					b.Fatal(ok, err)
				}
			}
		})
	}
}
