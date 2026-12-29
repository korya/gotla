package eval

import (
	"context"
	"errors"
	"slices"
	"testing"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/value"
)

func comparisonPlan(size, hit int) *p.Plan {
	text := &p.Shape{Text: true}
	tuple := &p.Shape{Tuple: true, Parts: []*p.Shape{text}}
	args := make([]int, 2+size)
	args[1] = 1
	for j := range size {
		args[j+2] = 3
	}
	if hit >= 0 {
		args[hit+2] = 2
	}
	return &p.Plan{DirectSets: true, Program: &p.Program{
		Strings: []string{"é", "e"}, Composite: true, Variables: []string{"x"}, Args: args,
		Code: []p.Instr{
			{Value: value.String(0)}, {Value: value.String(1)},
			{Op: p.Tuple, B: 1}, {Op: p.Tuple, A: 1, B: 2},
			{Op: p.Set, A: 2, B: size + 2}, {Op: p.Contains, A: 0, B: 4},
		}, Locations: make([]source.Location, 6),
		Comparisons: &p.Comparisons{Code: []*p.Shape{text, text, tuple, tuple, {Element: tuple, Order: p.Fresh}, nil}, Mixed: []bool{5: true}},
	}}
}

func TestComparisonLookup(t *testing.T) {
	for _, n := range []int{0, 1, 8, 9, 11, 12, 64, 1024} {
		for _, hit := range []int{-1, 0, n - 1} {
			if hit >= n {
				continue
			}
			plan := comparisonPlan(n, hit)
			ordinary, planned := New(plan.Program), NewPlanned(plan)
			for _, w := range []*Worker{ordinary, planned} {
				got, err := w.Predicate(5, nil)
				if err != nil || got != (hit >= 0) {
					t.Fatal(n, hit, got, err)
				}
			}
			planned.boundShapes[0] = plan.Program.Comparisons.Code[2]
			if ordinary.boundShapes[0] != nil {
				t.Fatal("assignment frame leaked between workers")
			}
		}
	}
}

func TestComparisonDirection(t *testing.T) {
	plan := comparisonPlan(1, 0)
	w := NewPlanned(plan)
	x := value.String(0)
	tuple := w.Pool.Tuple([]value.Word{x})
	shape := w.origin(2)
	if w.equal(tuple, x) || !w.directional(5, tuple, x, shape, w.origin(0), 0) {
		t.Fatal("language versus storage equality")
	}
	nested := w.Pool.Tuple([]value.Word{tuple})
	if !w.directional(5, nested, tuple, &p.Shape{Tuple: true, Parts: []*p.Shape{shape}}, shape, 0) {
		t.Fatal("nested")
	}
	for _, check := range []func(){
		func() { w.directional(5, x, tuple, w.origin(0), shape, 0) },
		func() { w.directional(5, tuple, x, nil, w.origin(0), 0) },
		func() { w.directional(5, tuple, x, &p.Shape{OtherMapping: true}, w.origin(0), 0) },
		func() { w.normalizedItems(5, lookup{items: []value.Word{value.Model(0), x, tuple}}) },
		func() { w.normalizedItems(5, lookup{items: []value.Word{w.Pool.Tuple(nil), tuple, nested}}) },
		func() {
			w.probeSet(5, lookup{order: p.Normalized, items: []value.Word{x, value.String(1)}}, tuple, shape)
		},
	} {
		err := func() (err error) { defer catch(&err); check(); return nil }()
		var e *source.Error
		if !errors.As(err, &e) || e.Kind != "unsupported" {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	w.Context = ctx
	if _, err := w.Predicate(5, nil); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func BenchmarkComparisonLookup(b *testing.B) {
	for _, tc := range []struct {
		name   string
		n, hit int
	}{
		{"short", 8, 7}, {"early", 1024, 0}, {"late", 1024, 1023}, {"miss", 1024, -1},
	} {
		b.Run(tc.name, func(b *testing.B) {
			w := NewPlanned(comparisonPlan(tc.n, tc.hit))
			b.ReportAllocs()
			for b.Loop() {
				ok, err := w.Predicate(5, nil)
				if err != nil || ok != (tc.hit >= 0) {
					b.Fatal(err)
				}
			}
		})
	}
	b.Run("prepared", func(b *testing.B) {
		w := New(comparisonPlan(1, 0).Program)
		xs := slices.Repeat([]value.Word{value.String(0)}, 8)
		l := w.prepare(4, nil)
		b.ReportAllocs()
		for b.Loop() {
			for _, x := range xs {
				if !w.probeSet(5, l, x, w.origin(0)) {
					b.Fatal("miss")
				}
			}
		}
	})
}

func TestComparisonMemo(t *testing.T) {
	// The same helper is called with two scalar keys and a tuple. A
	// sorted cached result is suitable only for a text probe of text.
	plan := comparisonPlan(1, 0)
	c := plan.Program
	c.Locals = 2
	c.Code[1] = p.Instr{Op: p.Local}
	c.Code[3] = p.Instr{Op: p.Save, A: 1, B: 1}
	c.Args[2] = 3
	c.Code = append(c.Code, p.Instr{Op: p.CachedCall, A: 1, B: 2, Value: 4})
	c.Locations = append(c.Locations, source.Location{})
	c.Code[5].B = 6
	c.Comparisons.Code = append(c.Comparisons.Code, c.Comparisons.Code[4])
	c.Comparisons.Mixed = append(c.Comparisons.Mixed, false)
	plan.Calls = map[int][]int{6: {1}}
	w := NewPlanned(plan)
	x := value.String(0)
	tuple := w.Pool.Tuple([]value.Word{x})
	for _, arg := range []value.Word{x, value.String(1), x, tuple, x} {
		w.locals[0] = arg
		got, err := w.Predicate(5, nil)
		if err != nil || got != (arg != value.String(1)) {
			t.Fatal(arg, got, err)
		}
	}
	if len(w.exec.calls) != 2 {
		t.Fatal("expected exactly the two scalar keys", w.exec.calls)
	}
	// A scalar-only mask cannot decide a tuple probe. Check the reverse
	// direction even when the text ID happens to fit in the mask.
	c.Code[5].A, c.Code[5].B = 2, 4
	c.Code[5].Value = 1 << x
	c.Args[2] = 0
	c.Comparisons.Code[4] = &p.Shape{Order: p.Fresh, Element: c.Comparisons.Code[0]}
	var e *source.Error
	if _, err := NewPlanned(plan).Predicate(5, nil); !errors.As(err, &e) || e.Kind != "unsupported" {
		t.Fatal(err)
	}
}
