package compile

import (
	"testing"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/value"
)

// Deliberately reverse source field order. Both domains and the space
// are named constants, like the aliases produced by cached.
func recordProof() *compiler {
	return &compiler{out: p.Program{
		Strings: []string{"z", "a"},
		Args:    []int{0, 6, 1, 5},
		Code: []p.Instr{
			{Value: value.String(0)}, {Value: value.String(1)},
			{Value: value.Int(0)}, {Value: value.Int(3000)}, {Op: p.Range, A: 2, B: 3},
			{Op: p.Fixed, A: 4}, {Op: p.Fixed, A: 5, B: 1},
			{Op: p.RecordSpace, B: 4}, {Op: p.Fixed, A: 7, B: 2},
			{Op: p.Local, A: 1}, {Op: p.Apply, A: 9, B: 0}, {Op: p.Apply, A: 9, B: 1},
			{Op: p.Add, A: 10, B: 11}, {Op: p.Contains, A: 12, B: 4},
		},
	}}
}

func TestFiniteProof(t *testing.T) {
	b := p.Bound{Domain: 8, Slots: []int{1}}
	c := recordProof()
	c.describeFilter(14, b, 13)
	f, ok := c.out.FiniteFilters[14]
	if !ok || f.Keys != [2]value.Word{value.String(1), value.String(0)} || f.Space != 7 || f.Ranges[0].ID != 4 || f.Sum.Hi != 3000 || c.budget != 0 {
		t.Fatal(f)
	}
	for name, edit := range map[string]func([]p.Instr){
		"foreign slot": func(a []p.Instr) { a[9].A = 2 },
		"unknown key":  func(a []p.Instr) { a[11].B = 2 },
		"repeated key": func(a []p.Instr) { a[11].B = 0 },
		"third field":  func(a []p.Instr) { a[7].B += 2 },
		"duplicate":    func(a []p.Instr) { a[1] = a[0] },
		"effect":       func(a []p.Instr) { a[6].Effect = true },
		"cycle":        func(a []p.Instr) { a[5].A = 6 },
		"overflow":     func(a []p.Instr) { a[3].Value, _ = value.Integer(value.MaxInt) },
		"outer range":  func(a []p.Instr) { a[3].Op = p.Current },
		"division":     func(a []p.Instr) { a[12].Op = p.Div },
	} {
		t.Run(name, func(t *testing.T) {
			c := recordProof()
			edit(c.out.Code)
			c.describeFilter(14, b, 13)
			if len(c.out.FiniteFilters) != 0 || c.budget != 0 {
				t.Fatal(c.out.FiniteFilters)
			}
		})
	}
}

func TestFunctionProof(t *testing.T) {
	for _, tc := range []struct {
		width, index int
		want         bool
	}{
		{255, 255, true}, {256, 1, true}, {257, 1, false}, {5, 0, false}, {5, 6, false}, {5, 2, true},
	} {
		c := compiler{out: p.Program{Code: []p.Instr{
			{Value: value.Int(1)}, {Value: value.Int(tc.width)}, {Op: p.Range, B: 1},
			{Op: p.FunctionSpace, A: 2, B: 2}, {Op: p.Local}, {Value: value.Int(tc.index)},
			{Op: p.Apply, A: 4, B: 5}, {Op: p.Equal, A: 6, B: 0},
		}}}
		c.describeFilter(8, p.Bound{Domain: 3, Slots: []int{0}}, 7)
		if _, ok := c.out.FiniteFilters[8]; ok != tc.want {
			t.Fatal(tc)
		}
	}
}

func BenchmarkFiniteProof(b *testing.B) {
	c := recordProof()
	bound := p.Bound{Domain: 8, Slots: []int{1}}
	for b.Loop() {
		c.describeFilter(14, bound, 13)
	}
	if len(c.out.FiniteFilters) != 1 {
		b.Fatal("missing filter")
	}
}
