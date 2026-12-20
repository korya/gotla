package eval

import (
	"context"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

// ReducesWitnesses reports whether search can omit duplicate lists.
func (w *Worker) ReducesWitnesses() bool {
	return w.exec != nil && len(w.exec.plan.Witnesses) > 0
}

// SearchSteps permits omitting repeated lists of indistinguishable
// transitions. Worker.Next itself always enumerates all witnesses.
type SearchSteps struct{ *Worker }

func (s SearchSteps) Next(ctx context.Context, from state.View, emit state.Emit) error {
	w := s.Worker
	if w.ReducesWitnesses() {
		w.reduce = true
		defer func() { w.reduce = false }()
	}
	return w.Next(ctx, from, emit)
}

// The outer local controls only the guards. The inner local controls
// only assignments. Evaluate every guard in order, but run the assignment
// tail immediately at the first successful witness, before later errors.
func (w *Worker) quantifiedAction(b p.Bound, pc, bind int, action state.ActionID, from state.View, emit state.Emit) error {
	items := w.items(b.Domain, w.get(b.Domain, from), value.Set)
	reset := w.code.Flow[pc]
	if reset.Op == p.Reset {
		pc++
	}
	undo := len(w.undo)
	emitted := false
sources:
	for _, source := range items {
		w.checkNow()
		w.locals[b.Slots[0]] = source
		if reset.Op == p.Reset {
			w.resetArguments(reset)
		}
		for k := pc; k < bind; k++ {
			w.checkNow()
			if !w.yes(w.code.Flow[k].B, from) {
				continue sources
			}
		}
		if emitted {
			continue
		}
		for _, target := range items {
			w.locals[b.Slots[1]] = target
			if reset.Op == p.Reset {
				w.checkNow()
				w.resetArguments(reset)
			}
			if err := w.walk(bind, action, from, emit); err != nil {
				return err
			}
			w.rollback(undo)
		}
		emitted = true
	}
	return nil
}
