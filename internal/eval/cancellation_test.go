package eval

import (
	"context"
	"errors"
	"testing"
	"time"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

// Trigger cancellation immediately after the first successful check.
// Count how many more loop polls precede the first observed error.
func TestPollInterval(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	w := New(&p.Program{})
	w.Context = ctx
	w.poll()
	cancel()
	n := 0
	err := func() (err error) {
		defer catch(&err)
		for n = 1; n <= pollInterval; n++ {
			w.poll()
		}
		return
	}()
	if !errors.Is(err, context.Canceled) || n != pollInterval {
		t.Fatal(n, err)
	}
}

// A cancellation during output must be visible before another output,
// even if the loop still has a positive poll budget.
func TestCancelOutput(t *testing.T) {
	c := &p.Program{Composite: true, Locals: 1, Variables: []string{"s"},
		Bounds: []p.Bound{{Domain: 0, Slots: []int{0}}}, Args: []int{0, 2},
		Code: []p.Instr{{Op: p.Current}, {Op: p.Local}, {Op: p.Print, A: 1, Effect: true}, {Op: p.ForAll, B: 2, Effect: true}}}
	w := NewPlanned(&p.Plan{Program: c})
	row := state.View{w.Pool.Set([]value.Word{value.Int(1), value.Int(2)})}
	mark := w.Pool.Mark()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	w.Context = ctx
	calls := 0
	w.Print = func(x value.Word) error { calls++; cancel(); return nil }
	if _, err := w.Predicate(3, row); !errors.Is(err, context.Canceled) || calls != 1 || mark != w.Pool.Mark() {
		t.Fatal(err, calls)
	}
	// Reusing a worker after cancellation must not reuse an old deadline.
	w.Context = context.Background()
	w.Print = func(x value.Word) error { calls++; return nil }
	if ok, err := w.Predicate(3, row); err != nil || !ok || calls != 3 {
		t.Fatal(err, calls)
	}
	ctx, stop := context.WithDeadline(context.Background(), time.Now().Add(-time.Minute))
	defer stop()
	w.Context = ctx
	if _, err := w.Predicate(3, row); !errors.Is(err, context.DeadlineExceeded) || calls != 3 {
		t.Fatal(err, calls)
	}
}

func BenchmarkPoll(b *testing.B) {
	ctx, cancel := context.WithCancel(b.Context())
	defer cancel()
	w := New(&p.Program{})
	w.Context = ctx
	for b.Loop() {
		for range 1024 {
			w.poll()
		}
	}
}
