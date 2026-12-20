package optimize

import (
	"slices"
	"testing"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/value"
)

// The first arm gets its key through a lazy operator parameter.
// Operand forwarding must prove it denotes the same local as the other arm.
func processActions() *p.Program {
	return &p.Program{
		Variables: []string{"pc", "other"}, Locals: 3, Composite: true,
		Bounds: []p.Bound{{Slots: []int{0}}}, Strings: []string{"a", "b"},
		Code: []p.Instr{
			{Op: p.Current}, {Op: p.Local}, {Op: p.Save, A: 1, B: 1},
			{Op: p.Apply, B: 2}, {Value: value.String(0)}, {Op: p.Equal, A: 3, B: 4},
			{Op: p.Apply, B: 1}, {Value: value.String(1)}, {Op: p.Equal, A: 6, B: 7},
		},
		Flow: []p.Instr{
			{Op: p.Each}, {Op: p.Reset, A: 2, B: 3}, {Op: p.Split, A: 6},
			{Op: p.Reset, A: 1, B: 2}, {Op: p.Guard, B: 5}, {Op: p.Jump, A: 8},
			{Op: p.Reset}, {Op: p.Guard, B: 8}, {Op: p.Emit},
		},
	}
}

func TestActionTables(t *testing.T) {
	c := processActions()
	original := slices.Clone(c.Code)
	plan, err := Analyze(t.Context(), c)
	if err != nil {
		t.Fatal(err)
	}
	table := plan.Actions[2]
	if len(plan.Actions) != 1 || table.Variable != 0 || table.Slot != 0 || len(table.Targets) != 2 ||
		table.Targets[value.String(0)] != 3 || table.Targets[value.String(1)] != 6 || !slices.Equal(original, c.Code) {
		t.Fatal(table, c.Code)
	}
	for name, edit := range map[string]func(*p.Program){
		"overlap": func(c *p.Program) { c.Code[7] = c.Code[4] },
		"different variable": func(c *p.Program) {
			c.Code = append(c.Code, p.Instr{Op: p.Current, A: 1})
			c.Code[6].A = len(c.Code) - 1
		},
		"other binder":       func(c *p.Program) { c.Code[1].A = 2 },
		"captured key":       func(c *p.Program) { c.Code[2].B = 0 },
		"post state":         func(c *p.Program) { c.Code[0].Op = p.After },
		"guard effect":       func(c *p.Program) { c.Code[5].Effect = true },
		"numeric label":      func(c *p.Program) { c.Code[4].Value = value.Int(1) },
		"inequality":         func(c *p.Program) { c.Code[8].Op = p.NotEqual },
		"earlier assignment": func(c *p.Program) { c.Flow[3].Op = p.Bind },
		"unconditional arm":  func(c *p.Program) { c.Flow[7].Op = p.Emit },
		"tuple":              func(c *p.Program) { c.Bounds[0].Tuple = true },
		"missing target":     func(c *p.Program) { c.Flow[2].A = len(c.Flow) },
	} {
		t.Run(name, func(t *testing.T) {
			c := processActions()
			edit(c)
			plan, err := Analyze(t.Context(), c)
			if err != nil || len(plan.Actions) != 0 {
				t.Fatal(err, plan)
			}
		})
	}
}

func BenchmarkActionTables(b *testing.B) {
	c := processActions()
	for b.Loop() {
		if plan, err := Analyze(b.Context(), c); err != nil || len(plan.Actions) != 1 {
			b.Fatal(err, plan)
		}
	}
}

func scalarActions() *p.Program {
	return &p.Program{
		Variables: []string{"pc", "other"},
		Code:      []p.Instr{{Op: p.Current}, {Value: value.String(0)}, {Value: value.String(1)}, {Op: p.Equal, B: 1}, {Op: p.Equal, B: 2}},
		Flow:      []p.Instr{{Op: p.Split, A: 4}, {Op: p.Mark, A: 1}, {Op: p.Guard, B: 3}, {Op: p.Emit}, {Op: p.Mark, A: 2}, {Op: p.Guard, B: 4}, {Op: p.Emit}},
	}
}

func TestScalarActions(t *testing.T) {
	c := scalarActions()
	plan, err := Analyze(t.Context(), c)
	if err != nil {
		t.Fatal(err)
	}
	table := plan.Actions[0]
	if table.Slot != p.ScalarAction || table.Variable != 0 || len(table.Targets) != 2 || table.Targets[value.String(0)] != 1 || table.Targets[value.String(1)] != 4 {
		t.Fatal(table)
	}
	for name, edit := range map[string]func(*p.Program){
		"duplicate":               func(c *p.Program) { c.Code[2] = c.Code[1] },
		"different variable":      func(c *p.Program) { c.Code[4].A = len(c.Code); c.Code = append(c.Code, p.Instr{Op: p.Current, A: 1}) },
		"impure guard":            func(c *p.Program) { c.Code[3].Effect = true },
		"assignment before guard": func(c *p.Program) { c.Flow[2].Op = p.Bind },
		"post state":              func(c *p.Program) { c.Code[0].Op = p.After },
		"not next":                func(c *p.Program) { c.Next = 1 },
	} {
		t.Run(name, func(t *testing.T) {
			c := scalarActions()
			edit(c)
			plan, err := Analyze(t.Context(), c)
			if err != nil || len(plan.Actions) != 0 {
				t.Fatal(err, plan)
			}
		})
	}
}

func BenchmarkScalarActions(b *testing.B) {
	c := scalarActions()
	for b.Loop() {
		plan, err := Analyze(b.Context(), c)
		if err != nil || len(plan.Actions) != 1 {
			b.Fatal(err, plan)
		}
	}
}
func TestThreadJumps(t *testing.T) {
	c := processActions()
	// A chain before a mark must stop at the mark. Preserve back edges.
	c.Flow = []p.Instr{{Op: p.Jump, A: 1}, {Op: p.Jump, A: 2}, {Op: p.Jump, A: 3}, {Op: p.Mark, A: 4}, {Op: p.Jump, A: 1}}
	original := slices.Clone(c.Flow)
	plan, err := Analyze(t.Context(), c)
	if err != nil {
		t.Fatal(err)
	}
	want := slices.Clone(original)
	want[0].A, want[1].A = 3, 3
	if !slices.Equal(c.Flow, original) || !slices.Equal(plan.Program.Flow, want) {
		t.Fatal(c.Flow, plan.Program.Flow)
	}
	if plan.Program.Code[3].Path != p.CurrentLocal {
		t.Fatal("lost earlier code rewrites")
	}
}
