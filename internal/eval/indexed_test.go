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

// F[n \in Nat] == IF n=0 THEN x ELSE F[n-1]+n
// The addition reads n after the recursive call returns.
func indexedSum() *Worker {
	return New(&p.Program{
		Composite: true, Locals: 1, Locations: make([]source.Location, 11),
		Code: []p.Instr{
			{Op: p.Local}, {Value: value.Int(0)}, {Op: p.Equal, A: 0, B: 1},
			{Value: value.Int(1)}, {Op: p.Sub, A: 0, B: 3}, {Op: p.IndexCall, B: 4},
			{Op: p.Add, A: 5, B: 0}, {Op: p.Current, A: 1}, {Op: p.Conditional, A: 0, B: 3},
			{Op: p.Current}, {Op: p.IndexCall, B: 9},
		},
		Args:    []int{2, 7, 6},
		Bounds:  []p.Bound{{Domain: p.DomainNat, Slots: []int{0}}},
		Indexed: []p.IndexedFunction{{Frame: p.Frame{First: 0, End: 1, Body: 8}, Groups: []int{0}, Width: 1, Recursive: true}},
	})
}

func TestIndexedFunction(t *testing.T) {
	w := indexedSum()
	w.locals[0] = value.Int(99)
	call := func(n, x int) (res value.Word, err error) {
		defer catch(&err)
		return w.get(10, state.View{value.Int(n), value.Int(x)}), nil
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	w.Context = ctx
	if _, err := call(1, 0); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	w.Context = t.Context()
	for _, n := range []int{-1, 256, 0, 32, 255} {
		for _, x := range []int{3, 7} {
			got, err := call(n, x)
			if n < 0 || n >= 256 {
				var e *source.Error
				if !errors.As(err, &e) || (n < 0 && e.Kind != "evaluation") || (n >= 256 && e.Kind != "unsupported") {
					t.Fatal(n, err)
				}
			} else if err != nil || got != value.Int(n*(n+1)/2+x) {
				t.Fatal(n, x, got, err)
			}
			if w.depth != 0 || len(w.domains) != 0 || w.locals[0] != value.Int(99) {
				t.Fatal("recursive frame leaked", n)
			}
		}
	}
}

func BenchmarkIndexedFunction(b *testing.B) {
	w := indexedSum()
	from := state.View{value.Int(32), value.Int(3)}
	b.ReportAllocs()
	for b.Loop() {
		if w.get(10, from) != value.Int(531) {
			b.Fatal("wrong sum")
		}
	}
}

// F[n \in 0..limit] == n+x. Each call has exactly one requested key.
func lookupSum(limit int) *Worker {
	return New(&p.Program{
		Composite: true, Locals: 1, Locations: make([]source.Location, 8),
		Code: []p.Instr{
			{Value: value.Int(0)}, {Value: value.Int(limit)}, {Op: p.Range, A: 0, B: 1},
			{Op: p.Local}, {Op: p.Current}, {Op: p.Add, A: 3, B: 4},
			{Op: p.Current, A: 1}, {Op: p.IndexCall, B: 6},
		},
		Bounds:  []p.Bound{{Domain: 2, Slots: []int{0}}},
		Indexed: []p.IndexedFunction{{Frame: p.Frame{End: 1, Body: 5}, Groups: []int{0}, Width: 1}},
	})
}

func TestFunctionLookup(t *testing.T) {
	w := lookupSum(1000000000)
	w.depth = 256
	for _, key := range []int{0, 1, 1000000000} {
		for _, x := range []int{1, 2} {
			got := w.get(7, state.View{value.Int(x), value.Int(key)})
			if got != value.Int(x+key) || w.depth != 256 || len(w.domains) != 0 || w.Pool.Mark() != 0 {
				t.Fatal(key, x, got)
			}
		}
	}
}

func TestFunctionPreparation(t *testing.T) {
	w := New(&p.Program{
		Composite: true, Fixed: 1, Locals: 1, Precompute: []int{4}, Locations: make([]source.Location, 6),
		Code: []p.Instr{
			{Op: p.Range, A: 5, B: 5}, {Op: p.Local}, {Op: p.Print, A: 1}, {Op: p.Function, A: 0, B: 2}, {Op: p.Fixed, A: 3}, {Value: value.Int(1)},
		},
		Args:   []int{0, 2},
		Bounds: []p.Bound{{Domain: 0, Slots: []int{0}}},
	})
	failure := errors.New("output failed")
	w.Print = func(value.Word) error { return failure }
	if err := w.PrepareFunctions(); !errors.Is(err, failure) || w.ready[0] || w.Pool.Mark() != 0 {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	w.Context = ctx
	if err := w.PrepareFunctions(); !errors.Is(err, context.Canceled) || w.ready[0] {
		t.Fatal(err)
	}
	w.Context = t.Context()
	calls := 0
	w.Print = func(value.Word) error { calls++; return nil }
	for range 2 {
		if err := w.PrepareFunctions(); err != nil || !w.ready[0] || calls != 1 || w.Pool.Mark() != 0 {
			t.Fatal(err, calls)
		}
	}
}

func BenchmarkFunctionLookupSmall(b *testing.B) { benchmarkLookup(b, 3) }
func BenchmarkFunctionLookupLarge(b *testing.B) { benchmarkLookup(b, 1000000000) }

func benchmarkLookup(b *testing.B, limit int) {
	w := lookupSum(limit)
	from := state.View{value.Int(3), value.Int(2)}
	b.ReportAllocs()
	for b.Loop() {
		if w.get(7, from) != value.Int(5) {
			b.Fatal("wrong value")
		}
	}
}
