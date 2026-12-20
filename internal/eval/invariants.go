package eval

import (
	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

// InvariantClauses returns a read-only plan for successor checks.
func (w *Worker) InvariantClauses() []p.InvariantClause {
	if w.exec == nil {
		return nil
	}
	return w.exec.plan.InvariantClauses
}

// ChangedPairs rechecks only key pairs affected by a changed application.
// The parent satisfied every pair. The planner proved that the domain
// is fixed and all state reads use one of the two keys. Preserve the
// original Cartesian order for short-circuiting and diagnostics.
func (w *Worker) ChangedPairs(clause p.InvariantClause, old, row state.View) (ok bool, err error) {
	id, maps := clause.Expr, clause.Indexed
	defer catch(&err)
	w.untilPoll = 0
	w.poll()
	defer w.Pool.Reset(w.Pool.Mark())
	if w.exec != nil && len(w.exec.functions) > 0 {
		w.exec.active = true
		defer w.exec.endPredicate()
	}
	i := w.code.Code[id]
	b := w.code.Bounds[w.code.Args[i.A]]
	body := w.code.Args[i.B-1]
	keys := w.items(b.Domain, w.get(b.Domain, row), value.Set)
	if len(keys) > 64 {
		return w.test(id, row)
	}
	// Compare keys by identity. Falling back for equivalent temporary
	// keys is safe and avoids constructing a lookup table.
	var changed [2]uint64
	for k, v := range old {
		if (maps[0]|maps[1])&(1<<k) == 0 || v == row[k] {
			continue
		}
		if value.KindOf(v) != value.Mapping || value.KindOf(row[k]) != value.Mapping {
			return w.test(id, row)
		}
		a, z := w.Pool.Items(v), w.Pool.Items(row[k])
		if len(a) != 2*len(keys) || len(z) != len(a) {
			return w.test(id, row)
		}
		var mask uint64
		for j, x := range keys {
			w.poll()
			if a[j*2] != x || z[j*2] != x {
				return w.test(id, row)
			}
			if !w.equal(a[j*2+1], z[j*2+1]) {
				mask |= 1 << j
			}
		}
		for t, s := range maps {
			if s&(1<<k) != 0 {
				changed[t] |= mask
			}
		}
	}
	for j, x := range keys {
		w.locals[b.Slots[0]] = x
		w.poll()
		for k, y := range keys {
			if changed[0]&(1<<j) == 0 && changed[1]&(1<<k) == 0 {
				continue
			}
			w.locals[b.Slots[1]] = y
			w.poll()
			mark := w.markBody()
			ok = w.yes(body, row)
			w.recycle(mark, b.Slots[0])
			if !ok {
				return false, nil
			}
		}
	}
	return true, nil
}

const invariantBuckets = 2048

// SuccessorPredicate is only installed for safety checks on a successor.
// Initial checks, action pairs and temporal predicates use Predicate directly.
func (w *Worker) SuccessorPredicate(id int, from state.View) (bool, error) {
	if w.exec == nil || w.Pool == nil || w.after.Present() || w.post || from == nil {
		return w.Predicate(id, from)
	}
	q, ok := w.exec.plan.InvariantInputs[id]
	if !ok {
		return w.Predicate(id, from)
	}
	key, h, ok := w.projectionKey(id, q, from)
	if !ok {
		return w.Predicate(id, from)
	}
	c := &w.exec.reuse
	if c.passed == nil {
		c.passed = make([]projectionKey, invariantBuckets)
	}
	slot := &c.passed[h%invariantBuckets]
	if *slot == key {
		if err := w.Context.Err(); err != nil {
			return false, err
		}
		return true, nil
	}
	passed, err := w.Predicate(id, from)
	if passed && err == nil {
		*slot = key
	}
	return passed, err
}
