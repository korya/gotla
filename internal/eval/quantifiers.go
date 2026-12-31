package eval

import (
	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

// Check the shape before evaluating any domain. The general iterator handles
// tuple patterns, shared domains and lazy ranges (which may be very large).
func (w *Worker) simpleBounds(groups []int) bool {
	// The direct loops skip TLC enumeration and can return an interval
	// unchanged when a filter must construct a fresh set.
	if w.code.Rendering != nil {
		return false
	}
	for _, g := range groups {
		b := w.code.Bounds[g]
		if b.Tuple || len(b.Slots) != 1 || w.code.Code[b.Domain].Op == p.Range {
			return false
		}
	}
	return true
}

// A witness ends an existential search. A counterexample ends a universal
// one. Only enter an inner domain once the outer binding is in place.
func (w *Worker) quantifiedTest(id int, groups []int, body int, stop bool, from state.View) bool {
	b := w.code.Bounds[groups[0]]
	items := w.items(b.Domain, w.get(b.Domain, from), value.Set)
	slot := b.Slots[0]
	if len(groups) == 1 && stop && w.exec.plan.Guards != nil {
		if arms := w.exec.plan.Guards[id]; len(arms) > 0 {
			return w.pruned(arms, items, slot, from)
		}
	}
	for _, v := range items {
		w.poll()
		w.locals[slot] = v
		mark := w.markBody()
		var answer bool
		if len(groups) == 1 {
			answer = w.yes(body, from)
		} else {
			answer = w.quantifiedTest(id, groups[1:], body, stop, from)
		}
		w.recycle(mark, slot)
		if answer == stop {
			return stop
		}
	}
	return !stop
}

// CHOOSE, filters and images share a single ordered scan. A filter keeps
// the bound value. An image may change the order or introduce duplicates.
func (w *Worker) collect(id int, op p.Op, b p.Bound, body int, from state.View) value.Word {
	domain := w.get(b.Domain, from)
	items := w.items(b.Domain, domain, value.Set)
	if op == p.Choose || op == p.Image {
		items = w.orderedDomain(w.code.Args[w.code.Code[id].A], items, false)
	}
	slot := b.Slots[0]
	var small [12]value.Word
	out := small[:0]
	// Only inspect already available values. A missing key, a lazy
	// argument or a borrowed endpoint leaves the normal scan in charge.
	if op == p.Filter && w.code.Code[id].Path == p.FilterRelation && len(items) > 0 && !w.post && w.depth == 0 {
		test := w.code.Code[body]
		if set, ok := w.peek(test.B, from, 16, false); ok {
			left := w.code.Code[w.code.Args[w.code.Code[test.A].A]]
			if xs, ok := w.Pool.FilterRelation(set, w.locals[left.A], items, out); ok {
				w.poll()
				return w.filtered(domain, items, xs)
			}
		}
	}
	var fields []int
	if op == p.Filter && w.code.Code[id].Path == p.FilterFields {
		pair := w.code.Code[body]
		fields = w.code.Args[pair.A:pair.B]
	}
	for _, v := range items {
		w.poll()
		w.locals[slot] = v
		if len(out) >= maxElements {
			w.unsupported(id, "collection size")
		}
		switch op {
		case p.Choose:
			if w.matches(body, slot, from) {
				return v
			}
		case p.Filter:
			// Preserve left-to-right short circuiting and field error locations.
			if fields != nil {
				if w.compareField(fields[0]) && w.compareField(fields[1]) {
					out = append(out, v)
				}
			} else if w.matches(body, slot, from) {
				out = append(out, v)
			}
		case p.Image:
			out = append(out, w.get(body, from))
		}
	}
	if op == p.Choose {
		w.bad(id, "CHOOSE has no witness")
	}
	if op == p.Filter {
		return w.filtered(domain, items, out)
	}
	if w.code.Mixed(id) {
		return w.enumeration(id, out)
	}
	return w.Pool.Set(out)
}

func (w *Worker) filtered(domain value.Word, items, out []value.Word) value.Word {
	if len(out) == len(items) {
		return domain
	}
	v, xs := w.Pool.Alloc(value.Set, len(out))
	copy(xs, out)
	return v
}

func (w *Worker) pruned(arms []p.GuardArm, items []value.Word, slot int, from state.View) bool {
	var live uint8
	for n, x := range items {
		w.poll()
		w.locals[slot] = x
		mark := w.markBody()
	branch:
		for j, a := range arms {
			if n == 0 {
				for _, part := range a.Prefix {
					if !w.yes(part, from) {
						continue branch
					}
				}
				live |= 1 << j
			} else if live&(1<<j) == 0 {
				continue
			}
			for _, part := range a.Tail {
				if !w.yes(part, from) {
					continue branch
				}
			}
			w.recycle(mark, slot)
			return true
		}
		w.recycle(mark, slot)
		if live == 0 {
			return false
		}
	}
	return false
}

func (w *Worker) matches(body, slot int, from state.View) bool {
	mark := w.markBody()
	ok := w.yes(body, from)
	w.recycle(mark, slot)
	return ok
}

// Small predicates can leave temporary values for the enclosing reset.
const (
	smallEntries = 256
	smallWords   = 8192
)

type bodyMark struct {
	scratch int
	saves   uint64
}

func (w *Worker) markBody() bodyMark {
	return bodyMark{w.Pool.Mark(), w.argumentSaves}
}

func (w *Worker) recycle(mark bodyMark, slot int) {
	if end := w.Pool.Mark(); end != mark.scratch && (end > smallEntries || w.Pool.ScratchWords() > smallWords) {
		w.releaseBody(mark, slot)
	}
}

// A forced lazy argument can leave a temporary in an outer slot. Recursive
// frames restore their own locals on return. Indexed application flags
// do not store values. Nested bodies share the history, never consume it.
func (w *Worker) noteSave(slot int, v value.Word) {
	if v.Temporary() {
		w.tempSlots[w.argumentSaves%uint64(len(w.tempSlots))] = slot
		w.argumentSaves++
	}
}

func (w *Worker) borrows(j, mark int) bool {
	return w.saved[j] && w.locals[j].BorrowedSince(mark) ||
		w.postSaved != nil && w.postSaved[j] != 0 && w.postValues[j].BorrowedSince(mark)
}

func (w *Worker) borrowedArgument(start bodyMark, slot int) bool {
	n := w.argumentSaves - start.saves
	if n > uint64(len(w.tempSlots)) || start.saves > w.argumentSaves {
		for j := range slot {
			if w.borrows(j, start.scratch) {
				return true
			}
		}
		return false
	}
	for k := start.saves; k < w.argumentSaves; k++ {
		j := w.tempSlots[k%uint64(len(w.tempSlots))]
		if j < slot && w.borrows(j, start.scratch) {
			return true
		}
	}
	return false
}

func (w *Worker) releaseBody(start bodyMark, slot int) {
	mark := start.scratch
	if w.borrowedArgument(start, slot) {
		return
	}
	// These caches can borrow scratch even when no argument was saved.
	if w.exec != nil && w.exec.active {
		for _, v := range w.exec.functions {
			if v.BorrowedSince(mark) {
				return
			}
		}
	}
	// Drop borrowed results before the pool can reuse their handles.
	if w.exec != nil && w.exec.recursion != nil && w.exec.recursion.owner != 0 {
		for j, e := range w.exec.recursion.entries {
			if e.result.BorrowedSince(mark) {
				w.exec.recursion.entries[j] = recursiveResult{}
			}
		}
	}
	w.Pool.Reset(mark)
}
