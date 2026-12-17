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
		SequenceTests: []p.SequenceTest{{Depth: 1, Keys: -1, Element: p.DomainNat}},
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

// SubSeq(q,2,5) followed by SelectSeq(..., LAMBDA x: x < 3).
func sequenceWorker() *Worker {
	return New(&p.Program{
		Composite: true, Locals: 1,
		Args: []int{0, 1, 2},
		Code: []p.Instr{
			{Op: p.Current}, {Value: value.Int(2)}, {Value: value.Int(5)},
			{Op: p.SubSeq, B: 3}, {Op: p.Local}, {Value: value.Int(3)},
			{Op: p.Less, A: 4, B: 5}, {Op: p.SelectSeq, A: 3, B: 6},
			{Op: p.Current, A: 1}, {Op: p.Equal, A: 7, B: 8},
		},
	})
}

func TestSequenceOperations(t *testing.T) {
	w := sequenceWorker()
	one, two, three := value.Int(1), value.Int(2), value.Int(3)
	q := w.Pool.Keep(w.Pool.Tuple([]value.Word{one, two, three, one, two, one}))
	want := w.Pool.Keep(w.Pool.Tuple([]value.Word{two, one, two}))
	mark := w.Pool.Mark()
	for _, v := range []value.Word{want, q, want} {
		ok, err := w.Predicate(9, state.View{q, v})
		if err != nil || ok != (v == want) || w.Pool.Mark() != mark {
			t.Fatal(ok, err, w.Pool.Mark())
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	w.Context = ctx
	if _, err := w.Predicate(9, state.View{q, want}); !errors.Is(err, context.Canceled) || w.Pool.Mark() != mark {
		t.Fatal(err)
	}
}

func BenchmarkSequenceOperations(b *testing.B) {
	w := sequenceWorker()
	w.code.Code[2].Value = value.Int(65)
	items := make([]value.Word, 66)
	var kept []value.Word
	for j := range items {
		items[j] = value.Int(j % 4)
		if j >= 1 && j < 65 && j%4 < 3 {
			kept = append(kept, items[j])
		}
	}
	row := state.View{w.Pool.Keep(w.Pool.Tuple(items)), w.Pool.Keep(w.Pool.Tuple(kept))}
	b.ReportAllocs()
	for b.Loop() {
		if ok, err := w.Predicate(9, row); err != nil || !ok {
			b.Fatal(ok, err)
		}
	}
}
