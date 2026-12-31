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

func productWorker() *Worker {
	return New(&p.Program{
		Composite: true, Args: []int{0, 1, 2},
		Locations: make([]source.Location, 7),
		Code: []p.Instr{
			{Op: p.Current}, {Op: p.Current, A: 1}, {Op: p.Current, A: 2},
			{Op: p.Cartesian, B: 3}, {Op: p.Current, A: 3},
			{Op: p.Contains, A: 4, B: 3}, {Op: p.Size, A: 3},
		},
	})
}

func TestCartesianProduct(t *testing.T) {
	w := productWorker()
	one, two := value.Int(1), value.Int(2)
	both := w.Pool.Keep(w.Pool.Set([]value.Word{two, one}))
	row := state.View{both, both, both, 0}
	mark := w.Pool.Mark()
	tuples := w.Pool.Items(w.get(3, row))
	if len(tuples) != 8 {
		t.Fatal(tuples)
	}
	for j, x := range tuples {
		row[3] = x
		if ok, err := w.Predicate(5, row); err != nil || !ok {
			t.Fatal(j, err)
		}
		if j > 0 && w.Pool.Compare(tuples[j-1], x) >= 0 {
			t.Fatal("unsorted product")
		}
		if !w.Pool.Sequence(x) || len(w.Pool.Items(x)) != 6 {
			t.Fatal(x)
		}
	}
	w.Pool.Reset(mark)
	row[3] = w.Pool.Tuple([]value.Word{one, two})
	if ok, err := w.Predicate(5, row); err != nil || ok {
		t.Fatal(err)
	}
	// TLC evaluates the operand, but checks its type only on a lookup.
	row[2] = one
	if ok, err := w.Predicate(5, row); err != nil || ok {
		t.Fatal("wrong arity", ok, err)
	}
	row[3] = w.Pool.Tuple([]value.Word{one, two, one})
	if _, err := w.Predicate(5, row); err == nil {
		t.Fatal("invalid third factor missed")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	w.Context = ctx
	row[2] = both
	if _, err := w.Predicate(6, row); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func BenchmarkCartesianProduct(b *testing.B) {
	w := productWorker()
	xs := w.Pool.Keep(w.Pool.Set([]value.Word{value.Int(1), value.Int(2), value.Int(3), value.Int(4)}))
	row := state.View{xs, xs, xs}
	mark := w.Pool.Mark()
	b.ReportAllocs()
	for b.Loop() {
		if w.get(6, row) != value.Int(64) {
			b.Fatal("wrong size")
		}
		w.Pool.Reset(mark)
	}
}

func TestCartesianString(t *testing.T) {
	w := productWorker()
	w.Pool.Strings = []string{"a", "é", "b", "aéb", "éb", "aéa", "aébb"}
	row := make(state.View, 4)
	for j := range 3 {
		row[j] = w.Pool.Set([]value.Word{value.String(uint32(j))})
	}
	for j := range 4 {
		row[3] = value.String(uint32(j + 3))
		if hit, err := w.Predicate(5, row); err != nil || hit != (j == 0) {
			t.Fatal(j, hit, err)
		}
	}
	if len(w.Pool.Strings) != 7 {
		t.Fatal("duplicated character strings")
	}
}

func BenchmarkCartesianString(b *testing.B) {
	w := productWorker()
	w.Pool.Strings = []string{"a", "é", "b", "aéb"}
	row := state.View{0, 0, 0, value.String(3)}
	for j := range 3 {
		row[j] = w.Pool.Keep(w.Pool.Set([]value.Word{value.String(uint32(j))}))
	}
	mark := w.Pool.Mark()
	b.ReportAllocs()
	for b.Loop() {
		if hit, err := w.Predicate(5, row); err != nil || !hit {
			b.Fatal(hit, err)
		}
		w.Pool.Reset(mark)
	}
}
