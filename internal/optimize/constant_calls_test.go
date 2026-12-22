package optimize

import (
	"testing"

	p "github.com/korya/gotla/internal/program"
)

func lookupProgram() *p.Program {
	// The filter binds slot 2. The indexed function binds slot 3.
	return &p.Program{Composite: true, Locals: 4, Calls: []p.Call{{Site: 8, Start: 2, Args: []int{0}}},
		Code: []p.Instr{{Op: p.Literal}, {Op: p.Fixed}, {Op: p.Local, A: 2}, {Op: p.Literal}, {Op: p.Local, A: 3},
			{Op: p.IndexCall, B: 2}, {Op: p.Equal, A: 5, B: 2}, {Op: p.Filter, B: 2}, {Op: p.Scope, A: 1, B: 2, Value: 7}},
		Bounds: []p.Bound{{Domain: 3, Slots: []int{3}}, {Domain: 1, Slots: []int{2}}}, Args: []int{1, 6},
		Indexed: []p.IndexedFunction{{Frame: p.Frame{First: 3, End: 4, Body: 4}, Groups: []int{0}, Width: 1}}}
}

func TestConstantLookup(t *testing.T) {
	for _, tc := range []struct {
		name string
		want bool
		edit func(*p.Program)
	}{
		{"closed", true, func(*p.Program) {}},
		{"fixed domain", true, func(c *p.Program) { c.Bounds[0].Domain = 1 }},
		{"fixed key", true, func(c *p.Program) { c.Code[5].B = 1 }},
		{"natural", true, func(c *p.Program) { c.Bounds[0].Domain = p.DomainNat }},
		{"recursive", false, func(c *p.Program) { c.Indexed[0].Recursive = true }},
		{"local", false, func(c *p.Program) { c.Indexed[0].Local = 1 }},
		{"table", false, func(c *p.Program) { c.Indexed[0].Table = 1 }},
		{"outer frame", false, func(c *p.Program) { c.Indexed[0].First = 0 }},
		{"external body", false, func(c *p.Program) { c.Indexed[0].Body = 0 }},
		{"external key", false, func(c *p.Program) { c.Code[5].B = 0 }},
		{"post key", false, func(c *p.Program) { c.Code[2].Op = p.After }},
		{"domain read", false, func(c *p.Program) { c.Code[3].Op = p.Current }},
		{"captured body", false, func(c *p.Program) { c.Code[4].A = 0 }},
		{"effect", false, func(c *p.Program) { c.Code[4].Effect = true }},
		{"unknown domain", false, func(c *p.Program) { c.Bounds[0].Domain = -99 }},
		{"effectful fixed", false, func(c *p.Program) { c.Code[1].Effect = true; c.Bounds[0].Domain = 1 }},
		{"later group", false, func(c *p.Program) { c.Bounds[1].Domain = 0; c.Indexed[0].Groups = []int{0, 1} }},
		{"lookup alone", false, func(c *p.Program) { c.Code[7] = p.Instr{Op: p.Not, A: 6} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := lookupProgram()
			tc.edit(c)
			a := analysis{ctx: t.Context(), original: c, plan: &p.Plan{Program: c}, budget: 7}
			a.calls()
			if (a.plan.Program.Code[8].Op == p.CachedCall) != tc.want || c.Code[8].Op != p.Scope {
				t.Fatal("unexpected call eligibility or source mutation")
			}
		})
	}
	c := lookupProgram()
	a := analysis{ctx: t.Context(), original: c, plan: &p.Plan{Program: c}, budget: 6}
	a.calls()
	if len(a.plan.Calls) > 0 {
		t.Fatal("domain exceeded budget")
	}
}

func BenchmarkConstantLookup(b *testing.B) {
	for _, op := range []p.Op{p.Local, p.Current} {
		name := "closed"
		if op == p.Current {
			name = "state"
		}
		b.Run(name, func(b *testing.B) {
			c := lookupProgram()
			c.Code[4].Op = op
			b.ReportAllocs()
			for b.Loop() {
				plan, err := Analyze(b.Context(), c)
				if err != nil || (len(plan.Calls) > 0) != (op == p.Local) {
					b.Fatal(err)
				}
			}
		})
	}
}
