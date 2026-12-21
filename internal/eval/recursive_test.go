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

// R(F,n) == IF n=0 THEN 0 ELSE R(F,n-1)+F(n)
// F(i) == i + captured. Slot zero belongs to the enclosing scope.
// The recursive frame contains n followed by the operator placeholder.
func callbackSum() *Worker {
	w := New(&p.Program{
		Locals: 3, Locations: make([]source.Location, 12),
		Code: []p.Instr{
			{Op: p.Current}, {Op: p.Save, A: 1, B: 0}, {Value: value.Int(0)},
			{Op: p.Equal, A: 1, B: 2}, {Value: value.Int(1)}, {Op: p.Sub, A: 1, B: 4},
			{Op: p.Recur, A: 0, B: 2}, {Op: p.Local, A: 0}, {Op: p.Add, A: 1, B: 7},
			{Op: p.Add, A: 6, B: 8}, {Op: p.Conditional, A: 2, B: 5},
			{Op: p.Scope, A: 1, B: 3, Value: 10},
		},
		Args:   []int{0, 5, 3, 2, 9},
		Frames: []p.Frame{{First: 1, End: 3, Body: 10}},
	})
	w.locals[0] = value.Int(3)
	return w
}

func TestCallbackFrame(t *testing.T) {
	w := callbackSum()
	call := func(n int) (v value.Word, err error) {
		defer catch(&err)
		return w.get(11, state.View{value.Int(n)}), nil
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	w.Context = ctx
	for _, n := range []int{0, 1, 256, 257, 3} {
		got, err := call(n)
		if n > 256 {
			var e *source.Error
			if !errors.As(err, &e) || e.Kind != "unsupported" {
				t.Fatal(err)
			}
		} else if err != nil || got != value.Int(n*(n+1)/2+3*n) {
			t.Fatal(n, got, err)
		}
		if w.depth != 0 || len(w.frames) != 0 || len(w.flags) != 0 || w.locals[0] != value.Int(3) {
			t.Fatal("lost caller frame")
		}
	}
	// Cancel while evaluating a recursive argument, before the next entry.
	w.code.Code = append(w.code.Code, p.Instr{Op: p.PrintValue, A: 1, B: 5})
	w.code.Args[1] = 12
	w.PrintPair = func(n, _ value.Word) error {
		if n == value.Int(2) {
			cancel()
		}
		return nil
	}
	if _, err := call(4); !errors.Is(err, context.Canceled) || w.depth != 0 || len(w.frames) != 0 || len(w.flags) != 0 {
		t.Fatal(err, w.depth)
	}
	w.Context = t.Context()
	w.locals[0] = value.Int(7)
	if got, err := call(3); err != nil || got != value.Int(27) {
		t.Fatal(got, err)
	}
}

func BenchmarkCallbackFrame(b *testing.B) {
	w := callbackSum()
	row := state.View{value.Int(16)}
	b.ReportAllocs()
	for b.Loop() {
		if w.get(11, row) != value.Int(184) {
			b.Fatal("lost capture")
		}
	}
}
