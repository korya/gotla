package eval

import (
	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/state"
)

// Each component has private candidate slots and backtracking state. A
// subsequent component or an enclosing continuation can run while the
// first is still enumerating alternatives. Flow entries are unique per site.
func (w *Worker) stage(pc, outer int, action state.ActionID, from state.View, emit state.Emit) error {
	q := w.stages[pc]
	if q == nil {
		if w.stages == nil {
			w.stages = map[int]*Worker{}
		}
		q = New(w.code)
		w.stages[pc] = q
		q.Pool, q.exec = w.Pool, w.exec
		if w.code.Fixed > 0 {
			q.fixed, q.ready, q.partial = w.fixed, w.ready, w.partial
		}
	}
	q.Context, q.Print, q.PrintPair = w.Context, w.Print, w.PrintPair
	q.choices = q.choices[:0]
	if outer > 0 {
		// Preserve enclosing quantifier bindings. Lazy arguments must
		// evaluate against this component's input state.
		copy(q.locals[:outer], w.locals[:outer])
		clear(q.saved[:outer])
	}
	clear(q.postSaved)
	defer q.rollback(0)
	return q.walk(pc, action, from, emit)
}

func (w *Worker) compose(left int, i p.Instr, action state.ActionID, from state.View, emit state.Emit) error {
	outer := int(i.Value)
	return w.stage(left, outer, action, from, func(_ state.ActionID, mid state.View) error {
		return w.stage(i.A, outer, action, mid, func(_ state.ActionID, final state.View) error {
			// Conjuncts before the composition may already constrain the
			// final row. Later conjuncts still see the original source.
			defer w.rollback(len(w.undo))
			for slot, x := range final {
				if w.set[slot] {
					if !compatible(w.row[slot], x) {
						return &source.Error{Kind: "evaluation", Message: "incompatible assignment", Location: w.code.Steps[action].At}
					}
					if !w.equal(w.row[slot], x) {
						return nil
					}
					continue
				}
				w.undo = append(w.undo, slot)
				w.row[slot], w.set[slot] = x, true
				if w.boundShapes != nil {
					w.boundShapes[slot] = w.stages[i.A].boundShapes[slot]
				}
			}
			return w.walk(i.B, action, from, emit)
		})
	})
}
