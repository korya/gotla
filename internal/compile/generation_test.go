package compile

import (
	p "github.com/korya/gotla/internal/program"
	"testing"
)

func TestAssignmentTails(t *testing.T) {
	x, y := p.Instr{Op: p.Bind}, p.Instr{Op: p.Bind, A: 1}
	guard := p.Instr{Op: p.Guard}
	for _, tc := range []struct {
		name string
		flow []p.Instr
		want bool
	}{
		{"two orders", []p.Instr{{Op: p.Split, A: 4}, x, y, {Op: p.Jump, A: 6}, y, x}, true},
		{"nested probe", []p.Instr{{Op: p.Jump, A: 3}, x, {Op: p.TestEnabled}, guard, x, y}, true},
		{"missing assignment", []p.Instr{x}, false},
		{"conflicting assignment", []p.Instr{x, y, x}, false},
		{"later guard", []p.Instr{x, guard, y}, false},
		{"later choice", []p.Instr{x, {Op: p.Each}, y}, false},
		{"partial join", []p.Instr{{Op: p.Branch, A: 2}, x, y}, false},
		{"composition", []p.Instr{{Op: p.Compose}, x, y}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := p.Program{Variables: []string{"x", "y"}, Code: []p.Instr{{Op: p.Literal}}, Flow: append(tc.flow, p.Instr{Op: p.Emit})}
			if got := completeAssignments(&c, len(c.Flow)); got != tc.want {
				t.Fatalf("complete = %v", got)
			}
		})
	}
}

func BenchmarkAssignmentTails(b *testing.B) {
	c := p.Program{Variables: []string{"x", "y"}, Code: []p.Instr{{Op: p.Literal}}}
	for range 128 {
		c.Flow = append(c.Flow, p.Instr{Op: p.Guard})
	}
	c.Flow = append(c.Flow, p.Instr{Op: p.Bind}, p.Instr{Op: p.Bind, A: 1}, p.Instr{Op: p.Emit})
	for b.Loop() {
		if !completeAssignments(&c, len(c.Flow)) {
			b.Fatal("declined")
		}
	}
}
