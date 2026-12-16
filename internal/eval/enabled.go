package eval

import (
	"errors"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/state"
)

var changing = errors.New("changing assignment")

// Enabled runs outside successor enumeration. The assignment frame can
// have a different width from the concrete state for an INSTANCE.
func (w *Worker) Enabled(a p.FairAction, from state.View) (ok bool, err error) {
	if err = w.Context.Err(); err != nil {
		return false, err
	}
	defer catch(&err)
	if a.Domain != nil {
		w.bindTemporal(a.Domain, a.Values)
		defer w.unbindTemporal(a.Domain)
	}
	if a.Projection != nil {
		if w.Pool != nil {
			defer w.Pool.Reset(w.Pool.Mark())
		}
		row := make(state.View, len(a.Projection))
		for j, id := range a.Projection {
			row[j] = w.get(id, from)
		}
		from = row
		oldRow, oldSet := w.row, w.set
		defer func() { w.row, w.set = oldRow, oldSet }()
		w.row, w.set = make(state.View, len(row)), make([]bool, len(row))
	}
	w.enabling = true
	defer func() { w.enabling = false }()
	err = w.run(w.Context, a.Entry, state.Initial, from, func(_ state.ActionID, row state.View) error {
		for _, slot := range a.Changed {
			if !w.set[slot] {
				return w.unknown(a.Occurs)
			}
			if !w.equal(from[slot], row[slot]) {
				return changing
			}
		}
		return nil
	})
	if err == changing {
		return true, nil
	}
	return false, err
}

func (w *Worker) unknown(id int) error {
	return &source.Error{Kind: "unsupported", Message: "unsupported:fairness assignment", Location: w.code.Locations[id]}
}
