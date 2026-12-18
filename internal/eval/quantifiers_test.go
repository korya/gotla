package eval

import (
	"context"
	"errors"
	"slices"
	"testing"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

// Both groups draw from the input set. Print each pair until the first
// equal pair for Exists or the first unequal pair for ForAll.
func pairTest(op p.Op) *p.Program {
	return &p.Program{
		Composite: true, Locals: 2, Variables: []string{"s"},
		Bounds: []p.Bound{{Domain: 0, Slots: []int{0}}, {Domain: 0, Slots: []int{1}}},
		Args:   []int{1, 2, 4, 5, 0, 1, 6},
		Code: []p.Instr{
			{Op: p.Current}, {Op: p.Local}, {Op: p.Local, A: 1},
			{Op: p.Tuple, B: 2}, {Op: p.Print, A: 3, Effect: true},
			{Op: p.Equal, A: 1, B: 2}, {Op: p.And, A: 2, B: 4, Effect: true},
			{Op: op, A: 4, B: 7, Effect: true},
		},
		Locations: make([]source.Location, 8),
	}
}

func TestSimpleBounds(t *testing.T) {
	code := pairTest(p.Exists)
	w := NewPlanned(&p.Plan{Program: code})
	if !w.simpleBounds([]int{0, 1}) {
		t.Fatal("two independent groups should use direct loops")
	}
	code.Code = append(code.Code, p.Instr{Op: p.Range})
	for _, bound := range []p.Bound{
		{Domain: 0, Slots: []int{1}, Tuple: true},
		{Domain: 0, Slots: []int{1, 2}},
		{Domain: 8, Slots: []int{1}},
	} {
		code.Bounds[1] = bound
		if w.simpleBounds([]int{0, 1}) {
			t.Fatal("expected general iterator", bound)
		}
	}
}

func TestDirectQuantifiers(t *testing.T) {
	for _, op := range []p.Op{p.ForAll, p.Exists} {
		code := pairTest(op)
		for _, w := range []*Worker{New(code), NewPlanned(&p.Plan{Program: code})} {
			var pairs []value.Word
			w.Print = func(x value.Word) error {
				a := w.Pool.Items(x)
				pairs = append(pairs, a[1], a[3])
				return nil
			}
			empty := state.View{w.Pool.Set(nil)}
			if ok, err := w.Predicate(7, empty); err != nil || ok != (op == p.ForAll) || len(pairs) != 0 {
				t.Fatal(op, ok, err, pairs)
			}
			row := state.View{w.Pool.Set([]value.Word{value.Int(2), value.Int(1)})}
			want := []value.Word{value.Int(1), value.Int(1)}
			if op == p.ForAll {
				want = append(want, value.Int(1), value.Int(2))
			}
			if ok, err := w.Predicate(7, row); err != nil || ok != (op == p.Exists) || !slices.Equal(pairs, want) {
				t.Fatal(op, ok, err, pairs)
			}
			ctx, cancel := context.WithCancel(t.Context())
			w.Context = ctx
			cancel()
			if _, err := w.Predicate(7, row); !errors.Is(err, context.Canceled) {
				t.Fatal(err)
			}
		}
	}
}

func scanProgram(op p.Op) *p.Program {
	return &p.Program{
		Composite: true, Locals: 1, Variables: []string{"s"},
		Bounds: []p.Bound{{Domain: 0, Slots: []int{0}}},
		Args:   []int{0, 2},
		Code: []p.Instr{
			{Op: p.Current}, {Op: p.Local}, {Op: p.Print, A: 1, Effect: true},
			{Op: op, B: 2, Effect: true},
		},
		Locations: []source.Location{{}, {}, {}, {Line: 17}},
	}
}

func TestCollectionScan(t *testing.T) {
	// The input outlives the scratch reset. Cancel after the first result.
	for _, op := range []p.Op{p.Image, p.Filter, p.Choose} {
		code := scanProgram(op)
		w := NewPlanned(&p.Plan{Program: code})
		ctx, cancel := context.WithCancel(t.Context())
		w.Context = ctx
		defer cancel()
		row := state.View{w.Pool.Set([]value.Word{value.False, value.True})}
		mark := w.Pool.Mark()
		calls := 0
		w.Print = func(x value.Word) error {
			calls++
			cancel()
			return nil
		}
		ok, err := w.Predicate(3, row)
		if op == p.Choose {
			if err != nil || ok {
				t.Fatal("expected first witness FALSE", ok, err)
			}
			w.Context = t.Context()
			if _, err := w.Predicate(3, state.View{w.Pool.Set(nil)}); err == nil || err.(*source.Error).Location.Line != 17 {
				t.Fatal("missing CHOOSE error", err)
			}
		} else if !errors.Is(err, context.Canceled) || w.Pool.Mark() != mark {
			t.Fatal(op, err, w.Pool.Mark())
		}
		if calls != 1 {
			t.Fatal(op, calls)
		}
		if op != p.Choose {
			w.Context = t.Context()
			w.Print = func(value.Word) error { return nil }
			want := []value.Word{value.False, value.True}
			if op == p.Image {
				want = []value.Word{value.True}
			}
			if got := w.Pool.Items(w.get(3, row)); !slices.Equal(got, want) {
				t.Fatal(op, got)
			}
		}
	}
}

func TestImageLimit(t *testing.T) {
	code := scanProgram(p.Image)
	code.Args[1] = 1
	code.Code[3].Effect = false
	w := NewPlanned(&p.Plan{Program: code})
	x, items := w.Pool.Alloc(value.Set, maxElements+1)
	for i := range items {
		items[i] = value.Int(i)
	}
	_, err := w.Predicate(3, state.View{x})
	var problem *source.Error
	if !errors.As(err, &problem) || problem.Kind != "unsupported" || problem.Location.Line != 17 {
		t.Fatal(err)
	}
}

func BenchmarkQuantifiers(b *testing.B) {
	// Search all 8 x 8 pairs for a sum greater than the maximum possible.
	code := &p.Program{
		Composite: true, Locals: 2, Variables: []string{"s"},
		Bounds: []p.Bound{{Domain: 0, Slots: []int{0}}, {Domain: 0, Slots: []int{1}}},
		Args:   []int{0, 1, 5},
		Code: []p.Instr{
			{Op: p.Current}, {Op: p.Local}, {Op: p.Local, A: 1},
			{Op: p.Add, A: 1, B: 2}, {Op: p.Literal, Value: value.Int(15)},
			{Op: p.Equal, A: 3, B: 4}, {Op: p.Exists, B: 3},
		},
	}
	for _, name := range []string{"control", "planned"} {
		b.Run(name, func(b *testing.B) {
			w := New(code)
			if name == "planned" {
				w = NewPlanned(&p.Plan{Program: code})
			}
			var items [8]value.Word
			for i := range items {
				items[i] = value.Int(i)
			}
			row := state.View{w.Pool.Set(items[:])}
			b.ReportAllocs()
			for b.Loop() {
				if ok, err := w.Predicate(6, row); err != nil || ok {
					b.Fatal(ok, err)
				}
			}
		})
	}
}

// Every visit constructs a temporary pair. The input and any values saved
// by an outer scope must remain valid throughout the scan.
func TestQuantifierScratch(t *testing.T) {
	for _, shared := range []bool{false, true} {
		code := pairTest(p.ForAll)
		code.Code[5] = p.Instr{Op: p.Literal, Value: value.True}
		if shared {
			code.Bounds[0].Slots = []int{0, 1}
			code.Args[5] = 0
			code.Code[7].A = 5
		}
		for _, w := range []*Worker{New(code), NewPlanned(&p.Plan{Program: code})} {
			domain, items := w.Pool.Alloc(value.Set, 32)
			for j := range items {
				items[j] = value.Int(j)
			}
			start := w.Pool.Mark()
			count := 0
			w.Print = func(x value.Word) error {
				a := w.Pool.Items(x)
				if w.Pool.Mark() > smallEntries+1 || a[1] != items[count/32] || a[3] != items[count%32] {
					t.Fatalf("shared=%v visit=%d mark=%d pair=%v", shared, count, w.Pool.Mark(), a)
				}
				count++
				return nil
			}
			if ok, err := w.Predicate(7, state.View{domain}); err != nil || !ok || count != 1024 || w.Pool.Mark() != start {
				t.Fatal(ok, err, count, w.Pool.Mark())
			}
		}
	}
}

func TestSelectorScratch(t *testing.T) {
	// Build one tuple per test and match only the last input.
	for _, op := range []p.Op{p.Exists, p.Choose, p.Filter} {
		code := pairTest(op)
		code.Args[5] = 0
		code.Code[7].A = 5
		code.Code[2] = p.Instr{Op: p.Literal, Value: value.Int(511)}
		plan := &p.Plan{Program: code, Guards: map[int][]p.GuardArm{7: {{Tail: []int{4, 5}}}}}
		for _, w := range []*Worker{New(code), NewPlanned(plan)} {
			domain, items := w.Pool.Alloc(value.Set, 512)
			for j := range items {
				items[j] = value.Int(j)
			}
			calls := 0
			w.Print = func(value.Word) error { calls++; return nil }
			got := w.get(7, state.View{domain})
			if calls != 512 || w.Pool.Mark() > smallEntries+1 {
				t.Fatal(op, calls, w.Pool.Mark())
			}
			switch op {
			case p.Exists:
				if got != value.True {
					t.Fatal(got)
				}
			case p.Choose:
				if got != items[511] {
					t.Fatal(got)
				}
			case p.Filter:
				if !slices.Equal(w.Pool.Items(got), items[511:]) {
					t.Fatal(w.Pool.Items(got))
				}
			}
		}
	}
}

func TestQuantifierBorrow(t *testing.T) {
	// A planned function constructed by the first visit belongs to the entire predicate.
	plan := functionPlan()
	w := NewPlanned(plan)
	w.exec.active = true
	row := state.View{value.Int(5)}
	w.Pool.Alloc(value.Set, smallWords+1)
	mark := w.markBody()
	x := w.get(3, row)
	w.recycle(mark, 0)
	w.Pool.Set(nil)
	if y := w.get(3, row); y != x || !slices.Equal(w.Pool.Items(y), []value.Word{value.Int(1), value.Int(5)}) {
		t.Fatal("recycled borrowed function", x, y)
	}
	// Once the borrowed function predates the mark, reuse later scratch.
	mark = w.markBody()
	w.Pool.Set(nil)
	w.recycle(mark, 0)
	if w.Pool.Mark() != mark.scratch {
		t.Fatal("pinned unrelated results")
	}
}

func BenchmarkQuantifierScratch(b *testing.B) {
	code := pairTest(p.ForAll)
	code.Code[5] = p.Instr{Op: p.Literal, Value: value.True}
	w := NewPlanned(&p.Plan{Program: code})
	domain, items := w.Pool.Alloc(value.Set, 32)
	for j := range items {
		items[j] = value.Int(j)
	}
	row := state.View{domain}
	w.Print = func(value.Word) error { return nil }
	b.ReportAllocs()
	for b.Loop() {
		if ok, err := w.Predicate(7, row); err != nil || !ok {
			b.Fatal(ok, err)
		}
	}
}

// The row path must produce the same ordered subset as repeated probes.
// Exercise stable, promoted and still borrowed inputs with both evaluators.
func TestRelationScan(t *testing.T) {
	code := &p.Program{
		Composite: true, Locals: 2, Variables: []string{"domain", "edges"},
		Bounds: []p.Bound{{Domain: 0, Slots: []int{1}}}, Args: []int{1, 2, 0, 5},
		Code: []p.Instr{
			{Op: p.Current}, {Op: p.Local}, {Op: p.Local, A: 1}, {Op: p.Tuple, B: 2},
			{Op: p.Current, A: 1}, {Op: p.Contains, A: 3, B: 4}, {Op: p.Filter, A: 2, B: 4, Path: p.FilterRelation},
		},
		Locations: make([]source.Location, 7),
	}
	for _, w := range []*Worker{New(code), NewPlanned(&p.Plan{Program: code})} {
		w.Context = t.Context()
		var domain, pairs []value.Word
		for j := range 16 {
			domain = append(domain, value.Int(j))
			pairs = append(pairs, w.Pool.Tuple([]value.Word{value.Int(j % 2), value.Int(j)}))
		}
		edges := w.Pool.Set(pairs)
		row := state.View{w.Pool.Keep(w.Pool.Set(domain)), w.Pool.Keep(edges)}
		for _, set := range []value.Word{row[1], edges, w.Pool.Set(pairs)} {
			row[1] = set
			for i := range 3 {
				w.locals[0] = value.Int(i)
				got, err := w.expr(6, row)
				var want []value.Word
				for j, v := range domain {
					if j%2 == i {
						want = append(want, v)
					}
				}
				if err != nil || !slices.Equal(w.Pool.Items(got), want) {
					t.Fatal(i, got, err)
				}
			}
		}
	}
}

// Exercise a filter in a large scope after scratch reuse has started.
// Its body builds a tuple, with no argument saves during the scan.
func BenchmarkScopedFilter(b *testing.B) {
	const slot = 128
	code := &p.Program{
		Composite: true, Locals: slot + 1, Variables: []string{"s"},
		Args: []int{1, 0, 5}, Bounds: []p.Bound{{Domain: 0, Slots: []int{slot}}},
		Code: []p.Instr{
			{Op: p.Current}, {Op: p.Local, A: slot}, {Op: p.Tuple, B: 1},
			{Op: p.Length, A: 2}, {Op: p.Literal, Value: value.Int(1)},
			{Op: p.Equal, A: 3, B: 4}, {Op: p.Filter, A: 1, B: 3},
		},
	}
	w := NewPlanned(&p.Plan{Program: code})
	w.Pool.Alloc(value.Set, smallWords+1)
	domain, items := w.Pool.Alloc(value.Set, 128)
	for i := range items {
		items[i] = value.Int(i)
	}
	from := state.View{domain}
	mark := w.Pool.Mark()
	b.ReportAllocs()
	for b.Loop() {
		if got := w.get(6, from); got != domain || w.Pool.Mark() != mark {
			b.Fatal(got, w.Pool.Mark())
		}
	}
}
