package eval

import (
	"testing"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/value"
)

// {f in [1..n -> {0,1}] : f[1]=1}
func filteredMappings(n int) *p.Program {
	return &p.Program{
		Composite: true, Locals: 1,
		Bounds: []p.Bound{{Domain: 5, Slots: []int{0}}},
		Args:   []int{0, 1, 0, 8},
		Code: []p.Instr{
			{Value: value.Int(0)}, {Value: value.Int(1)}, {Value: value.Int(n)},
			{Op: p.Range, A: 1, B: 2}, {Op: p.Set, B: 2}, {Op: p.FunctionSpace, A: 3, B: 4},
			{Op: p.Local}, {Op: p.Apply, A: 6, B: 1}, {Op: p.Equal, A: 7, B: 1},
			{Op: p.Filter, A: 2, B: 4},
		},
		Locations: make([]source.Location, 10),
	}
}

func TestFilterSpaces(t *testing.T) {
	code := filteredMappings(10)
	for _, w := range []*Worker{New(code), NewPlanned(&p.Plan{Program: code})} {
		got := w.get(9, nil)
		if len(w.Pool.Items(got)) != 512 {
			t.Fatal("unexpected cardinality")
		}
		// The ordinary enumerator materializes the entire domain.
		if want := w.quantify(9, code.Code[9], nil); !w.equal(got, want) {
			t.Fatal("different selected functions")
		}
	}
	large := filteredMappings(17)
	large.Code[8] = p.Instr{Value: value.False}
	w := New(large)
	if got := w.get(9, nil); len(w.Pool.Items(got)) != 0 || w.Pool.Mark() > 300 {
		t.Fatal("rejected mappings retained", w.Pool.Mark())
	}
}

func BenchmarkFilterSpaces(b *testing.B) {
	w := New(filteredMappings(10))
	for b.Loop() {
		if len(w.Pool.Items(w.get(9, nil))) != 512 {
			b.Fatal("unexpected cardinality")
		}
		w.Pool.Reset(0)
	}
}
