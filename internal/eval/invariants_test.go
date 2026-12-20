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

func pairInvariant(n int) (*Worker, p.InvariantClause, state.View) {
	// ∀ i,j ∈ Keys : x[i] <= y[j]
	c := &p.Program{Composite: true, Locals: 2, Fixed: 1, Variables: []string{"x", "y"},
		Bounds: []p.Bound{{Domain: 0, Slots: []int{0, 1}}}, Args: []int{0, 7}, Locations: make([]source.Location, 9),
		Code: []p.Instr{{Op: p.Fixed}, {Op: p.Local}, {Op: p.Local, A: 1}, {Op: p.Current}, {Op: p.Current, A: 1},
			{Op: p.Apply, A: 3, B: 1}, {Op: p.Apply, A: 4, B: 2}, {Op: p.LessEqual, A: 5, B: 6}, {Op: p.ForAll, B: 2}}}
	clause := p.InvariantClause{Expr: 8, Reads: 3, Indexed: [2]uint64{1, 2}}
	w := NewPlanned(&p.Plan{Program: c, InvariantClauses: []p.InvariantClause{clause}})
	keys := make([]value.Word, n)
	for j := range keys {
		keys[j] = value.Int(j + 1)
	}
	w.fixed[0], w.ready[0] = w.Pool.Keep(w.Pool.Set(keys)), true
	return w, clause, state.View{pairMap(w, n, 0, 0), pairMap(w, n, 0, 0)}
}

func pairMap(w *Worker, n, at, x int) value.Word {
	v, a := w.Pool.Alloc(value.Mapping, 2*n)
	for i := 1; i <= n; i++ {
		a[2*i-2] = value.Int(i)
		if at == i {
			a[2*i-1] = value.Int(x)
		}
	}
	return w.Pool.Keep(v)
}

func TestChangedPairs(t *testing.T) {
	for _, n := range []int{1, 5, 64, 65} {
		w, c, from := pairInvariant(n)
		if len(w.InvariantClauses()) != 1 || New(w.code).InvariantClauses() != nil {
			t.Fatal("incorrect plan selection")
		}
		for _, to := range []state.View{
			from,
			{pairMap(w, n, n, -1), from[1]},
			{pairMap(w, n, n, 1), from[1]},
			{from[0], pairMap(w, n, n, -1)},
			{pairMap(w, n, 1, 1), pairMap(w, n, 1, 1)},
			{pairMap(w, n-1, 0, 0), from[1]},
			{from[0], value.True},
		} {
			mark := w.Pool.Mark()
			want, e := w.Predicate(c.Expr, to)
			got, err := w.ChangedPairs(c, from, to)
			if want != got || (e == nil) != (err == nil) || e != nil && e.Error() != err.Error() || mark != w.Pool.Mark() {
				t.Fatal(n, to, want, e, got, err)
			}
		}
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		w.Context = ctx
		if _, err := w.ChangedPairs(c, from, from); !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	}
}

func BenchmarkChangedPairs(b *testing.B) {
	w, c, from := pairInvariant(16)
	to := state.View{pairMap(w, 16, 16, -1), from[1]}
	b.Run("full", func(b *testing.B) {
		for b.Loop() {
			if ok, err := w.Predicate(c.Expr, to); !ok || err != nil {
				b.Fatal(ok, err)
			}
		}
	})
	b.Run("delta", func(b *testing.B) {
		for b.Loop() {
			if ok, err := w.ChangedPairs(c, from, to); !ok || err != nil {
				b.Fatal(ok, err)
			}
		}
	})
}
