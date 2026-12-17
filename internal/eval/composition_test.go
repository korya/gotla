package eval

import (
	"errors"
	"testing"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/state"
)

func doubleStep() *Worker {
	w := counter()
	w.code.Flow = append(w.code.Flow[:2],
		p.Instr{Op: p.Compose, A: 5, B: 7},
		p.Instr{Op: p.Bind, B: 5}, p.Instr{Op: p.Emit},
		p.Instr{Op: p.Bind, B: 5}, p.Instr{Op: p.Emit},
		p.Instr{Op: p.Emit})
	return w
}

func TestComposition(t *testing.T) {
	w := doubleStep()
	stop := errors.New("stop")
	if err := w.Next(t.Context(), state.View{0}, func(state.ActionID, state.View) error { return stop }); err != stop {
		t.Fatal(err)
	}
	// Interrupted enumeration must unwind both operands and the caller.
	count := 0
	if err := w.Next(t.Context(), state.View{4}, func(id state.ActionID, row state.View) error {
		count++
		if row[0] != 0 || id != 1 {
			t.Fatal(id, row)
		}
		return nil
	}); err != nil || count != 1 {
		t.Fatal(err, count)
	}
}

func BenchmarkComposition(b *testing.B) {
	w := doubleStep()
	ctx, row := b.Context(), state.View{4}
	count := 0
	emit := func(_ state.ActionID, v state.View) error {
		if v[0] != 0 {
			b.Fatal(v)
		}
		count++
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
