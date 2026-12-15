package eval

import (
	"testing"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

// Use one input for every field so an incorrect key is observable.
func objectFixture(op p.Op) *p.Plan {
	c := &p.Program{Composite: true, Locals: 1, Variables: []string{"x"}}
	c.Code = []p.Instr{{Op: p.Record, B: 10, ObjectSlot: 1}, {Op: op}}
	for i := 5; i > 0; i-- {
		c.Args = append(c.Args, len(c.Code), 1)
		c.Code = append(c.Code, p.Instr{Op: p.Literal, Value: value.Int(i)})
	}
	var keys p.ObjectInputs
	keys.Count = 1
	keys.Keys[0] = p.Input{Op: op}
	return &p.Plan{Program: c, Objects: []p.ObjectInputs{keys}}
}

func TestCompositeRetention(t *testing.T) {
	plan := objectFixture(p.Current)
	w := NewPlanned(plan)
	other := NewPlanned(plan)
	verify := func(n int) {
		t.Helper()
		x := w.get(0, state.View{value.Int(n)})
		if a, ok := w.Pool.Lookup(x, value.Int(3)); !ok || a != value.Int(n) {
			t.Fatalf("value for %d = %v", n, a)
		}
		w.Pool.Reset(0)
	}
	verify(7)
	verify(7)
	if w.exec.savedObjects != 1 || other.exec.objects != nil || other.Pool.Retained() != 0 {
		t.Fatal("hit or isolation")
	}
	// Force an unrelated key into the slot for 9.
	var saved objectEntry
	for _, e := range w.exec.objects {
		if e.result != 0 {
			saved = e
			break
		}
	}
	if saved.result == 0 {
		t.Fatal("missing entry")
	}
	for i := range w.exec.objects {
		w.exec.objects[i] = saved
	}
	verify(9)
	if w.exec.savedObjects != 2 {
		t.Fatal("false hit on collision")
	}
	w.exec.savedObjects = maxPromotions
	verify(11)
	if w.exec.savedObjects != maxPromotions {
		t.Fatal("over budget")
	}
	verify(7)
}

func TestCompositeTemporary(t *testing.T) {
	plan := objectFixture(p.Local)
	w := NewPlanned(plan)
	for i := 0; i < 4; i++ {
		w.locals[0] = w.Pool.Tuple([]value.Word{value.Int(i)})
		if _, _, ok := w.eligible(0, nil); ok {
			t.Fatal("temporary admitted")
		}
		a, ok := w.Pool.Lookup(w.get(0, nil), value.Int(5))
		if !ok || w.Pool.Items(a)[1] != value.Int(i) {
			t.Fatal("stale temporary")
		}
		w.Pool.Reset(0)
	}
	if w.exec.savedObjects != 0 {
		t.Fatal("retained temporary key")
	}
	w.locals[0] = value.Int(-2)
	if _, _, ok := w.eligible(0, nil); !ok {
		t.Fatal("negative scalar bypassed")
	}
	w.depth = 1
	w.get(0, nil)
	if w.exec.savedObjects != 0 {
		t.Fatal("nested call admitted")
	}
	big, _ := w.Pool.Alloc(value.Set, maxObjectWords+1)
	n := maxObjectWords
	if w.smallTree(big, &n) {
		t.Fatal("oversized temporary")
	}
}

func TestCompositeSuccessor(t *testing.T) {
	w := NewPlanned(objectFixture(p.After))
	if _, _, ok := w.eligible(0, nil); ok {
		t.Fatal("absent successor")
	}
	for _, n := range []int{1, 2, 1} {
		w.after = state.View{value.Int(n)}
		if v, ok := w.Pool.Lookup(w.get(0, nil), value.Int(2)); !ok || v != value.Int(n) {
			t.Fatal("stale successor")
		}
		w.Pool.Reset(0)
	}
	if w.exec.savedObjects != 2 {
		t.Fatal("wrong key count")
	}
}
