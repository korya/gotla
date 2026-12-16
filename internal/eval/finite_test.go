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

func TestIsFiniteSet(t *testing.T) {
	w := New(&p.Program{Composite: true, Locations: []source.Location{{}, {File: "Probe.tla", Line: 7}}, Code: []p.Instr{{Op: p.Current}, {Op: p.IsFiniteSet}}})
	set := w.Pool.Keep(w.Pool.Set([]value.Word{value.Int(2)}))
	for _, x := range []value.Word{set, value.Int(1), value.String(0), value.Model(1), value.True, set} {
		ok, err := w.Predicate(1, state.View{x})
		if x == set {
			if err != nil || !ok {
				t.Fatal(x, ok, err)
			}
		} else {
			var e *source.Error
			if ok || !errors.As(err, &e) || e.Kind != "evaluation" || e.Location.Line != 7 {
				t.Fatal(x, ok, err)
			}
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	w.Context = ctx
	if _, err := w.Predicate(1, state.View{set}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestFiniteConstant(t *testing.T) {
	// A check may succeed on a huge constant that a later operation
	// still cannot enumerate. It must leave the value cache untouched.
	c := &p.Program{Composite: true, Fixed: 1, Locations: make([]source.Location, 6), Code: []p.Instr{
		{Value: value.Int(1)}, {Value: value.Int(1000000000)}, {Op: p.Range, A: 0, B: 1},
		{Op: p.Fixed, A: 2}, {Op: p.Product, A: 3, B: 3}, {Op: p.IsFiniteSet, A: 4},
	}}
	w := New(c)
	if ok, err := w.Predicate(5, nil); err != nil || !ok || w.ready[0] || !w.finite[0] || w.Pool.Mark() != 0 {
		t.Fatal(ok, err)
	}
	var e *source.Error
	if _, err := w.Predicate(3, nil); !errors.As(err, &e) || e.Kind != "unsupported" {
		t.Fatal(err)
	}
}

func BenchmarkIsFiniteSet(b *testing.B) {
	w := New(&p.Program{Composite: true, Code: []p.Instr{{Op: p.Current}, {Op: p.IsFiniteSet}}})
	row := state.View{w.Pool.Keep(w.Pool.Set([]value.Word{value.Int(1), value.Int(2)}))}
	b.ReportAllocs()
	for b.Loop() {
		if ok, err := w.Predicate(1, row); err != nil || !ok {
			b.Fatal(err)
		}
	}
}
