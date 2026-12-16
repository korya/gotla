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

func TestSequenceMembership(t *testing.T) {
	w := New(&p.Program{
		Composite: true, Locations: []source.Location{{}, {}, {Line: 7}},
		Code:          []p.Instr{{Op: p.Current}, {Op: p.Current, A: 1}, {Op: p.InSequence}},
		SequenceTests: []p.SequenceTest{{Depth: 1, Keys: -1, Element: 1}},
	})
	one, two := value.Int(1), value.Int(2)
	q := w.Pool.Keep(w.Pool.Tuple([]value.Word{one, two, one}))
	both := w.Pool.Keep(w.Pool.Set([]value.Word{one, two}))
	only := w.Pool.Keep(w.Pool.Set([]value.Word{one}))
	mark := w.Pool.Mark()
	for _, set := range []value.Word{both, only, both} {
		ok, err := w.Predicate(2, state.View{q, set})
		if err != nil || ok != (set == both) || w.Pool.Mark() != mark {
			t.Fatal(set, ok, err)
		}
	}
	var e *source.Error
	if _, err := w.Predicate(2, state.View{one, both}); !errors.As(err, &e) || e.Kind != "evaluation" || e.Location.Line != 7 {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	w.Context = ctx
	if _, err := w.Predicate(2, state.View{q, both}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func BenchmarkSequenceMembership(b *testing.B) {
	w := New(&p.Program{
		Composite:     true,
		Code:          []p.Instr{{Op: p.Current}, {Op: p.InSequence}},
		SequenceTests: []p.SequenceTest{{Depth: 1, Keys: -1, Element: p.SequenceNat}},
	})
	items := make([]value.Word, 32)
	for j := range items {
		items[j] = value.Int(j)
	}
	row := state.View{w.Pool.Keep(w.Pool.Tuple(items))}
	b.ReportAllocs()
	for b.Loop() {
		if ok, err := w.Predicate(1, row); err != nil || !ok {
			b.Fatal(err)
		}
	}
}
