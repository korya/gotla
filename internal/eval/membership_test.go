package eval

import (
	"testing"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

// x \in Corpus where Corpus == UNION {0..511, 512..1023}.
func membershipProgram() *p.Program {
	return &p.Program{Composite: true, Fixed: 1, Args: []int{2, 5}, Code: []p.Instr{
		{}, {Value: value.Int(511)}, {Op: p.Range, B: 1},
		{Value: value.Int(512)}, {Value: value.Int(1023)}, {Op: p.Range, A: 3, B: 4},
		{Op: p.Set, B: 2}, {Op: p.BigUnion, A: 6}, {Op: p.Fixed, A: 7},
		{Op: p.Current}, {Op: p.Contains, A: 9, B: 8},
	}}
}

func TestFixedMembership(t *testing.T) {
	code := membershipProgram()
	w := New(code)
	for _, n := range []int{0, 512, 1024, 1023} {
		ok, err := w.Predicate(10, state.View{value.Int(n)})
		if err != nil || ok != (n < 1024) || !w.ready[0] || w.fixed[0].Temporary() || w.Pool.Mark() != 0 {
			t.Fatal(n, ok, err, w.fixed)
		}
	}
	if New(code).ready[0] {
		t.Fatal("shared cache between workers")
	}
}

func BenchmarkFixedMembership(b *testing.B) {
	w := New(membershipProgram())
	row := state.View{0}
	b.ReportAllocs()
	for b.Loop() {
		row[0] = (row[0] + value.Int(1)) & value.Int(1023)
		if ok, err := w.Predicate(10, row); !ok || err != nil {
			b.Fatal(ok, err)
		}
	}
}
