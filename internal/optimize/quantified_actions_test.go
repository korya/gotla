package optimize

import (
	"testing"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/value"
)

// One range with two bindings. The guard reads i via a saved argument
// and the only assignment updates a function at j.
func witnessProgram() *p.Program {
	return &p.Program{
		Variables: []string{"x"}, Locals: 4, Fixed: 1, Composite: true,
		Bounds: []p.Bound{{Domain: 3, Slots: []int{0, 1}}},
		Code: []p.Instr{
			{Value: value.Int(1)}, {Value: value.Int(4)}, {Op: p.Range, A: 0, B: 1}, {Op: p.Fixed, A: 2},
			{Op: p.Local}, {Op: p.Local, A: 1}, {Op: p.Save, A: 2, B: 4}, {Op: p.Less, A: 6, B: 1},
			{Op: p.Current}, {Op: p.Update, A: 0, B: 4},
		},
		Args: []int{8, 5, 3, 1},
		Flow: []p.Instr{{Op: p.Each}, {Op: p.Reset, A: 2, B: 3}, {Op: p.Guard, B: 7}, {Op: p.Bind, B: 9}, {Op: p.Emit}},
	}
}

func TestQuantifiedActions(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*p.Program)
	}{
		{"tuple", func(c *p.Program) { c.Bounds[0].Tuple = true }},
		{"shadowed binding", func(c *p.Program) { c.Code[5].A = 3 }},
		{"guard uses target", func(c *p.Program) { c.Code[6].B = 5 }},
		{"assignment uses witness", func(c *p.Program) { c.Args[1] = 4 }},
		{"unreset argument", func(c *p.Program) { c.Flow[1].A = 3 }},
		{"primed save", func(c *p.Program) { c.Code[6].Value = 1 }},
		{"late branch reads i", func(c *p.Program) {
			c.Args = append(c.Args, 7, 1, 4)
			c.Code = append(c.Code, p.Instr{Op: p.Conditional, A: 4, B: 7})
			c.Args[3] = 10
		}},
		{"previous value", func(c *p.Program) { c.Code[5].A = c.Args[2] }},
		{"hidden read", func(c *p.Program) { c.Code[0].Op = p.Current }},
		{"effectful fixed", func(c *p.Program) { c.Code[2].Effect = true }},
		{"missing assignment", func(c *p.Program) { c.Variables = append(c.Variables, "y") }},
		{"repeated assignment", func(c *p.Program) { c.Flow = append(c.Flow[:4], c.Flow[3], c.Flow[4]) }},
		{"alternate entry", func(c *p.Program) { c.Flow = append(c.Flow, p.Instr{Op: p.Jump, A: 2}) }},
		{"after read", func(c *p.Program) { c.Code[8].Op = p.After }},
		{"output", func(c *p.Program) { c.Effects = true }},
		{"sampling", func(c *p.Program) { c.Code = append(c.Code, p.Instr{Op: p.RandomElement}) }},
		{"action property", func(c *p.Program) { c.Actions = []p.Rule{{}} }},
		{"constraint", func(c *p.Program) { c.Constraints = []p.Rule{{}} }},
		{"action constraint", func(c *p.Program) { c.ActionConstraints = []p.Rule{{}} }},
		{"generated observations", func(c *p.Program) { c.Generators = map[int]p.Generator{3: {}} }},
		{"view", func(c *p.Program) { c.View = []int{0} }},
		{"computed view", func(c *p.Program) { c.ComputedView = &p.Rule{} }},
		{"symmetry", func(c *p.Program) { c.Symmetry = []int{0} }},
		{"composition", func(c *p.Program) { c.Flow = append(c.Flow, p.Instr{Op: p.Compose}) }},
		{"budget", func(c *p.Program) {
			for range 520 {
				c.Code = append(c.Code, p.Instr{Op: p.Not, A: len(c.Code) - 1})
			}
			c.Flow[2].B = len(c.Code) - 1
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := witnessProgram()
			tc.edit(c)
			plan := &p.Plan{Program: c}
			a := analysis{plan: plan, ctx: t.Context()}
			a.quantifiedActions()
			if len(plan.Witnesses) != 0 {
				t.Fatal(plan.Witnesses)
			}
		})
	}
	c := witnessProgram()
	plan, err := Analyze(t.Context(), c)
	if err != nil || plan.Witnesses[0] != 3 {
		t.Fatal(err, plan)
	}
	// Each arm needs its own witness and must reach the same final Emit.
	c.Flow = append([]p.Instr{{Op: p.Split, A: 6}}, c.Flow[:4]...)
	c.Flow = append(c.Flow, p.Instr{Op: p.Jump, A: 10})
	c.Flow = append(c.Flow, c.Flow[1:5]...)
	c.Flow = append(c.Flow, p.Instr{Op: p.Emit})
	plan, err = Analyze(t.Context(), c)
	if err != nil || plan.Witnesses[1] != 4 || plan.Witnesses[6] != 9 {
		t.Fatal(err, plan)
	}
}

func TestIdentityPlan(t *testing.T) {
	c := witnessProgram()
	f := p.IndexedFunction{Frame: p.Frame{Body: 4}, Groups: []int{1}, Width: 1}
	c.Bounds = append(c.Bounds, p.Bound{Domain: 3, Slots: []int{0}})
	c.Indexed = []p.IndexedFunction{f, f, f, f, f, f}
	c.Indexed[1].Recursive = true
	c.Indexed[2].Local = 1
	c.Indexed[3].Table = 1
	c.Indexed[4].Body = 5
	c.Indexed[5].Width = 2
	plan, err := Analyze(t.Context(), c)
	if err != nil || len(plan.Identity) != 6 {
		t.Fatal(err, plan)
	}
	for j, ok := range plan.Identity {
		if ok != (j == 0) {
			t.Fatal(j, ok)
		}
	}
}

func BenchmarkQuantifiedActions(b *testing.B) {
	c := witnessProgram()
	for b.Loop() {
		plan, err := Analyze(b.Context(), c)
		if err != nil || plan.Witnesses[0] != 3 {
			b.Fatal(err, plan)
		}
	}
}
