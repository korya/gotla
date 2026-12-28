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

func functionPlan() *p.Plan {
	// F == [i \in {1} |-> x]. Compare F with a second use of F.
	c := &p.Program{Composite: true, Locals: 1, Variables: []string{"x"},
		Args: []int{0, 0, 2}, Bounds: []p.Bound{{Domain: 1, Slots: []int{0}}},
		Code:      []p.Instr{{Op: p.Literal, Value: value.Int(1)}, {Op: p.Set, B: 1}, {Op: p.Current}, {Op: p.Function, A: 1, B: 3}, {Op: p.Equal, A: 3, B: 3}},
		Locations: make([]source.Location, 5)}
	return &p.Plan{Program: c, Slots: 1, Functions: []int{0, 0, 0, 1, 0}}
}

func TestPlannedFunctions(t *testing.T) {
	plan := functionPlan()
	w := NewPlanned(plan)
	row := state.View{value.Int(5)}
	w.exec.active = true
	x := w.get(3, row)
	mark := w.Pool.Mark()
	if w.get(3, row) != x || w.Pool.Mark() != mark {
		t.Fatal("missed hit")
	}
	w.after = state.BorrowTarget(state.View{value.Int(6)}, nil)
	w.post = true
	if w.equal(x, w.get(3, row)) {
		t.Fatal("post-state alias")
	}
	w.post = false
	w.exec.endPredicate()
	w.Pool.Reset(0)
	if w.get(3, row) == w.get(3, row) {
		t.Fatal("reused during generation")
	}
	for j := range 2 {
		t.Run(string(rune('a'+j)), func(t *testing.T) {
			t.Parallel()
			w := NewPlanned(plan)
			for i := range 4 {
				if ok, err := w.Predicate(4, state.View{value.Int(i)}); !ok || err != nil || w.exec.active || w.exec.functions[1] != 0 || w.Pool.Mark() != 0 {
					t.Fatal(ok, err)
				}
			}
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			w.Context = ctx
			if _, err := w.Predicate(4, row); !errors.Is(err, context.Canceled) || w.exec.active || w.Pool.Mark() != 0 {
				t.Fatal(err)
			}
		})
	}
}

func TestFields(t *testing.T) {
	c := &p.Program{Composite: true, Locals: 1, Code: []p.Instr{{Op: p.Field, Value: value.Int(2)}}, Locations: []source.Location{{Line: 17}}}
	w := NewPlanned(&p.Plan{Program: c, Fields: true})
	for _, pairs := range [][]value.Word{{4, 0, 8, value.True}, {4, 0, 8, value.True}, {8, value.True}, {4, 0, 8, value.True}} {
		x, a := w.Pool.Alloc(value.Mapping, len(pairs))
		copy(a, pairs)
		w.locals[0] = x
		if ok, e := w.Predicate(0, nil); !ok || e != nil {
			t.Fatal(e)
		}
	}
	w.locals[0] = w.Pool.Tuple([]value.Word{value.True})
	if _, err := w.Predicate(0, nil); err == nil || err.(*source.Error).Location.Line != 17 {
		t.Fatal(err)
	}
}

func TestCallCache(t *testing.T) {
	c := &p.Program{Locals: 2, Code: []p.Instr{{Op: p.Local}, {Op: p.Save, A: 1, B: 0}, {Op: p.CachedCall, A: 1, B: 2, Value: 1}}, Locations: make([]source.Location, 3)}
	w := NewPlanned(&p.Plan{Program: c, Calls: map[int][]int{2: {0}}})
	// The site is shared. Distinct arguments must never alias.
	for _, v := range []value.Word{value.True, value.False, value.True, value.True} {
		w.locals[0] = v
		if x := w.get(2, nil); x != v {
			t.Fatal(v, x)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	w.Context = ctx
	if _, err := w.Predicate(2, nil); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func membership(n int) *p.Plan {
	c := &p.Program{Composite: true, Args: make([]int, n), Code: []p.Instr{
		{Op: p.Literal, Value: value.True}, {Op: p.Print, A: 0, Effect: true}, {Op: p.Set, B: n, Effect: true}, {Op: p.Contains, A: 0, B: 2}}, Locations: make([]source.Location, 4)}
	return &p.Plan{Program: c, DirectSets: true}
}

func TestDirectSets(t *testing.T) {
	for _, n := range []int{0, 1, 2, 8, 9, 32} {
		plan := membership(n)
		var want []value.Word
		if n > 1 {
			plan.Program.Args[n-1] = 1
			want = []value.Word{value.True}
		}
		for _, w := range []*Worker{New(plan.Program), NewPlanned(plan)} {
			var events []value.Word
			w.Print = func(v value.Word) error { events = append(events, v); return nil }
			ok, err := w.Predicate(3, nil)
			if err != nil || ok != (n > 0) || !slices.Equal(events, want) {
				t.Fatal(n, events, ok, err)
			}
		}
	}
}

func BenchmarkFunctionReuse(b *testing.B) {
	plan := functionPlan()
	w := NewPlanned(plan)
	b.ReportAllocs()
	for b.Loop() {
		ok, err := w.Predicate(4, state.View{value.True})
		if err != nil || !ok {
			b.Fatal(err)
		}
	}
}
func BenchmarkMembership(b *testing.B) {
	w := NewPlanned(membership(8))
	b.ReportAllocs()
	for b.Loop() {
		ok, err := w.Predicate(3, nil)
		if err != nil || !ok {
			b.Fatal(err)
		}
	}
}

func TestCacheLifetime(t *testing.T) {
	// Use the same scratch index for unrelated results between calls.
	c := &p.Program{Composite: true, Locals: 2, Args: []int{0},
		Code: []p.Instr{{Op: p.Local}, {Op: p.Set, B: 1}, {Op: p.CachedCall, A: 1, B: 2, Value: 1}}}
	w := NewPlanned(&p.Plan{Program: c, Calls: map[int][]int{2: {0}}})
	w.locals[0] = value.Int(5)
	x := w.get(2, nil)
	w.Pool.Reset(0)
	w.Pool.Set([]value.Word{value.Int(99)})
	if y := w.get(2, nil); y != x || !slices.Equal(w.Pool.Items(y), []value.Word{value.Int(5)}) {
		t.Fatal("borrowed handle escaped")
	}
	if w.cacheable(w.Pool.Set([]value.Word{x})) || w.cacheable(w.Pool.Tuple(make([]value.Word, 7))) {
		t.Fatal("unbounded promotion")
	}
	for k := range maxCalls + 3 {
		w.locals[0] = value.Int(k)
		y := w.get(2, nil)
		if w.Pool.Items(y)[0] != value.Int(k) {
			t.Fatal(k)
		}
		w.Pool.Reset(0)
	}
	if len(w.exec.calls) != maxCalls || w.Pool.Retained() != maxCalls {
		t.Fatal(len(w.exec.calls), w.Pool.Retained())
	}
}

func TestAvailable(t *testing.T) {
	c := &p.Program{Locals: 2, Fixed: 1, Code: []p.Instr{
		{Op: p.Literal, Value: value.True}, {Op: p.Save, B: 0}, {Op: p.Fixed}, {Op: p.Print}, {Op: p.Save, A: 1, B: 0, Value: 1}, {Op: p.Local, A: 1}, {Op: p.Literal, Effect: true},
	}}
	w := New(c)
	for _, id := range []int{2, 3, 4, 6} {
		if _, ok := w.available(id); ok {
			t.Fatal("speculative argument", id)
		}
	}
	if v, ok := w.available(1); !ok || v != value.True || w.saved[0] {
		t.Fatal("forced the binding")
	}
	w.locals[0], w.saved[0] = value.False, true
	if v, ok := w.available(1); !ok || v != value.False {
		t.Fatal("ignored cached value")
	}
	w.fixed[0], w.ready[0] = value.True, true
	if v, ok := w.available(2); !ok || v != value.True {
		t.Fatal("ignored fixed value")
	}
}

func TestFunctionFault(t *testing.T) {
	// Fail after the first construction, then separately cancel at a hit.
	plan := functionPlan()
	c := plan.Program
	c.Args = append(c.Args, 4, 5, 4)
	c.Code = append(c.Code, p.Instr{Op: p.Print, A: 0}, p.Instr{Op: p.And, A: 3, B: 6})
	for _, interrupt := range []bool{false, true} {
		w := NewPlanned(plan)
		ctx, cancel := context.WithCancel(t.Context())
		w.Context = ctx
		stop := errors.New("event")
		w.Print = func(value.Word) error {
			if w.exec.functions[1] == 0 {
				t.Fatal("missing cached function")
			}
			if interrupt {
				cancel()
				return nil
			}
			return stop
		}
		if interrupt {
			stop = context.Canceled
		}
		_, err := w.Predicate(6, state.View{value.True})
		cancel()
		if !errors.Is(err, stop) || w.exec.active || w.exec.functions[1] != 0 || w.Pool.Mark() != 0 {
			t.Fatal(err)
		}
	}
}

func TestGenerationAndPredicate(t *testing.T) {
	plan := functionPlan()
	c := plan.Program
	c.Code = append(c.Code, p.Instr{Op: p.Literal, Value: value.False})
	c.Flow = []p.Instr{{Op: p.Split, A: 3}, {Op: p.Bind, B: 0}, {Op: p.Guard, B: 5}, {Op: p.Bind, B: 3}, {Op: p.Emit}}
	w := NewPlanned(plan)
	for k := range 3 {
		emits := 0
		row := state.View{value.Int(k)}
		err := w.Next(t.Context(), row, func(_ state.ActionID, to state.View) error {
			emits++
			if w.exec.active {
				t.Fatal("generation used a predicate slot")
			}
			before := w.Pool.Mark()
			if ok, e := w.Predicate(4, row); !ok || e != nil {
				t.Fatal(e)
			}
			if w.exec.active || before != w.Pool.Mark() || w.Pool.Items(to[0])[1] != row[0] {
				t.Fatal("lost the generated value")
			}
			return nil
		})
		if err != nil || emits != 1 || w.Pool.Mark() != 0 {
			t.Fatal(err, emits)
		}
	}
}

func BenchmarkField(b *testing.B) {
	c := &p.Program{Composite: true, Locals: 1, Code: []p.Instr{{Op: p.Field, Value: value.Int(3)}}}
	w := NewPlanned(&p.Plan{Program: c, Fields: true})
	w.locals[0] = w.Pool.Tuple([]value.Word{value.False, value.False, value.True})
	b.ReportAllocs()
	for b.Loop() {
		if w.get(0, nil) != value.True {
			b.Fatal("lookup")
		}
	}
}

func BenchmarkCallCache(b *testing.B) {
	c := &p.Program{Locals: 2, Code: []p.Instr{{Op: p.Local}, {Op: p.Save, A: 1, B: 0}, {Op: p.CachedCall, A: 1, B: 2, Value: 1}}}
	w := NewPlanned(&p.Plan{Program: c, Calls: map[int][]int{2: {0}}})
	b.ReportAllocs()
	for b.Loop() {
		w.locals[0] ^= 4
		if w.get(2, nil) != w.locals[0] {
			b.Fatal("wrong argument")
		}
	}
}

func TestCacheBypass(t *testing.T) {
	scalar := NewPlanned(&p.Plan{Program: &p.Program{}})
	if scalar.exec != nil {
		t.Fatal("unnecessary scalar metadata")
	}
	c := &p.Program{Locals: 2, Composite: true, PostArgs: true, Code: []p.Instr{
		{Op: p.Local}, {Op: p.Save, A: 1, B: 0}, {Op: p.CachedCall, A: 1, B: 2, Value: 1},
	}}
	w := NewPlanned(&p.Plan{Program: c, Calls: map[int][]int{2: {0}}})
	w.locals[0] = value.True
	w.post = true
	if w.get(2, nil) != value.True || w.exec.recursive != nil {
		t.Fatal("post")
	}
	w.post = false
	w.depth = 1
	for _, args := range [][]int{nil, {0, 0}, {0}} {
		w.exec.plan.Calls[2] = args
		if len(args) == 1 {
			w.locals[0] = w.Pool.Tuple([]value.Word{value.True})
		}
		if w.get(2, nil) != w.locals[0] || w.exec.recursive != nil {
			t.Fatal("ineligible recursive lookup", args)
		}
	}
	w.locals[0] = value.True
	if w.get(2, nil) != value.True || w.exec.recursive == nil {
		t.Fatal("recursive")
	}
	w.depth = 0
	tuple := w.Pool.Tuple([]value.Word{value.True})
	w.locals[0] = tuple
	if w.get(2, nil) != tuple || len(w.exec.calls) != 0 {
		t.Fatal("unexpected cache entry")
	}
}

func BenchmarkForwardedArgument(b *testing.B) {
	// Two saved formals forward a Boolean parameter from a quantifier.
	code := &p.Program{Locals: 3, Code: []p.Instr{
		{Op: p.Local}, {Op: p.Save, A: 1}, {Op: p.Save, A: 2, B: 1},
		{Op: p.Scope, A: 2, B: 3, Value: 2}, {Op: p.Scope, A: 1, B: 2, Value: 3},
	}}
	for _, mode := range []string{"control", "planned"} {
		b.Run(mode, func(b *testing.B) {
			w := New(code)
			if mode == "planned" {
				view := *code
				view.Code = slices.Clone(code.Code)
				view.Code[2] = p.Instr{Op: p.Local}
				view.Code[4] = p.Instr{Op: p.Forward, A: 2}
				w = NewPlanned(&p.Plan{Program: &view})
			}
			w.locals[0] = value.True
			b.ReportAllocs()
			for b.Loop() {
				if w.get(4, nil) != value.True {
					b.Fatal("argument")
				}
			}
		})
	}
}

func TestRecursiveStorage(t *testing.T) {
	c := &p.Program{Composite: true, Locals: 2, Args: []int{0}, Locations: make([]source.Location, 3),
		Code: []p.Instr{{Op: p.Local}, {Op: p.Set, B: 1}, {Op: p.CachedCall, A: 1, B: 2, Value: 1}}}
	plan := &p.Plan{Program: c, Calls: map[int][]int{2: {0}}}
	w := NewPlanned(plan)
	w.depth = 1
	w.locals[0] = value.Int(5)
	x := w.get(2, nil)
	w.Pool.Reset(0)
	w.Pool.Set([]value.Word{value.Int(99)})
	if y := w.get(2, nil); y != x || !slices.Equal(w.Pool.Items(y), []value.Word{value.Int(5)}) {
		t.Fatal("borrowed result")
	}
	for _, size := range []int{12, 13} {
		c.Args = make([]int, size)
		for i := range c.Args {
			c.Args[i] = i + 3
		}
		c.Code = c.Code[:3]
		for i := range size {
			c.Code = append(c.Code, p.Instr{Op: p.Literal, Value: value.Int(i)})
		}
		c.Code[1].B = size
		w.locals[0] = value.Int(size)
		w.get(2, nil)
		if _, hit := w.exec.recursive.slot(3, w.locals[0]); hit != (size == 12) {
			t.Fatal(size, hit)
		}
	}
	w.locals[0] = value.Int(17)
	c.Code[1] = p.Instr{Op: p.Div, A: 0, B: 3}
	err := func() (err error) { defer catch(&err); w.get(2, nil); return }()
	if _, hit := w.exec.recursive.slot(3, w.locals[0]); hit || err == nil {
		t.Fatal("failed result retained", err)
	}
	w = NewPlanned(nestedPlan())
	w.depth = 1
	row := state.View{value.True}
	w.get(2, row)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	w.Context = ctx
	w.untilPoll = 0
	err = func() (err error) { defer catch(&err); w.get(2, row); return }()
	if !errors.Is(err, context.Canceled) {
		t.Fatal("warm lookup missed cancellation", err)
	}
}
