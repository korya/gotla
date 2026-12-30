package eval

import (
	"context"
	"errors"
	"slices"
	"testing"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

func productPlan() *p.Plan {
	c := &p.Program{Composite: true, Locals: 1, Variables: []string{"x"}, Strings: []string{"a", "b"},
		Rendering: &p.Rendering{Ordered: true, Retain: true, Ranks: map[string]int{"a": 2, "b": 1}},
		Code:      []p.Instr{{Op: p.Current}, {Op: p.Literal, Value: value.Int(0)}, {Op: p.Set, B: 1}, {Op: p.Product, B: 2}, {Op: p.Literal, Value: value.True}, {Op: p.Filter, A: 1, B: 3}},
		Bounds:    []p.Bound{{Domain: 3, Slots: []int{0}}}, Args: []int{1, 0, 4}}
	q := p.Projection{Count: 1}
	q.Inputs[0] = p.Input{Op: p.Current}
	return &p.Plan{Program: c, FilterInputs: map[int]p.Projection{5: q}}
}

func TestTrackedProduct(t *testing.T) {
	plan := productPlan()
	w := NewPlanned(plan)
	a, b := value.String(0), value.String(1)
	row := state.View{w.Pool.Set([]value.Word{b, a, a})}
	first := w.get(5, row)
	key, h, ok := w.trackedKey(5, plan.FilterInputs[5], row)
	if !ok || w.exec.tracked.filters[h%trackedFilterBuckets].key != key {
		t.Fatal("cold result missing")
	}
	w.locals[0] = value.False
	second := w.get(5, row)
	items := w.Pool.Items(second)
	if w.locals[0] != value.False || first == second || !w.Pool.Equal(first, second) || len(items) != 2 || items[0] == w.Pool.Items(first)[0] {
		t.Fatal("expected fresh hit")
	}
	order, err := w.Pool.Enumeration(items)
	if err != nil || order[0] != items[1] || !w.has(items, order[0]) {
		t.Fatal(items, order, err)
	}
	w.exec.tracked.filters[h%trackedFilterBuckets].key.site++
	w.get(5, row)
	if w.locals[0] == value.False {
		t.Fatal("collision")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	w.Context = ctx
	if err := func() (err error) { defer catch(&err); w.get(5, row); return }(); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestTrackedInputs(t *testing.T) {
	plan := productPlan()
	w := NewPlanned(plan)
	key := func(x value.Word) trackedKey {
		k, _, ok := w.trackedKey(5, plan.FilterInputs[5], state.View{x})
		if !ok {
			t.Fatal("key missing")
		}
		return k
	}
	flat := func() value.Word { return w.Pool.Set([]value.Word{value.Int(1)}) }
	a := key(flat())
	b := key(w.Pool.MarkForm(flat(), value.Interval, nil))
	if a == b || a.args != b.args {
		t.Fatal("form lost")
	}
	w.Pool.Reset(0)
	if key(flat()) != a {
		t.Fatal("key retained scratch")
	}
	w.get(5, state.View{flat()})
	w.Pool = New(plan.Program).Pool
	key(flat())
	for _, e := range w.exec.tracked.filters {
		if e.key.site != 0 {
			t.Fatal("old pool reused")
		}
	}
	empty := w.Pool.Set(nil)
	x := w.get(5, state.View{empty})
	y := w.get(5, state.View{empty})
	if x == y || !slices.Equal(w.Pool.Items(x), w.Pool.Items(y)) || len(w.Pool.Items(y)) != 0 {
		t.Fatal(x, y)
	}
}

func BenchmarkTrackedProduct(b *testing.B) {
	w := NewPlanned(productPlan())
	row := state.View{w.Pool.Keep(w.Pool.Set([]value.Word{value.Int(1), value.Int(2)}))}
	w.get(5, row)
	for b.Loop() {
		w.Pool.Reset(0)
		if len(w.Pool.Items(w.get(5, row))) != 2 {
			b.Fatal()
		}
	}
}

func scalarPlan() *p.Plan {
	// A lazy callee reads a recursive formal. Its original argument was zero.
	c := &p.Program{Composite: true, Locals: 2, Rendering: &p.Rendering{Ordered: true},
		Code: []p.Instr{{Op: p.Literal, Value: value.Int(0)}, {Op: p.Save, B: 0}, {Op: p.Save, A: 1, B: 1}, {Op: p.Scope, A: 1, B: 2, Value: 2}}}
	q := p.Projection{Count: 1}
	q.Inputs[0] = p.Input{Op: p.Save}
	return &p.Plan{Program: c, ScopeInputs: map[int]p.Projection{3: q}}
}

func TestTrackedScalar(t *testing.T) {
	plan := scalarPlan()
	for range 2 {
		t.Run("worker", func(t *testing.T) {
			t.Parallel()
			w := NewPlanned(plan)
			w.depth = 3
			if v := w.get(3, nil); v != value.Int(0) || w.exec.tracked.scalars != nil {
				t.Fatal("forced input")
			}
			for _, n := range []int{1, 2, 1, 0, 3} {
				w.saved[0] = true
				w.locals[0] = value.Int(n)
				w.locals[1] = value.Int(999)
				w.saved[1] = true
				if v := w.get(3, nil); v != value.Int(n) {
					t.Fatal("stale actual", n, v)
				}
				w.saved[1] = false
				if v := w.get(3, nil); v != value.Int(n) || w.saved[1] {
					t.Fatal("expected scalar hit")
				}
			}
			w.Pool.Keep(w.Pool.Set([]value.Word{value.Int(8)}))
			w.Pool.Rollback(0)
			if v := w.get(3, nil); v != value.Int(3) || !w.saved[1] {
				t.Fatal("hit after rollback")
			}
			w.locals[0] = w.Pool.Tuple(nil)
			for range 2 {
				w.saved[1] = false
				if w.get(3, nil) != w.locals[0] || !w.saved[1] {
					t.Fatal("cached composite result")
				}
			}
		})
	}
}

func BenchmarkTrackedScalar(b *testing.B) {
	w := NewPlanned(scalarPlan())
	w.saved[0] = true
	w.locals[0] = value.Int(1)
	w.get(3, nil)
	for b.Loop() {
		if w.get(3, nil) != value.Int(1) {
			b.Fatal()
		}
	}
}

func TestTrackedRetainedInputs(t *testing.T) {
	plan := productPlan()
	w := NewPlanned(plan)
	key := func(x value.Word) trackedKey {
		t.Helper()
		k, _, ok := w.trackedKey(5, plan.FilterInputs[5], state.View{x})
		if !ok {
			t.Fatal("missing input key")
		}
		return k
	}
	set := func(n int) value.Word { return w.Pool.Set([]value.Word{value.Int(n)}) }
	plain := w.Pool.Keep(set(1))
	interval, err := w.Pool.RetainOccurrence(w.Pool.MarkForm(set(1), value.Interval, nil))
	if err != nil {
		t.Fatal(err)
	}
	a, b := key(plain), key(interval)
	if a.args != b.args || a.forms == b.forms {
		t.Fatal("lost interval spelling")
	}
	for _, x := range []value.Word{plain, interval, interval, plain} {
		want := a
		if x == interval {
			want = b
		}
		if key(x) != want {
			t.Fatal("occurrence collision", x)
		}
	}
	// Force replacement by another canonical word in the same bucket.
	other := plain
	for n := range len(w.exec.tracked.inputs) {
		other = w.Pool.Keep(set(n + 2))
	}
	if key(other).args[0] != other || key(plain) != a {
		t.Fatal("reused a colliding word")
	}
	// Scratch words can keep their handle while normalization changes the form.
	scratch := set(1)
	if key(scratch) == a {
		t.Fatal("lost normalization flag")
	}
	w.Pool.Normalize(scratch)
	if key(scratch) != a {
		t.Fatal("stale scratch form")
	}
	w.Pool.Reset(0)
	w.Pool.Rollback(0)
	// Reassign the first tag before probing a recycled word.
	if key(w.Pool.MarkForm(set(3), value.Interval, nil)).forms[0] != 1 {
		t.Fatal("form table survived rollback")
	}
	recycled := w.Pool.Keep(set(3))
	if recycled != plain || key(recycled).forms[0] != 2 {
		t.Fatal("stale tag after rollback")
	}
	w.Pool = New(plan.Program).Pool
	if key(w.Pool.Keep(set(4))).forms[0] != 1 {
		t.Fatal("stale tag from another pool")
	}
}
