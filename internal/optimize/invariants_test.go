package optimize

import (
	"context"
	"testing"

	p "github.com/korya/gotla/internal/program"
)

func invariantFixture() *p.Program {
	// Safe == (/\ (∀ i,j ∈ Keys : x[i] = y[j]) /\ TRUE)
	return &p.Program{Composite: true, Locals: 2, Fixed: 1, Variables: []string{"x", "y"}, Invariants: []p.Rule{{Name: "Safe", Expr: 10}},
		Bounds: []p.Bound{{Domain: 1, Slots: []int{0, 1}}}, Args: []int{0, 8, 9, 0},
		Code: []p.Instr{{Op: p.Literal}, {Op: p.Fixed}, {Op: p.Local}, {Op: p.Local, A: 1}, {Op: p.Current}, {Op: p.Current, A: 1},
			{Op: p.Apply, A: 4, B: 2}, {Op: p.Apply, A: 5, B: 3}, {Op: p.Equal, A: 6, B: 7}, {Op: p.ForAll, B: 2}, {Op: p.And, A: 2, B: 4}}}
}

func TestInvariantClauses(t *testing.T) {
	c := invariantFixture()
	plan, err := Analyze(t.Context(), c)
	if err != nil || len(plan.InvariantClauses) != 2 {
		t.Fatal(plan, err)
	}
	x, y := plan.InvariantClauses[0], plan.InvariantClauses[1]
	if x.Reads != 3 || x.Indexed != [2]uint64{1, 2} || x.Rule != c.Invariants[0] || x.Expr != 9 || y.Expr != 0 || y.Reads != 0 {
		t.Fatal(x, y)
	}
	// A short membership test can still scan a large fixed domain.
	c.Code = append(c.Code, p.Instr{Op: p.Contains, A: 4, B: 1})
	c.Args[3] = len(c.Code) - 1
	plan, err = Analyze(t.Context(), c)
	if err != nil || len(plan.InvariantClauses) != 2 || plan.InvariantClauses[1].Reads != 1 {
		t.Fatal(plan, err)
	}
	c.Args[2] = c.Args[3]
	plan, err = Analyze(t.Context(), c)
	if err != nil || plan.InvariantClauses != nil {
		t.Fatal("unexpected change tracking for only tiny checks", plan, err)
	}
	c = invariantFixture()
	// A whole-map read remains eligible for clause-level reuse only.
	c.Code[7] = p.Instr{Op: p.Size, A: 5}
	plan, err = Analyze(t.Context(), c)
	if err != nil || len(plan.InvariantClauses) != 2 || plan.InvariantClauses[0].Reads != 3 || plan.InvariantClauses[0].Indexed != [2]uint64{} {
		t.Fatal(plan, err)
	}
	for _, edit := range []func(*p.Program){
		func(c *p.Program) { c.View = []int{1} },
		func(c *p.Program) { c.ComputedView = &p.Rule{} },
		func(c *p.Program) { c.Symmetry = []int{1} },
		func(c *p.Program) { c.Effects = true },
		func(c *p.Program) { c.Code[5].Effect = true },
		func(c *p.Program) { c.Code[5].Op = p.After },
		func(c *p.Program) { c.Code[5].Op = p.Local; c.Code[5].A = 2; c.Locals = 3 },
		func(c *p.Program) { c.Variables = make([]string, 65) },
	} {
		c := invariantFixture()
		edit(c)
		plan, err := Analyze(t.Context(), c)
		if err != nil || plan.InvariantClauses != nil {
			t.Fatal(plan, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	a := analysis{plan: &p.Plan{Program: c}, ctx: ctx}
	a.invariants()
	if a.plan.InvariantClauses != nil {
		t.Fatal("published a cancelled plan")
	}
}

func BenchmarkInvariantClauses(b *testing.B) {
	a := analysis{ctx: b.Context(), plan: &p.Plan{Program: invariantFixture()}}
	for b.Loop() {
		a.invariants()
	}
}
