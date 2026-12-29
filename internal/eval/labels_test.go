package eval

import (
	"context"
	"errors"
	"testing"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

func TestLabelInputs(t *testing.T) {
	c := new(labelCache)
	row := state.View{value.True, value.False, value.Int(1)}
	c.remember(0, row, 3, true)
	row[2] = value.Int(2)
	if ok, hit := c.lookup(0, row); !ok || !hit {
		t.Fatal("lost independent result")
	}
	row[1] = value.True
	if _, hit := c.lookup(0, row); hit {
		t.Fatal("ignored second key")
	}
	// A forced collision must compare both words and the mask/column.
	bucket, key := c.entry(0, 3, row)
	*bucket = key
	bucket.inputs[1] = value.False
	if _, hit := c.lookup(0, row); hit {
		t.Fatal("accepted colliding value")
	}
	*bucket = key
	bucket.tag++
	if _, hit := c.lookup(0, row); hit {
		t.Fatal("accepted colliding tag")
	}
	var pool value.Pool
	row[0] = pool.Set([]value.Word{value.True})
	for _, mask := range []uint8{0, 1, 7, 16, allReads} {
		c.remember(1, row, mask, false)
		if c.masks[1] != 0 {
			t.Fatal("retained ineligible input", mask)
		}
	}
}

func labelsFixture() (*EdgeBatch, *p.Temporal) {
	// Source test x /\ y. The same test serves as an explicit disabledness
	// condition, inverting its answer. Two edge checks depend on x and x'.
	w := New(&p.Program{
		Variables: []string{"x", "y", "z"},
		Code:      []p.Instr{{Op: p.Current}, {Op: p.Current, A: 1}, {Op: p.And, A: 0, B: 2}, {Op: p.After}, {Op: p.Equal, A: 0, B: 3}},
		Args:      []int{0, 1}, Locations: make([]source.Location, 5),
	})
	disabled := 2
	return NewEdgeBatch(w), &p.Temporal{Predicates: []p.StatePredicate{{Expr: 2}}, Actions: []p.FairAction{
		{Disabled: &disabled, Occurs: 2}, {Disabled: &disabled, Occurs: 4},
	}}
}

func TestLabelReuse(t *testing.T) {
	t.Run("all columns", func(t *testing.T) {
		b, m := labelsFixture()
		m.Actions = make([]p.FairAction, 256)
		for k := range m.Actions {
			m.Actions[k].Occurs = 2
		}
		for _, k := range []int{63, 64, 255} {
			m.Actions[k].Occurs = 4
		}
		if !b.PrepareLabels(m, 256) {
			t.Fatal("expected all columns")
		}
		b.Begin(state.View{value.False, 0, 0})
		defer b.End()
		for _, x := range []value.Word{value.True, value.False} {
			var taken [256]bool
			if err := b.LabelEdge(state.View{x, 0, 0}, taken[:]); err != nil {
				t.Fatal(err)
			}
			for k, result := range taken {
				if result != (x == value.False && m.Actions[k].Occurs == 4) {
					t.Fatal(k, x, result)
				}
			}
		}
	})
	t.Run("projected predicate hit hides source inputs", func(t *testing.T) {
		w := sourcePredicateWorker()
		w.code.Variables = []string{"x", "y"}
		b := NewEdgeBatch(w)
		m := &p.Temporal{Actions: []p.FairAction{{Occurs: 2}, {Occurs: 2}}}
		if !b.PrepareLabels(m, 256) {
			t.Fatal("expected label reuse")
		}
		w.locals[0] = value.True
		b.Begin(state.View{value.True, value.False})
		defer b.End()
		var taken [2]bool
		if err := b.LabelEdge(state.View{value.False, value.False}, taken[:]); err != nil || !taken[0] || !taken[1] {
			t.Fatal(err, taken)
		}
		if b.labels.masks[occurrenceBase] != 1 || b.labels.masks[occurrenceBase+1] != 0 {
			t.Fatal("nested cache hit needs conservative dependencies")
		}
	})

	b, plan := labelsFixture()
	if !b.PrepareLabels(plan, 256) {
		t.Fatal("expected label reuse")
	}
	var truth [1]bool
	var enabled, taken [2]bool
	row := state.View{value.False, value.Int(0), 0}
	dst := state.View{value.True, 0, 0}
	for i := range 2 {
		row[2] = value.Int(i)
		if err := b.LabelState(row, truth[:], enabled[:]); err != nil || truth[0] || !enabled[0] || !enabled[1] {
			t.Fatal(err, truth, enabled)
		}
		b.Begin(row)
		if err := b.LabelEdge(dst, taken[:]); err != nil || taken != [2]bool{} || b.absent[0] != 1 {
			t.Fatal(err, taken, b.absent)
		}
		dst[1] = value.Int(i + 1)
		if err := b.LabelEdge(dst, taken[:]); err != nil || taken != [2]bool{} {
			t.Fatal(err, taken)
		}
		b.End()
	}
	for _, column := range []int{0, enabledBase, enabledBase + 1, occurrenceBase} {
		if b.labels.masks[column] != 1 {
			t.Fatal("expected only x", column)
		}
	}
	// Same buffer and destination, different branch. The next read fails
	// and must not overwrite the earlier successful answer.
	row[0] = value.True
	if err := b.LabelState(row, truth[:], enabled[:]); err == nil || b.labels.masks[0] != 1 {
		t.Fatal("expected error", err)
	}
	row[1] = value.True
	if err := b.LabelState(row, truth[:], enabled[:]); err != nil || !truth[0] || enabled[0] || enabled[1] || b.labels.masks[0] != 3 {
		t.Fatal(err, truth, enabled)
	}
	b.Begin(row)
	defer b.End()
	if err := b.LabelEdge(dst, taken[:]); err != nil || taken != [2]bool{true, true} {
		t.Fatal(err, taken)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	b.worker.Context = ctx
	if !errors.Is(b.LabelState(row, truth[:], enabled[:]), context.Canceled) {
		t.Fatal("cached state ignored cancellation")
	}
	if !errors.Is(b.LabelEdge(dst, taken[:]), context.Canceled) {
		t.Fatal("cached edge ignored cancellation")
	}
}

func TestLabelProbe(t *testing.T) {
	w := probeWorker()
	b := NewEdgeBatch(w)
	plan := &p.Temporal{Predicates: []p.StatePredicate{{Expr: 7}}, Actions: make([]p.FairAction, 2)}
	if !b.PrepareLabels(plan, 256) {
		t.Fatal("expected label reuse")
	}
	var truth [1]bool
	for _, x := range []int{1, 3, 1} {
		if err := b.LabelState(state.View{value.Int(x), 0}, truth[:], nil); err != nil || truth[0] != (x < 3) || b.labels.masks[0] != 1 {
			t.Fatal(x, err, truth)
		}
	}
	// A nested probe on the destination must conservatively disable both
	// kinds of reuse even if the inner expression tests just one variable.
	w.code.Code[7].B = int(p.After)
	plan.Actions[0].Occurs = 7
	b.Begin(state.View{0, 0})
	defer b.End()
	var taken [1]bool
	if err := b.LabelEdge(state.View{value.Int(3), 0}, taken[:]); err != nil || taken[0] || b.labels.rejected[0].generation != 0 || b.absent[0] != 0 {
		t.Fatal(err, taken)
	}
}

func TestLabelEligibility(t *testing.T) {
	for _, modify := range []func(*p.Program, *p.Temporal){
		func(c *p.Program, _ *p.Temporal) { c.Effects = true },
		func(c *p.Program, _ *p.Temporal) { c.View = []int{1} },
		func(c *p.Program, _ *p.Temporal) { c.Symmetry = []int{1} },
		func(c *p.Program, _ *p.Temporal) { c.Variables = make([]string, 5) },
		func(c *p.Program, _ *p.Temporal) { c.Flow = []p.Instr{{Op: p.Compose}} },
		func(c *p.Program, _ *p.Temporal) { c.Code[0].Op = p.RandomElement },
		func(_ *p.Program, m *p.Temporal) { m.Actions[0].FullNext = true },
		func(_ *p.Program, m *p.Temporal) { m.Actions[1].OccurrenceOnly = true },
		func(_ *p.Program, m *p.Temporal) { m.Actions[0].Projection = []int{1} },
		func(_ *p.Program, m *p.Temporal) { m.Actions = make([]p.FairAction, 257) },
	} {
		b, m := labelsFixture()
		if b.PrepareLabels(m, 1) || !b.PrepareLabels(m, 256) {
			t.Fatal("unexpected size cutoff")
		}
		modify(b.worker.code, m)
		if b.PrepareLabels(m, 256) || b.labels != nil {
			t.Fatal("expected ordinary evaluation")
		}
	}
}

func BenchmarkLabelReuse(b *testing.B) {
	batch, m := labelsFixture()
	batch.PrepareLabels(m, 256)
	row, dst := state.View{value.False, value.True, 0}, state.View{value.True, 0, 0}
	var truth [1]bool
	var enabled, taken [2]bool
	b.ReportAllocs()
	for b.Loop() {
		row[2] += 4
		if err := batch.LabelState(row, truth[:], enabled[:]); err != nil {
			b.Fatal(err)
		}
		batch.Begin(row)
		for range 4 {
			clear(taken[:])
			if err := batch.LabelEdge(dst, taken[:]); err != nil {
				b.Fatal(err)
			}
		}
		batch.End()
	}
}

// Both a direct local lookup and a cached invariant can satisfy a temporal
// predicate without visiting the normal Current instruction. The label must
// still depend on the mapping, including after a memo hit.
func TestLabelOptimizedReads(t *testing.T) {
	for _, memo := range []bool{false, true} {
		plan := invariantPlan()
		c := plan.Program
		c.Locals = 1
		c.Variables = append(c.Variables, "other")
		if !memo {
			c.Code[1] = p.Instr{Op: p.Local}
			c.Code[2].Path = p.CurrentLocal
			plan.InvariantMemo = nil
		}
		w := NewPlanned(plan)
		w.locals[0] = value.Int(1)
		b := NewEdgeBatch(w)
		m := &p.Temporal{Predicates: []p.StatePredicate{{Expr: 3}}, Actions: make([]p.FairAction, 2)}
		if !b.PrepareLabels(m, 256) {
			t.Fatal("expected label reuse")
		}
		row := state.View{0, w.Pool.Keep(w.Pool.Tuple([]value.Word{value.True})), 0}
		if ok, err := w.Predicate(3, row); err != nil || !ok {
			t.Fatal(ok, err)
		}
		var truth [1]bool
		if err := b.LabelState(row, truth[:], nil); err != nil || !truth[0] || b.labels.masks[0] != 2 {
			t.Fatal("missing mapping read", memo, truth, err, b.labels.masks[0])
		}
		row[1] = w.Pool.Keep(w.Pool.Tuple([]value.Word{value.False}))
		if err := b.LabelState(row, truth[:], nil); err != nil || truth[0] {
			t.Fatal("stale label", memo, truth, err)
		}
	}
}

func TestRecursiveLabelReads(t *testing.T) {
	t.Run("primary", func(t *testing.T) { testRecursiveLabelReads(t, false) })
	t.Run("overflow", func(t *testing.T) { testRecursiveLabelReads(t, true) })
}

func testRecursiveLabelReads(t *testing.T, overflow bool) {
	plan := nestedPlan()
	plan.Program.Variables = []string{"x", "y"}
	w := NewPlanned(plan)
	w.depth = 2
	if overflow {
		w.exec.recursive = new(memoTable)
		for _, arg := range []value.Word{value.True, value.False} {
			slot, _ := w.exec.recursive.slot(3, arg)
			*slot = memoEntry{def: 99}
		}
	}
	row := state.View{value.True, value.True}
	w.get(2, row)
	clear(w.saved)
	w.reads = 0
	if w.get(2, row) != value.True || w.saved[0] || w.reads != 1 {
		t.Fatal("warm lookup lost source dependency")
	}
	disabled := 2
	action := p.FairAction{Disabled: &disabled, Occurs: 2}
	b := NewEdgeBatch(w)
	if !b.PrepareLabels(&p.Temporal{Predicates: []p.StatePredicate{{Expr: 2}}, Actions: []p.FairAction{action, action}}, 256) {
		t.Fatal("expected label reuse")
	}
	var truth [1]bool
	var enabled [2]bool
	for _, x := range []value.Word{value.True, value.False, value.True} {
		row[0] = x
		if err := b.LabelState(row, truth[:], enabled[:]); err != nil || truth[0] != (x == value.True) || enabled[0] == truth[0] || enabled[1] == truth[0] {
			t.Fatal(x, truth, enabled, err)
		}
		if b.labels.masks[0] != 1 || b.labels.masks[enabledBase] != 1 {
			t.Fatal("lost source dependency")
		}
	}
}
