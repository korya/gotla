package optimize

import (
	"context"
	"errors"
	"slices"
	"testing"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/value"
)

func functions() *p.Program {
	// Two alpha-equivalent functions. Each uses its own binder.
	return &p.Program{Composite: true, Locals: 3,
		Args: []int{0, 2, 1, 4}, Bounds: []p.Bound{{Domain: 0, Slots: []int{0}}, {Domain: 0, Slots: []int{1}}},
		Code: []p.Instr{{Op: p.Current}, {Op: p.Local}, {Op: p.Add, A: 1, B: 0}, {Op: p.Local, A: 1}, {Op: p.Add, A: 3, B: 0}, {Op: p.Function, B: 2}, {Op: p.Function, A: 2, B: 4}}}
}

func TestFunctions(t *testing.T) {
	for _, tc := range []struct {
		name   string
		edit   func(*p.Program)
		slots  int
		shared bool
	}{
		{"rename", func(*p.Program) {}, 1, true},
		{"direction", func(c *p.Program) { c.Code = append(c.Code, p.Instr{Op: p.After}); c.Code[4].B = 7 }, 2, false},
		{"domain", func(c *p.Program) { c.Code = append(c.Code, p.Instr{Op: p.Current, A: 1}); c.Bounds[1].Domain = 7 }, 2, false},
		{"tuple", func(c *p.Program) { c.Bounds[1].Tuple = true }, 2, false},
		{"free", func(c *p.Program) { c.Code[3].A = 2 }, 1, false},
		{"effect", func(c *p.Program) { c.Code[3].Effect = true }, 1, false},
		{"print", func(c *p.Program) { c.Code[3].Op = p.Print }, 1, false},
		{"unsupported", func(c *p.Program) { c.Code[4].Op = p.Op(255) }, 1, false},
		{"oversized", func(c *p.Program) {
			c.Code[4] = p.Instr{Op: p.Tuple, A: 4, B: 304}
			c.Args = append(c.Args, make([]int, 300)...)
		}, 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := functions()
			plan, err := Analyze(t.Context(), c)
			if err != nil || plan.Slots != 1 {
				t.Fatal(plan, err)
			}
			tc.edit(c)
			plan, err = Analyze(t.Context(), c)
			if err != nil || plan.Slots != tc.slots || plan.Functions[5] == 0 || (plan.Functions[5] == plan.Functions[6]) != tc.shared {
				t.Fatal(plan, err)
			}
		})
	}
	c := functions()
	// Introduce a nested binder. An inner read cannot equal an outer read.
	c.Bounds = append(c.Bounds, p.Bound{Domain: 0, Slots: []int{2}})
	c.Args = append(c.Args, 2, 1, 2, 3)
	c.Code = append(c.Code, p.Instr{Op: p.Image, A: 4, B: 6}, p.Instr{Op: p.Image, A: 6, B: 8})
	c.Args[1], c.Args[3] = 7, 8
	a, _ := Analyze(t.Context(), c)
	c.Code[3].A = 2
	b, _ := Analyze(t.Context(), c)
	if a.Slots != 1 || b.Slots != 2 {
		t.Fatal(a, b)
	}
}

func TestAnalysis(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if plan, err := Analyze(ctx, functions()); plan != nil || !errors.Is(err, context.Canceled) {
		t.Fatal(plan, err)
	}
	c := &p.Program{Locals: 3, Code: []p.Instr{
		{Op: p.Local}, {Op: p.Save, A: 1}, {Op: p.Save, A: 2, B: 1}, {Op: p.Literal, Value: value.Int(1)},
		{Op: p.Apply, A: 2, B: 3}, {Op: p.Equal, A: 4, B: 3}, {Op: p.Scope, A: 1, B: 3, Value: 5},
	}}
	original := slices.Clone(c.Code)
	plan, err := Analyze(t.Context(), c)
	if err != nil || !slices.Equal(original, c.Code) || !plan.Fields || plan.Program.Code[4].Op != p.Field || plan.Program.Code[6].Op != p.Forward {
		t.Fatal(plan, err)
	}
	for _, test := range []string{"primed", "effect", "recursive"} {
		d := *c
		d.Code = slices.Clone(original)
		switch test {
		case "primed":
			d.Code[1].Value = 1
		case "effect":
			d.Code[1].Effect = true
		case "recursive":
			d.Frames = []p.Frame{{First: 1, End: 3}}
			d.Args = []int{0, 0}
			d.Code = append(d.Code, p.Instr{Op: p.Recur, B: 2})
		}
		plan, _ := Analyze(t.Context(), &d)
		if plan.Program.Code[1].Op != p.Save || plan.Program.Code[6].Op != p.Scope || plan.Fields {
			t.Fatal(test, plan)
		}
	}
}

func TestCalls(t *testing.T) {
	for _, x := range []p.Instr{{Op: p.Local, A: 1}, {Op: p.Current}, {Op: p.After}, {Op: p.Print}, {Op: p.Candidate}, {Op: p.Local}, {Op: p.Save, A: 1, Value: 1}, {Op: p.Local, A: 1, Effect: true}} {
		c := &p.Program{Locals: 2, Calls: []p.Call{{Site: 3, Start: 1, Args: []int{0}}}, Code: []p.Instr{{Op: p.Literal}, x, {Op: p.ForAll}, {Op: p.Scope, A: 1, B: 2, Value: 2}}}
		plan, err := Analyze(t.Context(), c)
		want := x.Op == p.Local && x.A == 1 && !x.Effect
		if err != nil || (plan.Program.Code[3].Op == p.CachedCall) != want {
			t.Fatal(x, err)
		}
	}
}

func BenchmarkAnalyze(b *testing.B) {
	c := functions()
	b.ReportAllocs()
	for b.Loop() {
		plan, err := Analyze(b.Context(), c)
		if err != nil || plan.Slots != 1 {
			b.Fatal(err)
		}
	}
}

// cancelDuring makes cancellation deterministic at successive pass boundaries.
type cancelDuring struct {
	context.Context
	polls  int
	cancel context.CancelFunc
}

func (c *cancelDuring) Err() error {
	c.polls--
	if c.polls == 0 {
		c.cancel()
	}
	return c.Context.Err()
}

func TestAnalysisLimits(t *testing.T) {
	scalar := &p.Program{}
	if plan, e := Analyze(t.Context(), scalar); e != nil || plan.Program != scalar {
		t.Fatal(e)
	}
	c := functions()
	c.Calls = []p.Call{{Site: 6}}
	for poll := 1; poll <= 7; poll++ {
		ctx, cancel := context.WithCancel(t.Context())
		during := &cancelDuring{ctx, poll, cancel}
		plan, err := Analyze(during, c)
		cancel()
		if plan != nil || !errors.Is(err, context.Canceled) {
			t.Fatal(poll, err)
		}
	}
	c = functions()
	c.Bounds[0].Slots = make([]int, 256)
	plan, _ := Analyze(t.Context(), c)
	if plan.Functions[5] != 0 || plan.Functions[6] == 0 {
		t.Fatal("oversized binding")
	}
	// Exhaust the total budget with individually cheap references to
	// a common wide expression. Unvisited sites must stay unoptimized.
	c = functions()
	c.Code[2] = p.Instr{Op: p.Tuple, A: 4, B: 104}
	c.Args = append(c.Args, make([]int, 100)...)
	for range 30 {
		c.Code = append(c.Code, c.Code[5])
	}
	plan, _ = Analyze(t.Context(), c)
	if plan.Functions[5] == 0 || plan.Functions[len(c.Code)-1] != 0 {
		t.Fatal("global visit limit")
	}
}

func TestStructuralKeys(t *testing.T) {
	for _, op := range []p.Op{p.Fixed, p.Literal} {
		c := functions()
		c.Code[1], c.Code[3] = p.Instr{Op: op}, p.Instr{Op: op}
		same, _ := Analyze(t.Context(), c)
		c.Code[3].B = 1
		c.Code[3].Value = value.Int(-1)
		different, _ := Analyze(t.Context(), c)
		if same.Slots != 1 || different.Slots != 2 {
			t.Fatal(op)
		}
	}
	c := &p.Program{Composite: true, Code: []p.Instr{{Op: p.Literal}}}
	if plan, e := Analyze(t.Context(), c); e != nil || plan.Program != c {
		t.Fatal(e)
	}
	c = &p.Program{Locals: 2, Code: []p.Instr{{Op: p.Literal}, {Op: p.Scope, A: 1, B: 2}, {Op: p.Scope, B: 1, Value: 1}}}
	plan, _ := Analyze(t.Context(), c)
	if x := plan.Program.Code[2]; x.Op != p.Forward || x.A != 0 {
		t.Fatal(x)
	}
}

func TestCallDependencies(t *testing.T) {
	c := &p.Program{Locals: 2, Frames: []p.Frame{{First: 1}}, Args: []int{0, 0},
		Calls: []p.Call{{Site: 3, Start: 1, Args: []int{0}}},
		Code:  []p.Instr{{Op: p.Literal}, {Op: p.Recur, B: 2}, {Op: p.Not, A: 1}, {Op: p.Scope, A: 1, B: 2, Value: 2}}}
	call := c.Calls[0]
	scan := analysis{original: c}
	if !scan.closedLoop(call, 1) {
		t.Fatal("closed recursive call")
	}
	c.Frames[0].First = 0
	if scan.closedLoop(call, 1) {
		t.Fatal("enclosing recursive frame")
	}
	c.Frames[0].First = 1
	c.Code[0].Effect = true
	if scan.closedLoop(call, 1) {
		t.Fatal("effectful argument")
	}
	c.Code[0].Effect = false
	c.Code[2].Op = p.Op(255)
	if scan.closedLoop(call, 1) {
		t.Fatal("unrecognized operation")
	}
	c.Code[2].Op = p.Not
	a := analysis{ctx: t.Context(), original: c, plan: &p.Plan{Program: c}, budget: 1}
	a.calls()
	if len(a.plan.Calls) != 0 {
		t.Fatal("exceeded the global budget")
	}
}

func BenchmarkRejectFreeLocal(b *testing.B) {
	c := functions()
	c.Code[1].A = 2
	c.Code[3].A = 2
	b.ReportAllocs()
	for b.Loop() {
		plan, err := Analyze(b.Context(), c)
		if err != nil || plan.Slots != 0 {
			b.Fatal("unsafe function reuse")
		}
	}
}

func TestRecursivePlan(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*p.Program)
		want bool
	}{
		{"repeated natural keys", func(*p.Program) {}, true},
		{"integer keys", func(c *p.Program) { c.Bounds[0].Domain = p.DomainInt }, true},
		{"one self call", func(c *p.Program) { c.Code[2] = p.Instr{} }, false},
		{"ordinary lookup", func(c *p.Program) { c.Indexed[0].Recursive = false }, false},
		{"finite domain", func(c *p.Program) { c.Bounds[0].Domain = 0 }, false},
		{"effect in body", func(c *p.Program) { c.Code[3].Effect = true }, false},
		{"tuple", func(c *p.Program) { c.Bounds[0].Tuple = true }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := &p.Program{Composite: true, Locals: 1, Bounds: []p.Bound{{Domain: p.DomainNat, Slots: []int{0}}},
				Indexed: []p.IndexedFunction{{Frame: p.Frame{End: 1, Body: 3}, Width: 1, Recursive: true, Groups: []int{0}}},
				Code:    []p.Instr{{}, {Op: p.IndexCall}, {Op: p.IndexCall}, {Op: p.Add, A: 1, B: 2}, {Op: p.IndexCall}},
			}
			tc.edit(c)
			plan, err := Analyze(t.Context(), c)
			if err != nil || (len(plan.RecursiveMemo) != 0 && plan.RecursiveMemo[0]) != tc.want {
				t.Fatal(plan, err)
			}
		})
	}
}

func TestGenerationPlan(t *testing.T) {
	for _, composite := range []bool{false, true} {
		c := &p.Program{Generators: map[int]p.Generator{0: {Group: 1}}, Composite: composite}
		plan, err := Analyze(t.Context(), c)
		if err != nil || !plan.Generation {
			t.Fatal("missed plan", err)
		}
		for _, change := range []func(*p.Program){
			func(p *p.Program) { p.View = []int{0} },
			func(p *p.Program) { p.Symmetry = []int{0} },
			func(c *p.Program) { c.ActionConstraints = []p.Rule{{}} },
			func(c *p.Program) { c.Constraints = []p.Rule{{}} },
			func(c *p.Program) { c.Effects = true },
			func(c *p.Program) { c.PostArgs = true },
		} {
			copy := *c
			change(&copy)
			other, err := Analyze(t.Context(), &copy)
			if err != nil || other.Generation {
				t.Fatal("unsafe plan", err)
			}
		}
	}
}
