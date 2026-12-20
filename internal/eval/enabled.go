package eval

import (
	"errors"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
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
	if a.Disabled != nil {
		disabled, err := w.Predicate(*a.Disabled, from)
		return !disabled, err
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
	if w.fair == nil {
		w.fair = &changeProbe{worker: w}
		w.fair.emit = w.fair.check
	}
	w.fair.from, w.fair.changed, w.fair.occurs = from, a.Changed, a.Occurs
	w.enabling = true
	defer func() {
		w.enabling = false
		w.fair.from, w.fair.changed = nil, nil
	}()
	err = w.run(w.Context, a.Entry, state.Initial, from, w.fair.emit)
	if err == changing {
		return true, nil
	}
	return false, err
}

// Enabled runs once per vertex and fairness action. Reuse the callback
// across those calls, releasing all borrowed rows on every exit path.
type changeProbe struct {
	worker  *Worker
	emit    state.Emit
	from    state.View
	changed []int
	occurs  int
}

func (p *changeProbe) check(_ state.ActionID, row state.View) error {
	for _, slot := range p.changed {
		if !p.worker.set[slot] {
			return p.worker.unknown(p.occurs)
		}
		if !p.worker.equal(p.worker.current(p.from, slot), row[slot]) {
			return changing
		}
	}
	return nil
}

func (w *Worker) unknown(id int) error {
	if w.probing {
		return &source.Error{Kind: "unsupported", Message: "unsupported:ENABLED assignment", Location: w.code.Locations[id]}
	}
	return &source.Error{Kind: "unsupported", Message: "unsupported:fairness assignment", Location: w.code.Locations[id]}
}

// Unlike fairness, plain ENABLED accepts a stuttering or partial witness.
// The enclosing expression owns the pool and any lazily evaluated actuals.
// Only the tentative assignments, backtracking stack and primed argument
// cache belong to the nested search.
func (w *Worker) enabledPredicate(id int, i p.Instr, from state.View) bool {
	if w.post || p.Op(i.B) == p.After || p.Op(i.B) == p.Candidate {
		if w.after.Present() {
			// A probe on the successor can depend on any destination slot.
			w.reads = allReads
			from = w.after.Read()
		} else if len(w.undo) == len(w.row) {
			from = w.row
		} else {
			w.unsupported(id, "ENABLED source state")
		}
	}
	if w.probe == nil || len(w.probe.row) != len(from) {
		n := len(from)
		child := &Worker{code: w.code, probing: true, enabling: true, row: make(state.View, n), set: make([]bool, n), undo: make([]int, 0, n)}
		if w.code.PostArgs {
			child.postSaved = make([]int, w.code.Locals)
			child.postValues = make([]value.Word, w.code.Locals)
		}
		w.probe = child
	}
	q := w.probe
	q.Context, q.Pool, q.exec = w.Context, w.Pool, w.exec
	q.Print, q.PrintPair = w.Print, w.PrintPair
	q.bindings = w.bindings
	clear(q.postSaved)
	q.choices = q.choices[:0]
	defer q.rollback(0)
	q.reads = 0
	err := q.walk(i.A, state.Initial, from, witness)
	w.reads |= q.reads
	if err == found {
		return true
	}
	if err != nil {
		panic(fault{err})
	}
	return false
}

var found = errors.New("enabled witness")

func witness(state.ActionID, state.View) error { return found }
