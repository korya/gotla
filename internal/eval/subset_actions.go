package eval

import (
	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

// Run the empty set and each singleton in order. A continuation can stop
// before a later singleton demands a failing operand of a lazy union.
func (w *Worker) guardedSubsets(b p.Bound, pc int, action state.ActionID, from state.View, emit state.Emit) error {
	base := w.items(b.Domain, w.get(w.code.Code[b.Domain].A, from), value.Set)
	slot, guard := b.Slots[0], w.code.Flow[pc].B
	undo := len(w.undo)
	var buf [maxPowerBase]value.Word
	allowed := buf[:0]
	for v := range w.subsets(b.Domain, base, 0, 1) {
		w.locals[slot] = v
		if !w.yes(guard, from) {
			continue
		}
		allowed = append(allowed, w.Pool.Items(v)...)
		if err := w.walk(pc+1, action, from, emit); err != nil {
			return err
		}
		w.rollback(undo)
	}
	// Each remaining choice passes precisely when every singleton passed.
	for v := range w.subsets(b.Domain, allowed, 2, len(allowed)) {
		w.locals[slot] = v
		if err := w.walk(pc+1, action, from, emit); err != nil {
			return err
		}
		w.rollback(undo)
	}
	return nil
}
