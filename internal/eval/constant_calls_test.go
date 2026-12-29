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

func TestRecursiveCall(t *testing.T) {
	plan := nestedPlan()
	row := state.View{value.Int(7)}
	for range 2 {
		w := NewPlanned(plan)
		if w.get(2, row) != row[0] || w.exec.recursive != nil {
			t.Fatal("ordinary call allocated recursive table")
		}
		w.depth = 1
		clear(w.saved)
		if w.get(2, row) != row[0] || !w.saved[0] {
			t.Fatal("shared ordinary result")
		}
		w.depth = 255
		clear(w.saved)
		if w.get(2, row) != row[0] || w.saved[0] {
			t.Fatal("missed across depths")
		}
		slot, hit := w.exec.recursive.slot(3, row[0])
		if !hit {
			t.Fatal("missing entry")
		}
		for _, other := range []memoEntry{{4, row[0], value.False}, {3, value.True, value.False}} {
			*slot = other
			if w.get(2, row) != row[0] || *slot != other {
				t.Fatal("collision", *slot)
			}
		}
		for i := range maxCalls + 52 {
			x := value.Int(i)
			if w.get(2, state.View{x}) != x {
				t.Fatal(i)
			}
		}
		if w.exec.calls != nil {
			t.Fatal("recursive use of ordinary map")
		}
		w.depth = 0
		slot, _ = w.exec.unarySlot(1, row[0])
		*slot = memoEntry{2, row[0], value.False}
		if w.get(2, row) != row[0] || len(w.exec.calls) != 1 {
			t.Fatal("ordinary fallback unavailable")
		}
	}
}

func TestRecursivePublication(t *testing.T) {
	// Arrange a real collision between the outer call and its inner helper.
	plan := nestedPlan()
	plan.Program.Code[1] = p.Instr{Op: p.Literal, Value: value.True}
	plan.Program.Code[3] = p.Instr{Op: p.Not, A: 2}
	plan.Program.Code[4].Value = 3
	plan.Calls[4] = []int{0}
	w := NewPlanned(plan)
	w.depth = 1
	// Supply the inner call with a distinct scalar key, keeping its Boolean body.
	plan.Program.Code = append(plan.Program.Code, p.Instr{Op: p.Literal})
	plan.Calls[2] = []int{5}
	var table memoTable
	outer, _ := table.slot(5, value.True)
	for i := range 4096 {
		x := value.Int(i)
		if inner, _ := table.slot(3, x); inner == outer {
			plan.Program.Code[5].Value = x
			if w.get(4, state.View{value.True}) != value.False {
				t.Fatal("outer result")
			}
			if slot, ok := w.exec.recursive.slot(3, x); !ok || slot.out != value.True {
				t.Fatal("inner entry overwritten")
			}
			return
		}
	}
	t.Fatal("no collision")
}

func BenchmarkRecursiveCall(b *testing.B) {
	for _, mode := range []string{"hit", "overflow", "collision", "crowding"} {
		b.Run(mode, func(b *testing.B) {
			w := NewPlanned(nestedPlan())
			w.depth = 1
			row := state.View{value.Int(4)}
			w.get(2, row)
			if mode == "collision" || mode == "overflow" {
				row[0] = value.Int(345)
				w.get(2, row)
			}
			i := 0
			b.ReportAllocs()
			for b.Loop() {
				switch mode {
				case "collision":
					// Alternate two keys that collide in both tables.
					row[0] = value.Int([2]int{2588, 345}[i&1])
					i++
				case "crowding":
					row[0] = value.Int(i % 2100)
					i++
				}
				if w.get(2, row) != row[0] {
					b.Fatal("wrong result")
				}
			}
		})
	}
}
