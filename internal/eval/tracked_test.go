package eval

import (
	"context"
	"errors"
	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
	"slices"
	"testing"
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
	if !ok || w.exec.tracked.filters[h%filterBuckets].key != key {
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
	w.exec.tracked.filters[h%filterBuckets].key.site++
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
