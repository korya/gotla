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

func counter() *Worker {
	return New(&p.Program{Variables: []string{"n"}, Steps: []p.Step{{}, {}}, Next: 2,
		Code: []p.Instr{{Op: p.Literal}, {Op: p.Current}, {Op: p.Literal, Value: 4}, {Op: p.Add, A: 1, B: 2}, {Op: p.Literal, Value: 12}, {Op: p.Mod, A: 3, B: 4}},
		Flow: []p.Instr{{Op: p.Bind}, {Op: p.Emit}, {Op: p.Bind, B: 5}, {Op: p.Emit}}, Locations: make([]source.Location, 6)})
}

func TestEnumeration(t *testing.T) {
	w := counter()
	ctx := t.Context()
	got := []value.Word{}
	emit := func(id state.ActionID, v state.View) error { got = append(got, v[0]); return nil }
	if err := w.Initial(ctx, emit); err != nil || got[0] != 0 {
		t.Fatal(err)
	}
	for i, want := range []value.Word{4, 8, 0} {
		if err := w.Next(ctx, state.View{got[i]}, emit); err != nil || got[i+1] != want {
			t.Fatal(err, got)
		}
	}
	stop := errors.New("stop")
	w.code.Flow = []p.Instr{{Op: p.Split, A: 3}, {Op: p.Bind}, {Op: p.Jump, A: 4}, {Op: p.Bind, B: 2}, {Op: p.Emit}}
	if err := w.Initial(ctx, func(state.ActionID, state.View) error { return stop }); err != stop || w.set[0] {
		t.Fatal(err)
	}
	got = nil
	if err := w.Initial(ctx, emit); err != nil || len(got) != 2 || got[0] != 0 || got[1] != 4 {
		t.Fatal(err, got)
	}
	w.code.Flow[3] = p.Instr{Op: p.Guard, B: 2}
	w.code.Code[2].Value = value.True
	if err := w.Initial(ctx, emit); err == nil {
		t.Fatal("missing assignment was hidden")
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if err := w.Initial(cancelled, emit); err != context.Canceled {
		t.Fatal(err)
	}
}

func TestOperands(t *testing.T) {
	w := counter()
	for _, tc := range []struct {
		op   p.Op
		x, y value.Word
		want value.Word
	}{
		{p.Less, 0, 4, value.True}, {p.Greater, 4, 0, value.True}, {p.LessEqual, 4, 4, value.True}, {p.GreaterEqual, 4, 4, value.True}, {p.Equal, value.True, value.False, value.False},
	} {
		w.code.Code[0].Value = tc.x
		w.code.Code[2].Value = tc.y
		w.code.Code[3] = p.Instr{Op: tc.op, A: 0, B: 2}
		if v, e := w.expr(3, nil); e != nil || v != tc.want {
			t.Fatal(tc, v, e)
		}
	}
	w.code.Code[3] = p.Instr{Op: p.And, B: 2}
	w.code.Args = []int{0, 1}
	w.code.Code[0].Value = value.False
	w.code.Code[1] = p.Instr{Op: p.Candidate}
	if ok, e := w.Predicate(3, nil); e != nil || ok {
		t.Fatal("expected short circuit")
	}
	w.code.Code[0].Value = value.True
	if _, e := w.Predicate(3, nil); e == nil {
		t.Fatal("unbound read")
	}
	for _, x := range []value.Word{value.True, value.Word(value.MaxInt << 2)} {
		if _, err := counter().expr(3, state.View{x}); err == nil {
			t.Fatal(x)
		}
	}
}

func BenchmarkNext(b *testing.B) {
	w := counter()
	ctx := b.Context()
	row := state.View{8}
	count := 0
	emit := func(_ state.ActionID, v state.View) error {
		count++
		if v[0] != 0 {
			b.Fatal(v)
		}
		return nil
	}
	for b.Loop() {
		if err := w.Next(ctx, row, emit); err != nil {
			b.Fatal(err)
		}
	}
	if count != b.N {
		b.Fatal(count)
	}
}
