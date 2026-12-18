package eval

import (
	"testing"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/value"
)

// {s \in SUBSET x' : Cardinality(s) = 1}
func candidateFilter() *p.Plan {
	c := &p.Program{Composite: true, Locals: 1, Variables: []string{"x"},
		Bounds: []p.Bound{{Domain: 1, Slots: []int{0}}}, Args: []int{0, 5},
		Code: []p.Instr{{Op: p.Candidate}, {Op: p.Power}, {Op: p.Local}, {Op: p.Size, A: 2}, {Value: value.Int(1)}, {Op: p.Equal, A: 3, B: 4}, {Op: p.Filter, B: 2, ObjectSlot: 1}}}
	return &p.Plan{Program: c, Objects: []p.ObjectInputs{{Count: 1, Keys: [3]p.Input{{Op: p.Candidate}}}}}
}

func TestCandidateFilter(t *testing.T) {
	plan := candidateFilter()
	w := NewPlanned(plan)
	if _, _, ok := w.eligible(6, nil); ok {
		t.Fatal("unassigned key")
	}
	w.set[0] = true
	for _, n := range []int{1, 2, 1} {
		// Reuse the same scratch handles for different, nested values.
		w.Pool.Reset(0)
		key := w.Pool.Tuple([]value.Word{value.Int(n)})
		w.row[0] = w.Pool.Set([]value.Word{key})
		v := w.get(6, nil)
		if v.Temporary() || !w.equal(v, w.Pool.Set([]value.Word{w.row[0]})) {
			t.Fatal(n, v)
		}
		before, words := w.Pool.Mark(), w.exec.filterWords
		if w.get(6, nil) != v || w.Pool.Mark() != before || w.exec.filterWords != words {
			t.Fatal("miss or duplicate charge")
		}
	}
	if NewPlanned(plan).exec.filterWords != 0 {
		t.Fatal("shared budget")
	}
	w.row[0] = w.Pool.Set(nil)
	w.exec.filterWords = filterBudget
	if _, _, ok := w.eligible(6, nil); ok {
		t.Fatal("exhausted budget")
	}
	if v := w.get(6, nil); !v.Temporary() || len(w.Pool.Items(v)) != 0 {
		t.Fatal("expected uncached empty result")
	}
	w.exec.filterWords = 0
	w.row[0], _ = w.Pool.Alloc(value.Set, maxObjectWords)
	if _, _, ok := w.eligible(6, nil); ok {
		t.Fatal("oversized key")
	}
	// A large result cannot escape into the pool even with an eligible key.
	keys := make([]value.Word, 10)
	for i := range keys {
		keys[i] = value.Int(i)
	}
	plan = candidateFilter()
	plan.Program.Code[4].Value = value.Int(5)
	w = NewPlanned(plan)
	w.set[0] = true
	w.row[0] = w.Pool.Keep(w.Pool.Set(keys))
	if v := w.get(6, nil); !v.Temporary() || len(w.Pool.Items(v)) != 252 || w.exec.filterWords != 0 {
		t.Fatal("oversized result")
	}
}

func BenchmarkCandidateFilter(b *testing.B) {
	for _, cached := range []bool{false, true} {
		name := "direct"
		if cached {
			name = "cached"
		}
		b.Run(name, func(b *testing.B) {
			plan := candidateFilter()
			if !cached {
				plan.Program.Code[6].ObjectSlot = 0
			}
			w := NewPlanned(plan)
			w.set[0] = true
			keys := make([]value.Word, 9)
			for i := range keys {
				keys[i] = value.Int(i)
			}
			b.ReportAllocs()
			for b.Loop() {
				w.row[0] = w.Pool.Set(keys)
				if len(w.Pool.Items(w.get(6, nil))) != len(keys) {
					b.Fatal("wrong count")
				}
				w.Pool.Reset(0)
			}
		})
	}
}
