package optimize

import (
	"testing"

	p "github.com/korya/gotla/internal/program"
)

// Filter a fixed range by a predicate that reads four state variables.
// The forall form uses the same body as a stand-alone invariant.
func projectionProgram(op p.Op) *p.Program {
	c := &p.Program{Composite: true, Variables: []string{"a", "b", "c", "d"}, Locals: 2,
		Code:   []p.Instr{{Op: p.Literal}, {Op: p.Range}, {Op: p.Local}},
		Bounds: []p.Bound{{Domain: 1, Slots: []int{0}}}}
	for j := range 4 {
		n := len(c.Code)
		c.Code = append(c.Code, p.Instr{Op: p.Current, A: j}, p.Instr{Op: p.Equal, A: 2, B: n})
		c.Args = append(c.Args, n+1)
	}
	// Repeated branches raise the traversal cost without changing the free inputs.
	for len(c.Args) < 32 {
		c.Args = append(c.Args, c.Args...)
	}
	c.Code = append(c.Code, p.Instr{Op: p.Or, B: 32}, p.Instr{Op: op, A: 32, B: 34})
	c.Args = append(c.Args, 0, 11)
	if op == p.ForAll {
		c.Invariants = []p.Rule{{Name: "Safe", Expr: 12}}
	}
	return c
}

func TestProjectionPlanning(t *testing.T) {
	analyze := func(c *p.Program) *p.Plan {
		t.Helper()
		plan, err := Analyze(t.Context(), c)
		if err != nil {
			t.Fatal(err)
		}
		return plan
	}
	c := projectionProgram(p.ForAll)
	plan := analyze(c)
	if plan.InvariantInputs[12].Count != 4 || len(plan.InvariantClauses) != 1 || plan.InvariantClauses[0].Reads != 15 {
		t.Fatal(plan)
	}
	for _, change := range []func(*p.Program){
		func(c *p.Program) { c.View = []int{1} },
		func(c *p.Program) { c.ComputedView = &p.Rule{} },
		func(c *p.Program) { c.Symmetry = []int{1} },
		func(c *p.Program) { c.Effects = true },
		func(c *p.Program) { c.Code[9].Op = p.After },
		func(c *p.Program) { c.Composite = false },
	} {
		c := projectionProgram(p.ForAll)
		change(c)
		if plan := analyze(c); plan.InvariantInputs != nil || len(plan.InvariantClauses) != 0 {
			t.Fatal(plan)
		}
	}
	c = projectionProgram(p.Filter)
	c.Code[3] = p.Instr{Op: p.After, A: 1}
	c.Code[7] = p.Instr{Op: p.Local, A: 1}
	q := analyze(c).FilterInputs[12]
	if q.Count != 4 || q.Inputs[0] != (p.Input{Op: p.After, Slot: 1}) || q.Inputs[1] != (p.Input{Op: p.Current, Slot: 1}) || q.Inputs[2] != (p.Input{Op: p.Local, Slot: 1}) {
		t.Fatal(q)
	}
	for _, i := range []p.Instr{{Op: p.Candidate}, {Op: p.Current, Effect: true}, {Op: p.Save, B: 3, Value: 1}, {Op: p.Diameter}} {
		c.Code[9] = i
		if analyze(c).FilterInputs != nil {
			t.Fatal(i)
		}
	}
	c = projectionProgram(p.Filter)
	a := analysis{plan: &p.Plan{Program: c}, projectionBudget: 4}
	if _, ok := a.projection(12, 512); ok || a.projectionBudget > 0 {
		t.Fatal("partial proof")
	}
	for n := 6; n <= 7; n++ {
		c := &p.Program{Code: []p.Instr{{Op: p.Tuple, B: 16 * n}}}
		for j := range n {
			c.Code = append(c.Code, p.Instr{Op: p.Current, A: j})
			for range 16 {
				c.Args = append(c.Args, j+1)
			}
		}
		a := analysis{plan: &p.Plan{Program: c}, projectionBudget: 512}
		if q, ok := a.projection(0, 512); ok != (n == 6) || q.Count != 6 {
			t.Fatal(q, ok)
		}
	}
}

func BenchmarkProjectionPlanning(b *testing.B) {
	c := projectionProgram(p.Filter)
	for b.Loop() {
		if plan, err := Analyze(b.Context(), c); err != nil || plan.FilterInputs[12].Count != 4 {
			b.Fatal(err)
		}
	}
}

func TestFilterEffectsAreLocal(t *testing.T) {
	for _, tc := range []struct {
		name   string
		effect int
		want   bool
	}{
		{"unrelated output", 13, true},
		{"filter", 12, false},
		{"predicate branch", 9, false},
		{"domain", 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := projectionProgram(p.Filter)
			c.Effects = true
			c.Code = append(c.Code, p.Instr{Op: p.PrintValue, A: 12, Effect: true})
			c.Code[tc.effect].Effect = true
			plan, err := Analyze(t.Context(), c)
			if err != nil {
				t.Fatal(err)
			}
			if _, ok := plan.FilterInputs[12]; ok != tc.want {
				t.Fatalf("filter planned = %v, want %v", ok, tc.want)
			}
		})
	}
}
