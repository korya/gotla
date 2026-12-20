package eval

import (
	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

// Keys include the complete tagged inputs, never borrowed scratch handles.
// The hash only selects a bucket. A hit requires full key equality.
const (
	objectBits     = 14
	maxObjects     = 1 << objectBits
	maxPromotions  = 2 * maxObjects
	maxObjectWords = 96
	maxFilterWords = 512
	filterBudget   = 1 << 16
)

type objectKey struct {
	site int
	args [3]value.Word
}

type objectEntry struct {
	key    objectKey
	result value.Word
}

type choiceResult struct {
	value value.Word
	valid bool
}

func (w *Worker) eligible(id int, from state.View) (objectKey, uint64, bool) {
	e := w.exec
	r := e.plan.Objects[w.code.Code[id].ObjectSlot-1]
	// Reserve site zero for an empty bucket. Zero itself is a valid witness.
	key := objectKey{site: id + 1}
	h := uint64(id) * 0x9e3779b97f4a7c15
	for j, d := range r.Keys[:r.Count] {
		var a value.Word
		switch d.Op {
		case p.Local:
			a = w.locals[d.Slot]
		case p.Current:
			if from == nil {
				return objectKey{}, 0, false
			}
			a = w.current(from, d.Slot)
		case p.Candidate:
			if !w.set[d.Slot] {
				return objectKey{}, 0, false
			}
			a = w.keepFilter(w.row[d.Slot], maxObjectWords)
		case p.After:
			if !w.after.Present() {
				return objectKey{}, 0, false
			}
			a = w.destination(d.Slot)
		}
		if a.Temporary() {
			return objectKey{}, 0, false
		}
		key.args[j] = a
		h = (h ^ uint64(a)) * 0x517cc1b727220a95
		h ^= h >> 31
	}
	return key, h, true
}

func (w *Worker) smallTree(x value.Word, left *int) bool {
	if !x.Temporary() {
		return true
	}
	a := w.Pool.Items(x)
	*left -= len(a) + 1
	if *left < 0 {
		return false
	}
	for _, y := range a {
		if !w.smallTree(y, left) {
			return false
		}
	}
	return true
}

// A candidate can be a scratch value whose handle will be reused after
// rollback. Intern the complete tree or decline caching. Charge both keys
// and results against one worker budget, even if their bucket is evicted.
func (w *Worker) keepFilter(x value.Word, limit int) value.Word {
	return w.keepBounded(x, limit, &w.exec.filterWords)
}

func (w *Worker) keepBounded(x value.Word, limit int, spent *int) value.Word {
	if !x.Temporary() {
		return x
	}
	budget := min(limit, filterBudget-*spent)
	left := budget
	if !w.smallTree(x, &left) {
		return x
	}
	before := w.Pool.Retained()
	x = w.Pool.Keep(x)
	if w.Pool.Retained() != before {
		*spent += budget - left
	}
	return x
}

func (w *Worker) object(id int, i p.Instr, from state.View) value.Word {
	e := w.exec
	if i.Op == p.Choose && w.after.Present() {
		if n := e.plan.Objects[i.ObjectSlot-1].PairSlot; n != 0 {
			slot := &e.pairChoices[n-1]
			if slot.valid {
				w.poll()
				return slot.value
			}
			x := w.complex(id, i, from)
			// A nested quantifier may recycle scratch before Pair returns.
			if !x.Temporary() {
				*slot = choiceResult{x, true}
			}
			return x
		}
	}
	key, h, ok := w.eligible(id, from)
	if !ok {
		return w.complex(id, i, from)
	}
	if e.objects == nil {
		e.objects = make([]objectEntry, maxObjects)
	}
	slot := &e.objects[h>>(64-objectBits)]
	if slot.key == key {
		w.poll()
		return slot.result
	}
	x := w.complex(id, i, from)
	if i.Op == p.Filter {
		x = w.keepFilter(x, maxFilterWords)
		if !x.Temporary() {
			*slot = objectEntry{key, x}
		}
		return x
	}
	if !x.Temporary() {
		*slot = objectEntry{key, x}
		return x
	}
	left := maxObjectWords
	if e.savedObjects < maxPromotions && w.smallTree(x, &left) {
		// Different keys can produce the same set. Charge the retention
		// budget only when interning adds storage to the pool.
		before := w.Pool.Retained()
		x = w.Pool.Keep(x)
		*slot = objectEntry{key, x}
		if w.Pool.Retained() > before {
			e.savedObjects++
		}
	}
	return x
}
