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
func (w *Worker) Enabled(a p.FairAction, from state.View) (bool, error) {
	return w.enabled(a, from, false)
}

func (w *Worker) enabled(a p.FairAction, from state.View, permutation bool) (ok bool, err error) {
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
	if w.fair == nil {
		w.fair = &changeProbe{worker: w}
		w.fair.emit = w.fair.check
	}
	if a.Projection != nil {
		if w.Pool != nil {
			defer w.Pool.Reset(w.Pool.Mark())
		}
		frame := &w.fair.frame
		frame.prepare(len(a.Projection))
		defer frame.release()
		if permutation {
			// PrepareLabels proved a bijection. Copying the whole tuple
			// is not a dependency of the action. Record only probe reads.
			saved := w.reads
			for j, id := range a.Projection {
				frame.from[j] = w.current(from, w.code.Code[id].A)
			}
			defer w.restoreReads(saved, a.Projection)
			w.reads = 0
		} else {
			for j, id := range a.Projection {
				frame.from[j] = w.get(id, from)
			}
		}
		from = frame.from
		if w.boundShapes != nil {
			old := w.boundShapes
			w.boundShapes = make([]*p.Shape, len(frame.row))
			defer func() { w.boundShapes = old }()
		}
		oldRow, oldSet := w.row, w.set
		defer func() { w.row, w.set = oldRow, oldSet }()
		w.row, w.set = frame.row, frame.set
	}
	w.fair.projection = a.Projection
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
	frame      projectedFrame
	worker     *Worker
	emit       state.Emit
	from       state.View
	projection []int
	changed    []int
	occurs     int
}

func (probe *changeProbe) check(_ state.ActionID, row state.View) error {
	for _, slot := range probe.changed {
		if !probe.worker.set[slot] {
			return probe.worker.unknown(probe.occurs)
		}
		w := probe.worker
		old := w.current(probe.from, slot)
		if w.boundShapes != nil && w.crosses(old, row[slot], 0) {
			var shape *p.Shape
			if probe.projection != nil {
				shape = w.origin(probe.projection[slot])
			} else {
				shape = w.code.Comparisons.State[slot]
			}
			if !w.directional(probe.occurs, old, row[slot], shape, w.boundShapes[slot], 0) {
				return changing
			}
			continue
		}
		if !w.equal(old, row[slot]) {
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
		if w.boundShapes != nil {
			child.boundShapes = make([]*p.Shape, n)
		}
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

// Projected rows and tentative assignments have the instance's width.
// Keep capacity across probes but never retain borrowed scratch words.
type projectedFrame struct {
	from, row state.View
	set       []bool
}

func (f *projectedFrame) prepare(n int) {
	if cap(f.from) < n {
		f.from = make(state.View, n)
		f.row = make(state.View, n)
		f.set = make([]bool, n)
	} else {
		f.from, f.row, f.set = f.from[:n], f.row[:n], f.set[:n]
	}
}
func (f *projectedFrame) release() {
	clear(f.from)
	clear(f.row)
	clear(f.set)
}
