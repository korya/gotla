package eval

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

// For site 3 these inputs share the primary slot. The last two also
// collide in overflow. The saved bit distinguishes evaluation from reuse.
func TestOverflowReplacement(t *testing.T) {
	plan := nestedPlan()
	for range 2 {
		w := NewPlanned(plan)
		w.depth = 1
		for _, tc := range []struct {
			key int
			hit bool
		}{
			{4, false}, {4, true}, {345, false}, {345, true}, {2588, false}, {2588, true}, {4, true}, {345, false}, {4, true},
		} {
			clear(w.saved)
			arg := value.Int(tc.key)
			if got := w.get(2, state.View{arg}); got != arg || w.saved[0] == tc.hit {
				t.Fatalf("key %d got %v, evaluated %v", tc.key, got, w.saved[0])
			}
			if tc.key == 4 && !tc.hit && w.exec.overflow != nil {
				t.Fatal("allocated on empty primary slot")
			}
		}
		if w.exec.calls != nil || w.exec.overflow == nil {
			t.Fatal("expected isolated overflow")
		}
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		w.Context = ctx
		w.untilPoll = 0
		err := func() (err error) { defer catch(&err); w.get(2, state.View{value.Int(345)}); return }()
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	}
}

func TestOverflowKeys(t *testing.T) {
	w := NewPlanned(nestedPlan())
	w.depth = 1
	w.exec.recursive = new(memoTable)
	for _, arg := range []value.Word{value.Int(0), value.False, value.Int(-2), value.True, value.Model(1), value.Int(1)} {
		slot, _ := w.exec.recursive.slot(3, arg)
		*slot = memoEntry{def: 99}
		for range 2 {
			if got := w.get(2, state.View{arg}); got != arg {
				t.Fatal(arg, got)
			}
		}
		// Site 11 has the same overflow index as site 3.
		entry := w.exec.overflow.slot(11, arg)
		entry.site = 11
		entry.items[0] = value.Int(999)
		if got := w.get(2, state.View{arg}); got != arg {
			t.Fatal("wrong site", arg, got)
		}
	}
}

// Supply the body result through a local, then reuse its scratch slot
// for unrelated data. A live hit must also survive eviction of its entry.
func TestOverflowCollections(t *testing.T) {
	for _, tc := range []struct {
		kind   value.Kind
		size   int
		nested bool
	}{
		{value.Set, 0, false}, {value.Mapping, 0, false}, {value.Mapping, 6, false},
		{value.Set, 12, false}, {value.Set, 13, false}, {value.Set, 1, true},
	} {
		plan := nestedPlan()
		plan.Program.Code[1] = p.Instr{Op: p.Local, A: 1}
		w := NewPlanned(plan)
		w.depth = 1
		w.exec.recursive = new(memoTable)
		arg := value.Int(345)
		slot, _ := w.exec.recursive.slot(3, arg)
		*slot = memoEntry{def: 99}
		x, a := w.Pool.Alloc(tc.kind, tc.size)
		for i := range a {
			a[i] = value.Int(i)
		}
		if tc.nested {
			a[0] = w.Pool.Set([]value.Word{value.Int(1)})
		}
		expected := slices.Clone(a)
		w.locals[1] = x
		if w.get(2, state.View{arg}) != x {
			t.Fatal("miss changed result")
		}
		entry := w.exec.overflow.slot(3, arg)
		if tc.nested || tc.size > 12 {
			if entry.site != 0 {
				t.Fatal("cached oversized or nested collection", tc)
			}
			continue
		}
		w.Pool.Reset(0)
		w.locals[1] = w.Pool.Set([]value.Word{value.Int(99)})
		got := w.get(2, state.View{arg})
		w.get(2, state.View{value.Int(2588)})
		if entry.arg != value.Int(2588) || value.KindOf(got) != tc.kind || !slices.Equal(w.Pool.Items(got), expected) || w.Pool.Retained() != 0 {
			t.Fatal("lost collection or retained result", tc)
		}
	}
}

func TestOverflowNestedFault(t *testing.T) {
	// Both sites miss in the primary and share an overflow slot. The
	// inner helper completes before the outer division fails.
	plan := nestedPlan()
	c := plan.Program
	c.Locations = make([]source.Location, 6)
	c.Code = append(c.Code, p.Instr{Op: p.Literal, Value: value.Int(0)})
	c.Code[3] = p.Instr{Op: p.Div, A: 2, B: 5}
	plan.Calls[4] = []int{5}
	outer := value.Int(0)
	inner := value.Int(2) // (5-3)*37 mod 8
	worker := func() *Worker {
		w := NewPlanned(plan)
		w.depth = 1
		w.exec.recursive = new(memoTable)
		for site, x := range map[int]value.Word{5: outer, 3: inner} {
			slot, _ := w.exec.recursive.slot(site, x)
			*slot = memoEntry{def: 99}
		}
		return w
	}
	w := worker()
	if _, err := w.Predicate(4, state.View{inner}); err == nil || !strings.Contains(err.Error(), "expected positive divisor") {
		t.Fatal("expected division failure", err)
	}
	entry := w.exec.overflow.slot(5, outer)
	if entry.site != 3 || entry.arg != inner || entry.items[0] != inner {
		t.Fatal("lost inner result", entry)
	}
	// Repeat with a valid divisor on a fresh worker. The outer call
	// may now replace the completed inner result.
	c.Code = append(c.Code, p.Instr{Op: p.Literal, Value: value.Int(2)})
	c.Code[3] = p.Instr{Op: p.Div, A: 2, B: 6}
	w = worker()
	if got := w.get(4, state.View{inner}); got != value.Int(1) {
		t.Fatal(got)
	}
	entry = w.exec.overflow.slot(5, outer)
	if entry.site != 5 || entry.arg != outer || entry.items[0] != value.Int(1) {
		t.Fatal("missing outer result", entry)
	}
}

func BenchmarkOverflowCollection(b *testing.B) {
	plan := nestedPlan()
	plan.Program.Code[1] = p.Instr{Op: p.Local, A: 1}
	w := NewPlanned(plan)
	w.depth = 1
	w.locals[1] = w.Pool.Tuple([]value.Word{value.True, value.False})
	w.get(2, state.View{value.Int(4)})
	row := state.View{value.Int(345)}
	w.get(2, row)
	mark := w.Pool.Mark()
	b.ReportAllocs()
	for b.Loop() {
		x := w.get(2, row)
		if !w.Pool.Equal(x, w.locals[1]) {
			b.Fatal("wrong tuple")
		}
		w.Pool.Reset(mark)
	}
}

func TestOverflowRetention(t *testing.T) {
	c := &p.Program{Composite: true, Locals: 2, Args: []int{0},
		Code: []p.Instr{{Op: p.Local}, {Op: p.Set, B: 1}, {Op: p.CachedCall, A: 1, B: 2, Value: 1}}}
	w := NewPlanned(&p.Plan{Program: c, Calls: map[int][]int{2: {0}}})
	w.depth = 1
	var warm int
	for i := range 80000 {
		w.locals[0] = value.Int(i)
		for range 2 {
			x := w.get(2, nil)
			if value.KindOf(x) != value.Set || !slices.Equal(w.Pool.Items(x), []value.Word{value.Int(i)}) {
				t.Fatal("wrong singleton", i)
			}
			w.Pool.Reset(0)
		}
		if i == 9999 {
			warm = w.Pool.ScratchWords()
		}
	}
	if n := w.Pool.Retained(); n == 0 || n > len(w.exec.recursive) || w.exec.overflow == nil || w.exec.calls != nil {
		t.Fatal("unexpected retained storage", n)
	}
	if n := w.Pool.ScratchWords(); n != warm {
		t.Fatal("scratch grew after warmup", warm, n)
	}
}

// Evaluate both optimized predicate paths with the same warm helper.
// The set contains only TRUE, so both answers must track x.
func TestOverflowPredicates(t *testing.T) {
	plan := nestedPlan()
	c := plan.Program
	c.Code[2].Test = p.CallTest
	c.Args = []int{5}
	c.Code = append(c.Code, p.Instr{Op: p.Literal, Value: value.True}, p.Instr{Op: p.Set, B: 1},
		p.Instr{Op: p.Contains, A: 2, B: 6, Test: p.CallMemberTest})
	w := NewPlanned(plan)
	w.depth = 1
	w.exec.recursive = new(memoTable)
	for _, arg := range []value.Word{value.True, value.False, value.True} {
		slot, _ := w.exec.recursive.slot(3, arg)
		*slot = memoEntry{def: 99}
		row := state.View{arg}
		w.get(2, row)
		for _, id := range []int{2, 7} {
			clear(w.saved)
			w.reads = 0
			got, err := w.test(id, row)
			if err != nil || got != (arg == value.True) || w.saved[0] || w.reads != 1 {
				t.Fatal(id, arg, got, err, w.saved, w.reads)
			}
		}
	}
}
