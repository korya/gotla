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

// Candidate membership in {s \in SUBSET SUBSET (1..8) : s = {{1}}}.
func powerFilterWorker() *Worker {
	code := &p.Program{Composite: true, Locals: 1, Bounds: []p.Bound{{Domain: 4, Slots: []int{0}}},
		Args: []int{0, 5, 0, 8},
		Code: []p.Instr{
			{Value: value.Int(1)}, {Value: value.Int(8)}, {Op: p.Range, A: 0, B: 1},
			{Op: p.Power, A: 2}, {Op: p.Power, A: 3}, {Op: p.Set, B: 1}, {Op: p.Set, A: 1, B: 2},
			{Op: p.Local}, {Op: p.Equal, A: 7, B: 6}, {Op: p.Filter, A: 2, B: 4}, {Op: p.Contains, A: 6, B: 9},
		}, Locations: make([]source.Location, 11)}
	return New(code)
}

func TestPowerFilter(t *testing.T) {
	w := powerFilterWorker()
	if ok, e := w.Predicate(10, nil); e != nil || !ok {
		t.Fatal(ok, e)
	}
	w.code.Code[8].Op = p.NotEqual
	if ok, e := w.Predicate(10, nil); e != nil || ok {
		t.Fatal(ok, e)
	}
}
func BenchmarkPowerFilter(b *testing.B) {
	w := powerFilterWorker()
	for b.Loop() {
		if ok, e := w.Predicate(10, nil); e != nil || !ok {
			b.Fatal(ok, e)
		}
	}
}

func cardinalityGraph(n, k int) *p.Program {
	return &p.Program{
		Composite: true, Locals: 2,
		Bounds: []p.Bound{{Domain: 4, Slots: []int{0}}, {Domain: 5, Slots: []int{1}}},
		Args:   []int{1, 9, 0, 10},
		Code: []p.Instr{
			{Value: value.Int(1)}, {Value: value.Int(n)}, {Op: p.Range, A: 0, B: 1},
			{Op: p.Power, A: 2}, {Op: p.Power, A: 3}, {Op: p.Local}, {Op: p.Local, A: 1},
			{Op: p.Size, A: 6}, {Value: value.Int(k)}, {Op: p.Equal, A: 7, B: 8},
			{Op: p.ForAll, B: 2}, {Op: p.Filter, A: 2, B: 4},
		}, Locations: make([]source.Location, 12),
	}
}

func TestCardinalityGraph(t *testing.T) {
	for n := 0; n <= 3; n++ {
		for k := -1; k <= n+1; k++ {
			code := cardinalityGraph(n, k)
			for _, w := range []*Worker{New(code), NewPlanned(&p.Plan{Program: code})} {
				got := w.get(11, nil)
				want := w.quantify(11, code.Code[11], nil)
				if !w.equal(got, want) {
					t.Fatalf("graph mismatch with n=%d k=%d", n, k)
				}
			}
		}
	}
}

func BenchmarkCardinalityGraph(b *testing.B) {
	w := New(cardinalityGraph(5, 2))
	for b.Loop() {
		if len(w.Pool.Items(w.get(11, nil))) != 1024 {
			b.Fatal("graph count")
		}
		w.Pool.Reset(0)
	}
}

func TestOrderedPowerset(t *testing.T) {
	w := New(&p.Program{Composite: true})
	for n := 0; n <= 9; n++ {
		var a, want []value.Word
		for i := range n {
			a = append(a, value.Int(i-3))
		}
		for mask := range 1 << n {
			var group []value.Word
			for j, v := range a {
				if mask&(1<<j) != 0 {
					group = append(group, v)
				}
			}
			want = append(want, w.Pool.Set(group))
		}
		if !w.equal(w.power(0, a), w.Pool.Set(want)) {
			t.Fatalf("noncanonical powerset for n=%d", n)
		}
		w.Pool.Reset(0)
	}
}
