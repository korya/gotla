package optimize

import (
	"testing"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/value"
)

func TestInvariantMemoPlan(t *testing.T) {
	for name, edit := range map[string]func(*p.Program){
		"one variable":  nil,
		"two variables": func(c *p.Program) { c.Code[1] = p.Instr{Op: p.Current} },
		"free local":    func(c *p.Program) { c.Code[1] = p.Instr{Op: p.Local} },
		"successor":     func(c *p.Program) { c.Code[0].Op = p.After },
		"effect":        func(c *p.Program) { c.Code[2].Effect = true },
		"model output":  func(c *p.Program) { c.Effects = true },
		"projected":     func(c *p.Program) { c.View = []int{1} },
		"computed view": func(c *p.Program) { c.ComputedView = &p.Rule{Expr: 0} },
		"symmetry":      func(c *p.Program) { c.Symmetry = []int{1} },
		"small":         func(c *p.Program) { c.Code[3].B = 2 },
	} {
		t.Run(name, func(t *testing.T) {
			c := &p.Program{
				Composite: true, Locals: 1, Variables: []string{"other", "x"},
				Code: []p.Instr{
					{Op: p.Current, A: 1}, {Value: value.Int(1)}, {Op: p.Apply, A: 0, B: 1},
					{Op: p.And, A: 0, B: 4},
				},
				Args: []int{2, 2, 2, 2}, Invariants: []p.Rule{{Name: "Inv", Expr: 3}},
			}
			if edit != nil {
				edit(c)
			}
			plan, err := Analyze(t.Context(), c)
			if err != nil {
				t.Fatal(err)
			}
			memo := plan.InvariantMemo
			if edit == nil {
				if memo == nil || memo.Expr != 3 || memo.Variable != 1 {
					t.Fatal(memo)
				}
			} else if memo != nil {
				t.Fatal(memo)
			}
		})
	}
}
