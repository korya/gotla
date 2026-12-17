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

func domainWorker(op p.Op) *Worker {
	return New(&p.Program{
		Composite: true, Locals: 1, Locations: make([]source.Location, 3),
		Code:        []p.Instr{{Op: p.Current}, {Op: p.Current, A: 1}, {Op: p.InDomain}},
		DomainTests: []p.DomainTest{{Op: p.FunctionSpace, Expr: 1, Parts: []p.DomainTest{{Op: op}}}},
	})
}

func TestDomainMembership(t *testing.T) {
	for _, op := range []p.Op{p.InNat, p.InInt} {
		w := domainWorker(op)
		keys := []value.Word{value.Int(1), value.Int(2)}
		choices := []value.Word{value.Int(-1), value.Int(0), value.Int(1), value.Model(0)}
		for i, a := range choices {
			for j, b := range choices {
				for size := 0; size <= 2; size++ {
					row := state.View{w.Pool.Tuple([]value.Word{a, b}), w.Pool.Set(keys[:size])}
					mark := w.Pool.Mark()
					ok, err := w.Predicate(2, row)
					want := size == 2 && i < 3 && j < 3 && (op == p.InInt || i > 0 && j > 0)
					if err != nil || ok != want || w.Pool.Mark() != mark {
						t.Fatalf("op %v values %v,%v keys %d got %t, %v want %t", op, a, b, size, ok, err, want)
					}
					w.Pool.Reset(0)
				}
			}
		}
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		w.Context = ctx
		if _, err := w.Predicate(2, state.View{w.Pool.Tuple(nil), w.Pool.Set(nil)}); !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	}
}

func sequenceDomainWorker() *Worker {
	w := domainWorker(p.InSequence)
	w.code.SequenceTests = []p.SequenceTest{{Depth: 1, Keys: -1, Element: p.DomainNat}}
	return w
}

func TestNestedSequenceDomain(t *testing.T) {
	w := sequenceDomainWorker()
	for _, n := range []int{-1, 0, 1} {
		q := w.Pool.Tuple([]value.Word{value.Int(n)})
		row := state.View{w.Pool.Tuple([]value.Word{q}), w.Pool.Set([]value.Word{value.Int(1)})}
		mark := w.Pool.Mark()
		if ok, err := w.Predicate(2, row); err != nil || ok != (n >= 0) || w.Pool.Mark() != mark {
			t.Fatal(n, ok, err)
		}
		w.Pool.Reset(0)
	}
}

func BenchmarkNestedSequenceDomain(b *testing.B) {
	w := sequenceDomainWorker()
	q := w.Pool.Tuple([]value.Word{value.Int(1), value.Int(2)})
	row := state.View{w.Pool.Keep(w.Pool.Tuple([]value.Word{q})), w.Pool.Keep(w.Pool.Set([]value.Word{value.Int(1)}))}
	w.Pool.Reset(0)
	b.ReportAllocs()
	for b.Loop() {
		if ok, err := w.Predicate(2, row); err != nil || !ok {
			b.Fatal(err)
		}
	}
}

func BenchmarkDomainMembership(b *testing.B) {
	w := domainWorker(p.InNat)
	items := make([]value.Word, 32)
	for i := range items {
		items[i] = value.Int(i + 1)
	}
	row := state.View{w.Pool.Keep(w.Pool.Tuple(items)), w.Pool.Keep(w.Pool.Set(items))}
	w.Pool.Reset(0)
	b.ReportAllocs()
	for b.Loop() {
		if ok, err := w.Predicate(2, row); err != nil || !ok {
			b.Fatal(err)
		}
	}
}
