package optimize

import (
	"testing"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/value"
)

// CHOOSE i \in 0..2 : i + 0 = x + 0, with a fresh binder at each use.
func repeatedChoice() *p.Program {
	c := &p.Program{Composite: true, Locals: 3, Variables: []string{"x", "y"},
		Bounds: []p.Bound{{Domain: 2, Slots: []int{0}}, {Domain: 2, Slots: []int{1}}},
		Args:   []int{0, 7, 1, 12},
		Code:   []p.Instr{{}, {Value: value.Int(2)}, {Op: p.Range, A: 0, B: 1}}}
	for slot := range 2 {
		j := len(c.Code)
		c.Code = append(c.Code, p.Instr{Op: p.Local, A: slot}, p.Instr{Op: p.Current},
			p.Instr{Op: p.Add, A: j}, p.Instr{Op: p.Add, A: j + 1}, p.Instr{Op: p.Equal, A: j + 2, B: j + 3})
	}
	c.Code = append(c.Code, p.Instr{Op: p.Choose, B: 2}, p.Instr{Op: p.Choose, A: 2, B: 4})
	return c
}

func TestChoiceReuse(t *testing.T) {
	for _, tc := range []struct {
		name           string
		edit           func(*p.Program)
		objects, pairs int
	}{
		{"renamed binder", func(*p.Program) {}, 2, 1},
		{"primed", func(c *p.Program) { c.Code[9].Op = p.After }, 2, 0},
		{"other instance", func(c *p.Program) { c.Code[9].A = 1 }, 2, 0},
		{"captured local", func(c *p.Program) { c.Code[9] = p.Instr{Op: p.Local, A: 2} }, 2, 0},
		{"effect", func(c *p.Program) { c.Code[10].Effect = true }, 1, 0},
		{"different bounds", func(c *p.Program) { c.Code = append(c.Code, p.Instr{Op: p.Range, A: 0, B: 0}); c.Bounds[1].Domain = 15 }, 2, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := repeatedChoice()
			tc.edit(c)
			plan, err := Analyze(t.Context(), c)
			if err != nil || len(plan.Objects) != tc.objects || plan.PairSlots != tc.pairs {
				t.Fatal(plan, err)
			}
			for _, r := range plan.Objects {
				if r.PairSlot != tc.pairs || r.Count != 1 {
					t.Fatal(r)
				}
			}
			if c.Code[13].ObjectSlot != 0 {
				t.Fatal("modified shared code")
			}
		})
	}
}

func TestSelectDependencies(t *testing.T) {
	// [i \in D |-> Len(SelectSeq(s, LAMBDA v: v = i + y'))]
	c := &p.Program{Composite: true, Locals: 2, Args: []int{0, 8}, Bounds: []p.Bound{{Domain: 0, Slots: []int{0}}},
		Code: []p.Instr{{Op: p.Fixed}, {Op: p.Current}, {Op: p.Local, A: 1}, {Op: p.Local},
			{Op: p.After, A: 1}, {Op: p.Add, A: 3, B: 4}, {Op: p.Equal, A: 2, B: 5},
			{Op: p.SelectSeq, A: 1, B: 6, Value: 1}, {Op: p.Length, A: 7}, {Op: p.Function, B: 2}}}
	plan, err := Analyze(t.Context(), c)
	want := [3]p.Input{{Op: p.Current}, {Op: p.After, Slot: 1}}
	if err != nil || len(plan.Objects) != 1 || plan.Objects[0].Count != 2 || plan.Objects[0].Keys != want {
		t.Fatal(plan, err)
	}
	c.Code[6].Effect = true
	plan, err = Analyze(t.Context(), c)
	if err != nil || len(plan.Objects) != 0 {
		t.Fatal(plan, err)
	}
	c.Code[6].Effect = false
	c.Code[7].B = -1
	plan, err = Analyze(t.Context(), c)
	if err != nil || len(plan.Objects) != 0 {
		t.Fatal(plan, err)
	}
}

func BenchmarkChoicePlan(b *testing.B) {
	c := repeatedChoice()
	for b.Loop() {
		plan, err := Analyze(b.Context(), c)
		if err != nil || plan.PairSlots != 1 {
			b.Fatal(plan, err)
		}
	}
}

// {s \in SUBSET x' : Cardinality(s) + k = x + 1}
func TestPowerDependencies(t *testing.T) {
	c := &p.Program{Composite: true, Locals: 2, Variables: []string{"x"},
		Bounds: []p.Bound{{Domain: 1, Slots: []int{0}}}, Args: []int{0, 9},
		Code: []p.Instr{{Op: p.Candidate}, {Op: p.Power}, {Op: p.Local}, {Op: p.Size, A: 2}, {Op: p.Local, A: 1}, {Op: p.Add, A: 3, B: 4},
			{Op: p.Current}, {Value: value.Int(1)}, {Op: p.Add, A: 6, B: 7}, {Op: p.Equal, A: 5, B: 8}, {Op: p.Filter, B: 2}}}
	plan, err := Analyze(t.Context(), c)
	want := [3]p.Input{{Op: p.Candidate}, {Op: p.Local, Slot: 1}, {Op: p.Current}}
	if err != nil || len(plan.Objects) != 1 || plan.Objects[0].Keys != want || plan.Objects[0].Count != 3 || plan.Program.Code[10].ObjectSlot == 0 || c.Code[10].ObjectSlot != 0 {
		t.Fatal(plan, err)
	}
	for _, op := range []p.Op{p.After, p.Print, p.Candidate} {
		c.Code[7] = p.Instr{Op: op, A: 1}
		plan, err = Analyze(t.Context(), c)
		if err != nil || len(plan.Objects) != 0 {
			t.Fatal(op, plan, err)
		}
	}
	c.Code[7] = p.Instr{Value: value.Int(1)}
	c.Code[9].Effect = true
	if plan, err = Analyze(t.Context(), c); err != nil || len(plan.Objects) != 0 {
		t.Fatal("effectful test", plan, err)
	}
	c.Code[9].Effect = false
	c.Code[10].Op = p.Choose
	if plan, err = Analyze(t.Context(), c); err != nil || len(plan.Objects) != 0 {
		t.Fatal("candidate outside filter", plan, err)
	}
}

func TestSortDependencies(t *testing.T) {
	// The sorted sequence depends on s and y', never on the final
	// contents of the two comparator slots from an earlier sort.
	c := &p.Program{Composite: true, Locals: 3, Args: []int{0, 8}, Bounds: []p.Bound{{Domain: 0, Slots: []int{0}}},
		Code: []p.Instr{{Op: p.Fixed}, {Op: p.Current}, {Op: p.Local, A: 1}, {Op: p.Local, A: 2},
			{Op: p.After, A: 1}, {Op: p.Add, A: 3, B: 4}, {Op: p.Less, A: 2, B: 5},
			{Op: p.SortSeq, A: 1, B: 6, Value: 1}, {Op: p.Length, A: 7}, {Op: p.Function, B: 2}}}
	plan, err := Analyze(t.Context(), c)
	want := [3]p.Input{{Op: p.Current}, {Op: p.After, Slot: 1}}
	if err != nil || len(plan.Objects) != 1 || plan.Objects[0].Count != 2 || plan.Objects[0].Keys != want {
		t.Fatal(plan, err)
	}
	c.Code[6].Effect = true
	plan, err = Analyze(t.Context(), c)
	if err != nil || len(plan.Objects) != 0 {
		t.Fatal(plan, err)
	}
}
