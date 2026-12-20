package eval

import (
	"context"
	"errors"
	"testing"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

func TestEdgeBatch(t *testing.T) {
	w := sourcePredicateWorker()
	b := NewEdgeBatch(w)
	from, to := state.View{value.True}, state.View{value.False}
	a := p.FairAction{Occurs: 2, Domain: &p.TemporalDomain{Slots: []int{0}}, Values: []value.Word{value.False}}
	other := a
	other.Values = []value.Word{value.True}
	b.Begin(from)
	for _, k := range []int{0, 63, 64, 255} {
		if ok, err := b.Check(k, a, to); err != nil || ok {
			t.Fatal(k, ok, err)
		}
	}
	if b.absent != [4]uint64{1<<63 | 1, 1, 0, 1 << 63} {
		t.Fatal(b.absent)
	}
	// Force a same-slot collision with a different scalar argument.
	for i := range w.exec.results {
		w.exec.results[i] = answer{slot: 1, x: value.False, result: false}
	}
	if ok, err := b.Check(1, other, to); err != nil || !ok || b.absent[0]&2 != 0 {
		t.Fatal("binding collision", ok, err)
	}
	// The first index outside the bitset must not alias bit zero.
	if ok, err := b.Check(256, other, to); err != nil || !ok {
		t.Fatal(ok, err)
	}
	// A cached false answer must still honor cancellation.
	ctx, cancel := context.WithCancel(t.Context())
	w.Context = ctx
	cancel()
	if _, err := b.Check(0, a, to); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	w.Context = t.Context()
	// A second worker on the same plan has independent tables and bindings.
	peer := NewEdgeBatch(NewPlanned(w.exec.plan))
	peer.Begin(to)
	if ok, err := peer.Check(0, a, from); err != nil || !ok {
		t.Fatal(ok, err)
	}
	peer.End()
	b.End()
	if b.from != nil || w.exec.source != nil {
		t.Fatal("source retained")
	}
	before := *w.exec.results
	b.Begin(from)
	b.End()
	if *w.exec.results != before {
		t.Fatal("empty batch cleared predicate cache")
	}
	from[0] = value.False
	b.Begin(from)
	defer b.End()
	if ok, err := b.Check(256, a, to); err != nil || !ok {
		t.Fatal("stale source", ok, err)
	}
	// An unrelated slot must survive later lookups in this batch.
	marker := answer{slot: 2}
	var slot int
	if w.exec.results[slot].slot != 0 {
		slot++
	}
	w.exec.results[slot] = marker
	if ok, err := b.Check(0, a, to); err != nil || !ok || w.exec.results[slot] != marker {
		t.Fatal("repeated clear", ok, err)
	}
}

func TestEdgeDestinations(t *testing.T) {
	// Each first destination yields false. The second must be inspected.
	direct := pairWorker()
	direct.code.Code[2] = p.Instr{Op: p.After}
	nested := probeWorker()
	nested.code.Code[7].B = int(p.After)
	for _, tc := range []struct {
		name                string
		w                   *Worker
		id                  int
		from, first, second state.View
	}{
		{"direct", direct, 2, state.View{0}, state.View{value.False}, state.View{value.True}},
		{"primed argument", pairWorker(), 4, state.View{0}, state.View{0}, state.View{4}},
		{"nested ENABLED", nested, 7, state.View{0, 0}, state.View{value.Int(3), 0}, state.View{0, 0}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := NewEdgeBatch(tc.w)
			b.Begin(tc.from)
			defer b.End()
			for j, dst := range []state.View{tc.first, tc.second} {
				ok, err := b.Check(0, p.FairAction{Occurs: tc.id}, dst)
				if err != nil || ok != (j == 1) || !b.read || b.absent[0] != 0 {
					t.Fatal(j, ok, err, b.read)
				}
			}
		})
	}
}

func TestEdgeFault(t *testing.T) {
	t.Run("first predicate", func(t *testing.T) {
		w := sourcePredicateWorker()
		w.code.Code[2] = p.Instr{Op: p.Probe, TestSlot: 1}
		batch := NewEdgeBatch(w)
		batch.Begin(state.View{value.True})
		defer batch.End()
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		w.Context = ctx
		action := p.FairAction{Occurs: 2}
		to := state.View{value.False}
		if _, err := batch.Check(256, action, to); !errors.Is(err, context.Canceled) || *w.exec.results != [256]answer{} {
			t.Fatal("cached failed evaluation", err)
		}
		w.Context = t.Context()
		if ok, err := batch.Check(256, action, to); err != nil || !ok {
			t.Fatal(ok, err)
		}
	})

	w := pairWorker()
	w.code.Code[2].B = 3
	w.code.Code[3] = p.Instr{Op: p.Probe, B: int(p.After)}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	w.Context = ctx
	b := NewEdgeBatch(w)
	b.Begin(state.View{value.True})
	defer b.End()
	if _, err := b.Check(0, p.FairAction{Occurs: 2}, state.View{value.False}); !errors.Is(err, context.Canceled) || w.post || w.after.Present() || b.absent[0] != 0 {
		t.Fatal("failed primed probe leaked state", err)
	}
	w.Context = t.Context()
	if ok, err := w.Predicate(0, b.from); err != nil || !ok {
		t.Fatal(ok, err)
	}
}

func BenchmarkEdgeBatch(b *testing.B) {
	for _, name := range []string{"setup", "first", "hit", "destination"} {
		b.Run(name, func(b *testing.B) {
			w := sourcePredicateWorker()
			batch := NewEdgeBatch(w)
			from, to := state.View{value.True}, state.View{value.False}
			action := p.FairAction{Occurs: 2}
			if name == "destination" {
				w.code.Code[1].Op = p.After
				w.code.Code[2].TestSlot = 0
				w.locals[0] = value.True
			} else {
				w.locals[0] = value.False
			}
			if name == "setup" {
				for b.Loop() {
					batch.Begin(from)
					batch.End()
				}
				return
			}
			if name == "first" {
				for b.Loop() {
					batch.Begin(from)
					if ok, err := batch.Check(256, action, to); err != nil || ok {
						b.Fatal(ok, err)
					}
					batch.End()
				}
				return
			}
			batch.Begin(from)
			defer batch.End()
			if ok, err := batch.Check(0, action, to); ok || err != nil {
				b.Fatal(err)
			}
			for b.Loop() {
				if ok, err := batch.Check(0, action, to); err != nil || ok {
					b.Fatal(err)
				}
			}
		})
	}
}
