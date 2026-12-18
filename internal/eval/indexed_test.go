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

// F[0] = x, F[n] = F[n-1] + F[n-1]. Use the same instruction for both
// operands to exercise the runtime independently of plan selection.
func recursiveDouble(memo bool) *Worker {
	c := indexedSum().code
	c.Code[6].B = 5
	plan := &p.Plan{Program: c}
	if memo {
		plan.RecursiveMemo = []bool{true}
	}
	return NewPlanned(plan)
}

func TestRecursiveMemo(t *testing.T) {
	w := recursiveDouble(true)
	call := func(n, x int) (v value.Word, err error) {
		defer catch(&err)
		return w.get(10, state.View{value.Int(n), value.Int(x)}), nil
	}
	for _, n := range []int{0, 1, 9, 12, 256, -1, 7} {
		for _, x := range []int{0, 1, 3} {
			v, err := call(n, x)
			if n < 0 || n >= 256 {
				if err == nil {
					t.Fatal("missing error", n)
				}
			} else if err != nil || v != value.Int(x<<n) {
				t.Fatal(n, x, v, err)
			}
			if *w.exec.recursion != (recursiveMemo{}) || w.depth != 0 || len(w.domains) != 0 {
				t.Fatal("leaked cache or frame")
			}
		}
	}
	// Replacing addition with pairing makes the work observable. Both
	// children of the outer tuple should borrow the same completed tuple.
	w.code.Args = append(w.code.Args, 5, 5)
	w.code.Code[6] = p.Instr{Op: p.Tuple, A: 3, B: 5}
	for _, x := range []int{1, 2} {
		v, err := call(2, x)
		if err != nil {
			t.Fatal(err)
		}
		items := w.Pool.Items(v)
		if items[1] != items[3] || w.Pool.Items(items[1])[1] != value.Int(x) {
			t.Fatal("expected reuse only within one invocation", items)
		}
		w.Pool.Reset(0)
	}
	// Reclaim a composite inside a quantifier. The pool reuses the
	// same handle for a different value on the next iteration.
	m := w.exec.recursion
	m.owner = 1
	x, _ := w.Pool.Alloc(value.Set, 1)
	m.entries[0] = recursiveResult{result: x, depth: 1}
	w.releaseBody(bodyMark{}, 0)
	y, _ := w.Pool.Alloc(value.Set, 1)
	if x != y || m.entries[0].depth != 0 {
		t.Fatal("stale borrowed result")
	}
}

func BenchmarkRecursiveMemo(b *testing.B) {
	for _, tc := range []struct {
		name string
		memo bool
	}{{"control", false}, {"planned", true}} {
		b.Run(tc.name, func(b *testing.B) {
			w := recursiveDouble(tc.memo)
			from := state.View{value.Int(10), value.Int(3)}
			b.ReportAllocs()
			for b.Loop() {
				if w.get(10, from) != value.Int(3072) {
					b.Fatal("wrong recursive value")
				}
			}
		})
	}
}
