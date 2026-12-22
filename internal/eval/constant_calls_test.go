package eval

import (
	"testing"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

func nestedPlan() *p.Plan {
	// Outer(Inner(x)). Both operators return the argument through a lazy slot.
	c := &p.Program{Composite: true, Locals: 2, Variables: []string{"x"},
		Code: []p.Instr{{Op: p.Current}, {Op: p.Save, A: 0, B: 0}, {Op: p.CachedCall, A: 0, B: 1, Value: 1},
			{Op: p.Save, A: 1, B: 2}, {Op: p.CachedCall, A: 1, B: 2, Value: 3}},
		Calls: []p.Call{{Site: 2, Definition: 1, Args: []int{0}}, {Site: 4, Definition: 2, Args: []int{2}}}}
	return &p.Plan{Program: c, Calls: map[int][]int{2: {0}, 4: {2}}}
}

func TestNestedCall(t *testing.T) {
	plan := nestedPlan()
	for range 2 {
		t.Run("worker", func(t *testing.T) {
			t.Parallel()
			w := NewPlanned(plan)
			row := state.View{value.Int(42)}
			for j := 0; j < 3; j++ {
				clear(w.saved)
				w.reads = 0
				if w.get(4, row) != row[0] || w.reads&1 == 0 {
					t.Fatal("wrong result or missing read", j)
				}
				if w.saved[1] != (j < 2) || w.saved[0] != (j == 0) {
					t.Fatal("unexpected evaluation", j, w.saved)
				}
			}
			row[0] = value.Int(43)
			if w.get(4, row) != row[0] {
				t.Fatal("stale result")
			}
		})
	}
}

// A probe must never install a result, chase an unavailable argument or
// accept the other occupant of a direct slot.
func TestNestedProbe(t *testing.T) {
	w := NewPlanned(nestedPlan())
	x := value.Int(7)
	row := state.View{x}
	slot, _ := w.exec.unarySlot(1, x)
	if _, ok := w.peek(2, row, 16, true); ok || slot.def != 0 || w.saved[0] {
		t.Fatal("cold probe forced a call")
	}
	for _, entry := range []memoEntry{{2, x, value.True}, {1, value.Int(8), value.True}} {
		*slot = entry
		if _, ok := w.peek(2, row, 16, true); ok {
			t.Fatal("collision")
		}
		if got := w.get(2, row); got != x || *slot != entry {
			t.Fatal("collision fallback", got)
		}
	}
	*slot = memoEntry{1, x, x}
	if _, ok := w.peek(2, row, 16, false); ok {
		t.Fatal("relation filter followed call")
	}
	if _, ok := w.peek(2, row, 1, true); ok {
		t.Fatal("exhausted depth")
	}
	if got, ok := w.peek(2, row, 2, true); !ok || got != x {
		t.Fatal("warm entry")
	}
	if _, ok := w.peek(2, nil, 16, true); ok {
		t.Fatal("missing state")
	}
	w.code.Code[0].Effect = true
	if _, ok := w.peek(2, row, 16, true); ok {
		t.Fatal("effectful argument")
	}
	w.code.Code[0].Effect = false
	delete(w.exec.unary, 2)
	if _, ok := w.peek(2, row, 16, true); ok {
		t.Fatal("site without shared identity")
	}
}

func TestNestedFallback(t *testing.T) {
	for _, mode := range []string{"composite", "recursive", "post"} {
		t.Run(mode, func(t *testing.T) {
			plan := nestedPlan()
			plan.Program.PostArgs = true
			w := NewPlanned(plan)
			row := state.View{value.Int(3)}
			for range 3 {
				w.get(4, row)
			}
			clear(w.saved)
			switch mode {
			case "composite":
				row[0] = w.Pool.Set(row)
			case "recursive":
				w.depth = 1
			case "post":
				w.post = true
				w.after = state.BorrowTarget(state.View{value.Int(4)}, nil)
			}
			got := w.get(4, row)
			if mode == "post" {
				if got != value.Int(4) || w.postSaved[1] == 0 {
					t.Fatal("reused pre-state result")
				}
			} else if got != row[0] || !w.saved[1] {
				t.Fatal("wrong fallback", got)
			}
		})
	}
}

func BenchmarkNestedCall(b *testing.B) {
	for _, mode := range []string{"hit", "miss", "collision"} {
		b.Run(mode, func(b *testing.B) {
			w := NewPlanned(nestedPlan())
			row := state.View{value.Int(3)}
			for range 3 {
				w.get(4, row)
			}
			slot, _ := w.exec.unarySlot(1, row[0])
			switch mode {
			case "miss":
				*slot = memoEntry{}
			case "collision":
				*slot = memoEntry{2, row[0], value.False}
			}
			b.ReportAllocs()
			for b.Loop() {
				if mode == "miss" {
					*slot = memoEntry{}
				}
				if w.get(4, row) != row[0] {
					b.Fatal("wrong value")
				}
			}
		})
	}
}
