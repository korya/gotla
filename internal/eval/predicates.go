package eval

import (
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

// Per-instruction direct-mapped cache over the current source and up to
// two free scalar arguments. Keep only booleans through scratch resets.
type answer struct {
	slot   uint16
	x, y   value.Word
	result bool
}

func (w *Worker) projected(id int, from state.View, slot uint16) (bool, error) {
	e := w.exec
	if !w.after.Present() || w.post || (w.bindings != nil && w.depth != 0) || len(from) == 0 || e.source != &from[0] {
		return w.predicateTest(id, from, false)
	}
	data := e.plan.Tests[slot-1]
	var x, y value.Word
	if data[0] >= 0 {
		x = w.locals[data[0]]
		if value.KindOf(x) >= value.Set {
			return w.predicateTest(id, from, false)
		}
	}
	if data[1] >= 0 {
		y = w.locals[data[1]]
		if value.KindOf(y) >= value.Set {
			return w.predicateTest(id, from, false)
		}
	}
	// Only eligible lookups need a clean table. Reset before evaluating
	// the predicate, which can itself perform another lookup.
	if e.pendingClear {
		clear(e.results[:])
		e.pendingClear = false
	}
	key := uint8((uint64(x)*0x9e3779b97f4a7c15+uint64(y)*0x517cc1b727220a95)>>56 + uint64(slot))
	saved := &e.results[key]
	if saved.slot == slot && saved.x == x && saved.y == y {
		w.poll()
		// This table does not record which source slots were read.
		w.reads |= sourceReads
		return saved.result, nil
	}
	ok, err := w.predicateTest(id, from, false)
	if err == nil {
		*saved = answer{slot, x, y, ok}
	}
	return ok, err
}

// Both successor generation and temporal labeling reuse source buffers.
// The pointer alone cannot distinguish two successive expansions.
func (w *Worker) beginSource(from state.View) bool {
	e := w.exec
	if e == nil || e.results == nil || len(from) == 0 {
		return false
	}
	e.pendingClear = true
	e.source = &from[0]
	return true
}

func (w *Worker) endSource() { w.exec.source = nil }
