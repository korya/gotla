package eval

import (
	"testing"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

// Pick the requested number from {0,1}. Both choice sites share a Pair slot.
func choicePlan() *p.Plan {
	c := &p.Program{Composite: true, Locals: 1, Variables: []string{"x"},
		Args: []int{0, 1, 0, 5}, Bounds: []p.Bound{{Domain: 2, Slots: []int{0}}},
		Code: []p.Instr{
			{}, {Value: value.Int(1)}, {Op: p.Set, B: 2}, {Op: p.Local}, {Op: p.After},
			{Op: p.Equal, A: 3, B: 4}, {Op: p.Choose, A: 2, B: 4, ObjectSlot: 1},
			{Op: p.Choose, A: 2, B: 4, ObjectSlot: 2}, {Op: p.Equal, A: 6, B: 7},
		}, Locations: make([]source.Location, 9)}
	inputs := p.ObjectInputs{Keys: [3]p.Input{{Op: p.After}}, Count: 1, PairSlot: 1}
	return &p.Plan{Program: c, PairSlots: 1, Objects: []p.ObjectInputs{inputs, inputs}}
}

func TestChoiceCache(t *testing.T) {
	plan := choicePlan()
	w := NewPlanned(plan)
	state0, state1 := state.View{value.Int(0)}, state.View{value.Int(1)}
	w.after = state.BorrowTarget(state0, nil)
	if w.get(6, state1) != 0 || !w.exec.pairChoices[0].valid {
		t.Fatal("missing zero witness")
	}
	w.Pool.Reset(0)
	if w.get(7, state1) != 0 || w.Pool.Mark() != 0 {
		t.Fatal("recomputed equivalent choice")
	}
	w.after = state.BorrowTarget(nil, nil)
	clear(w.exec.pairChoices)
	for _, n := range []int{0, 1, 2, 0} {
		ok, err := w.Pair(8, state0, state.View{value.Int(n)})
		if (err != nil) != (n == 2) || ok != (n != 2) || w.exec.pairChoices[0].valid || w.after.Present() {
			t.Fatal(n, ok, err)
		}
	}

	// The first operand populates the slot before the second fails.
	plan.Program.Code = append(plan.Program.Code, p.Instr{Op: p.Div, A: 1, B: 0}, p.Instr{Op: p.Equal, A: 6, B: 9})
	plan.Program.Locations = make([]source.Location, len(plan.Program.Code))
	if _, err := w.Pair(10, state1, state0); err == nil || w.exec.pairChoices[0].valid || w.after.Present() {
		t.Fatal("failed transition left a cached result", err)
	}

	// Standalone lookups use stable inputs across predicates.
	plan = choicePlan()
	plan.Program.Code[4].Op = p.Current
	plan.Objects[0].Keys[0].Op = p.Current
	w = NewPlanned(plan)
	if w.get(6, state0) != 0 {
		t.Fatal("wrong choice")
	}
	w.Pool.Reset(0)
	if w.get(6, state0) != 0 || w.Pool.Mark() != 0 || w.get(6, state1) != value.Int(1) {
		t.Fatal("lost zero or reused stale value")
	}
	if NewPlanned(plan).exec.objects != nil {
		t.Fatal("shared worker cache")
	}
}

func TestBorrowedChoice(t *testing.T) {
	plan := choicePlan()
	// A successful choice can itself be a temporary sequence.
	c := plan.Program
	c.Code[2] = p.Instr{Op: p.After}
	c.Code[5] = p.Instr{Value: value.Bool(true)}
	w := NewPlanned(plan)
	for _, n := range []int{0, 1} {
		w.after = state.BorrowTarget(state.View{w.Pool.Set([]value.Word{w.Pool.Tuple([]value.Word{value.Int(n)})})}, nil)
		got := w.get(6, nil)
		if w.Pool.Items(got)[1] != value.Int(n) || w.exec.pairChoices[0].valid {
			t.Fatal("retained a borrowed result")
		}
		w.Pool.Reset(0)
	}
}

func BenchmarkPairChoices(b *testing.B) {
	w := NewPlanned(choicePlan())
	from, to := state.View{value.Int(1)}, state.View{value.Int(0)}
	b.ReportAllocs()
	for b.Loop() {
		if ok, err := w.Pair(8, from, to); err != nil || !ok {
			b.Fatal(ok, err)
		}
	}
}
