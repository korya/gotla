package eval

import (
	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

// Follow only unforced aliases. A complete set may already have been
// demanded by another expression, in which case use the normal lookup.
func (w *Worker) finiteFilter(id int) (p.FiniteFilter, bool) {
	for i := w.code.Code[id]; i.Op == p.Fixed; i = w.code.Code[id] {
		if i.Effect || w.ready[i.B] {
			return p.FiniteFilter{}, false
		}
		id = i.A
	}
	f, ok := w.code.FiniteFilters[id]
	return f, ok
}

// The direct initializer has no other continuation that could retain a
// borrowed row or consume a different branch after the callback.
func (w *Worker) initialRecords(group, pc int, emit state.Emit) (bool, error) {
	c := w.code
	if pc != c.Init+1 || pc+2 != c.Next || len(w.choices) != 0 || len(w.undo) != 0 || w.depth != 0 || w.post || w.probing || w.enabling {
		return false, nil
	}
	b, bind := c.Bounds[group], c.Flow[pc]
	if b.Tuple || len(b.Slots) != 1 || bind.Op != p.Bind || w.set[bind.A] || c.Flow[pc+1].Op != p.Emit {
		return false, nil
	}
	slot := b.Slots[0]
	rhs := c.Code[bind.B]
	if rhs.Op != p.Local || rhs.A != slot {
		return false, nil
	}
	f, ok := w.finiteFilter(b.Domain)
	if !ok || c.Code[f.Space].Op != p.RecordSpace {
		return false, nil
	}
	return true, w.records(f, slot, func() error { return w.walk(pc, state.Initial, nil, emit) })
}

func (w *Worker) records(f p.FiniteFilter, slot int, visit func() error) error {
	w.checkNow()
	a, b := f.Ranges[0], f.Ranges[1]
	lo, hi := f.Sum.Lo, f.Sum.Hi
	if a.Lo > a.Hi || b.Lo > b.Hi || lo > hi {
		return nil
	}
	// Intersect both axes. Even a trillion empty rows should cost one test.
	for x, end := max(a.Lo, lo-b.Hi), min(a.Hi, hi-b.Lo); x <= end; x++ {
		w.poll()
		for y, last := max(b.Lo, lo-x), min(b.Hi, hi-x); y <= last; y++ {
			w.poll()
			if err := w.record(f, slot, x, y, visit); err != nil {
				return err
			}
		}
	}
	return nil
}

func (w *Worker) record(f p.FiniteFilter, slot int, x, y int64, visit func() error) error {
	mark := w.markBody()
	before, old, undo := w.locals[f.Slot], w.locals[slot], len(w.undo)
	defer func() {
		w.rollback(undo)
		w.locals[f.Slot], w.locals[slot] = before, old
		w.releaseBody(mark, f.Slot)
	}()
	v, a := w.Pool.Alloc(value.Mapping, 4)
	a[0], a[2] = f.Keys[0], f.Keys[1]
	a[1], _ = value.Integer(x)
	a[3], _ = value.Integer(y)
	w.locals[f.Slot] = v
	if !w.yes(f.Body, nil) {
		return nil
	}
	w.locals[slot] = v
	return visit()
}

// A closed total predicate cannot fail or print on another member. Test
// the candidate against the underlying space before binding the local.
func (w *Worker) filteredMember(x value.Word, id int, from state.View) (bool, bool) {
	f, ok := w.finiteFilter(id)
	if !ok || f.Ordered {
		return false, false
	}
	w.poll()
	if value.KindOf(x) != value.Mapping {
		return false, true
	}
	if w.code.Code[f.Space].Op == p.FunctionSpace {
		if !w.functionMember(x, f.Space, f.Ranges[0].ID, f.Ranges[1].ID, from) {
			return false, true
		}
	} else {
		if len(w.Pool.Items(x)) != 4 {
			return false, true
		}
		for j, key := range f.Keys {
			v, found := w.Pool.Lookup(x, key)
			if !found || !w.member(v, f.Ranges[j].ID, from) {
				return false, true
			}
		}
	}
	old := w.locals[f.Slot]
	defer func() { w.locals[f.Slot] = old }()
	w.locals[f.Slot] = x
	return w.yes(f.Body, from), true
}
