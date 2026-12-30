package compile

import (
	"testing"

	p "github.com/korya/gotla/internal/program"
)

func renderPlan() p.Program {
	return p.Program{Composite: true, Code: []p.Instr{
		{Op: p.Literal}, {Op: p.Range}, {Op: p.Current}, {Op: p.ToString, A: 2},
	}, Flow: []p.Instr{{Op: p.Bind, B: 1}}, Temporal: &p.Temporal{Actions: []p.FairAction{{FullNext: true}}}, Generators: map[int]p.Generator{0: {}}}
}

func TestRenderPlan(t *testing.T) {
	for _, tc := range []struct {
		name          string
		arg           int
		rhs           int
		bound, retain bool
	}{
		{"literal", 0, 1, false, false}, {"ordered literal", 0, 1, true, false}, {"direct range", 1, 1, false, false}, {"scalar writer", 2, 0, false, false}, {"composite writer", 2, 1, false, true}, {"ordered composite", 2, 1, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code := renderPlan()
			code.Code[3].A = tc.arg
			code.Flow[0].B = tc.rhs
			if tc.bound {
				code.Bounds = []p.Bound{{Domain: 0}}
			}
			c := compiler{out: code}
			c.rendering(nil)
			code = c.out
			if !tc.bound && !tc.retain {
				if code.Rendering != nil || !code.Temporal.Actions[0].FullNext || code.Generators == nil {
					t.Fatal("unexpected fallback")
				}
			} else if code.Rendering == nil || code.Rendering.Ordered != tc.bound || code.Rendering.Retain != tc.retain || code.Temporal.Actions[0].FullNext || code.Generators != nil {
				t.Fatal(code.Rendering)
			}
		})
	}
}

func TestRenderUnknownRead(t *testing.T) {
	c := compiler{out: renderPlan()}
	c.out.Flow[0].B = 0
	c.unknownRead(2)
	c.rendering(nil)
	if c.out.Rendering == nil || !c.out.Rendering.Retain {
		t.Fatal("assumed an indirect read was scalar")
	}
}

func BenchmarkRenderPlan(b *testing.B) {
	root := fixture().Project.Root.Unit
	c := compiler{out: renderPlan()}
	b.ReportAllocs()
	for b.Loop() {
		c.rendering(root)
		if c.out.Rendering == nil || !c.out.Rendering.Retain {
			b.Fatal("untracked")
		}
	}
}

func BenchmarkRenderScalar(b *testing.B) {
	c := compiler{out: renderPlan()}
	c.out.Flow[0].B = 0
	b.ReportAllocs()
	for b.Loop() {
		c.rendering(nil)
		if c.out.Rendering != nil {
			b.Fatal("tracking an integer")
		}
	}
}
