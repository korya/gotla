package eval

import (
	"slices"
	"testing"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

// Read a lazy tuple for the first time inside a nested body. Both
// enclosing bodies must protect it until the argument goes out of scope.
func TestNestedScratch(t *testing.T) {
	for _, tc := range []struct {
		name           string
		post, multiple bool
	}{
		{"current", false, false}, {"successor", true, false},
		{"outer then inner", false, true}, {"successor then current", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code := &p.Program{Composite: true, Locals: 4, PostArgs: tc.post, Variables: []string{"x"}, Args: []int{0},
				Code: []p.Instr{{Op: p.Current}, {Op: p.Tuple, B: 1}, {Op: p.Save, A: 0, B: 1}, {Op: p.Save, A: 3, B: 1}}}
			if tc.post {
				code.Code[2].Value = 1
			}
			for _, w := range []*Worker{New(code), NewPlanned(&p.Plan{Program: code})} {
				from := state.View{value.Int(4)}
				want := from[0]
				if tc.post {
					w.after = state.BorrowTarget(state.View{value.Int(5)}, nil)
					want = w.after.Read()[0]
				}
				w.Pool.Alloc(value.Set, smallWords+1)
				outer := w.markBody()
				w.Pool.Set(nil)
				inner := w.markBody()
				arg := w.get(2, from)
				if tc.multiple {
					w.get(3, from) // A later inner save must not hide the outer one.
				}
				w.recycle(inner, 2)
				w.recycle(outer, 1)
				w.Pool.Set(nil)
				w.Pool.Set(nil)
				if got := w.get(2, from); got != arg || !slices.Equal(w.Pool.Items(got), []value.Word{value.Int(1), want}) {
					t.Fatal("lost lazy argument", w.Pool.Items(got))
				}
				next := w.markBody()
				w.get(2, from)
				w.Pool.Set(nil)
				w.recycle(next, 1)
				if w.Pool.Mark() != next.scratch {
					t.Fatal("older value pinned new scratch")
				}
				// Only a slot local to the new body changes.
				w.saved[3] = false
				w.get(3, from)
				w.recycle(next, 1)
				if w.Pool.Mark() != next.scratch {
					t.Fatal("inner slot pinned new scratch")
				}
			}
		})
	}
}

func TestEnabledScratch(t *testing.T) {
	// ENABLED forces an outer argument while evaluating a guard in its
	// probe worker. The enclosing worker must observe that save too.
	code := &p.Program{Composite: true, Locals: 2, Variables: []string{"x"}, Args: []int{0},
		Code: []p.Instr{{Op: p.Current}, {Op: p.Tuple, B: 1}, {Op: p.Save, B: 1}, {Op: p.Equal, A: 2, B: 1}, {Op: p.Probe, B: int(p.Current)}},
		Flow: []p.Instr{{Op: p.Guard, B: 3}, {Op: p.TestEnabled}}}
	w := New(code)
	from := state.View{value.Int(7)}
	w.Pool.Alloc(value.Set, smallWords+1)
	mark := w.markBody()
	if !w.yes(4, from) || !w.saved[0] {
		t.Fatal("probe did not force the argument")
	}
	w.recycle(mark, 1)
	w.Pool.Set(nil)
	if !slices.Equal(w.Pool.Items(w.get(2, from)), []value.Word{value.Int(1), value.Int(7)}) {
		t.Fatal("lost probe's argument")
	}
}
