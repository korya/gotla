package optimize

import (
	"testing"

	p "github.com/korya/gotla/internal/program"
)

// Choose r from SUBSET x subject to r ⊆ (x ∪ outer).
func subsetAction() *p.Program {
	return &p.Program{Composite: true, Locals: 2, Variables: []string{"x"},
		Bounds: []p.Bound{{Domain: 1, Slots: []int{1}}},
		Code:   []p.Instr{{Op: p.Current}, {Op: p.Power}, {Op: p.Local, A: 1}, {Op: p.Local}, {Op: p.Union, A: 0, B: 3}, {Op: p.Subset, A: 2, B: 4}},
		Flow:   []p.Instr{{Op: p.Each}, {Op: p.Guard, B: 5}, {Op: p.Bind, B: 2}, {Op: p.Emit}},
	}
}

func TestSubsetGuards(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*p.Program)
		want bool
	}{
		{"outer local", func(c *p.Program) {}, true},
		{"current", func(c *p.Program) { c.Code[5].B = 0 }, true},
		{"fixed", func(c *p.Program) {
			c.Code[3] = p.Instr{Op: p.Set}
			c.Code[4] = p.Instr{Op: p.Fixed, A: 3}
			c.Fixed = 1
		}, true},
		{"dependent union", func(c *p.Program) { c.Code[3].A = 1 }, false},
		{"unknown binding", func(c *p.Program) { c.Code[3] = p.Instr{Op: p.Candidate} }, false},
		{"successor", func(c *p.Program) { c.Code[3] = p.Instr{Op: p.After} }, false},
		{"effect in union", func(c *p.Program) { c.Code[3].Effect = true }, false},
		{"effectful guard", func(c *p.Program) { c.Code[5].Effect = true }, false},
		{"effectful domain", func(c *p.Program) { c.Code[1].Effect = true }, false},
		{"different local", func(c *p.Program) { c.Code[2].A = 0 }, false},
		{"tuple", func(c *p.Program) { c.Bounds[0].Tuple = true }, false},
		{"multiple slots", func(c *p.Program) { c.Bounds[0].Slots = []int{0, 1} }, false},
		{"ordinary set", func(c *p.Program) { c.Bounds[0].Domain = 0 }, false},
		{"different guard", func(c *p.Program) { c.Code[5].Op = p.Equal }, false},
		{"assignment", func(c *p.Program) { c.Flow[1].Op = p.Bind }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := subsetAction()
			tc.edit(c)
			plan, err := Analyze(t.Context(), c)
			if err != nil || plan.SubsetGuards[0] != tc.want {
				t.Fatal(err, plan)
			}
		})
	}
}

func BenchmarkSubsetGuards(b *testing.B) {
	c := subsetAction()
	for b.Loop() {
		plan, err := Analyze(b.Context(), c)
		if err != nil || !plan.SubsetGuards[0] {
			b.Fatal(err, plan)
		}
	}
}
