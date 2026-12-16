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
		Indexed: []p.IndexedFunction{{Frame: p.Frame{First: 0, End: 1, Body: 8}, Groups: []int{0}, Width: 1}},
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
