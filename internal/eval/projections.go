package eval

import (
	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

// The site fixes the input kinds and length. Zero denotes an empty bucket.
type projectionKey struct {
	site int
	args [len(p.Projection{}.Inputs)]value.Word
}

type filterEntry struct {
	key projectionKey
	set value.Word
}

type projectionCache struct {
	pool     *value.Pool
	revision uint64
	spent    int
	filters  []filterEntry
	passed   []projectionKey
}

const filterBuckets = 8192

// Capture only available values. Use the normal read helpers even on hits
// so an enclosing temporal label observes every dependency.
func (w *Worker) projectionKey(id int, q p.Projection, from state.View) (projectionKey, uint64, bool) {
	c := &w.exec.reuse
	if c.pool != w.Pool || c.revision != w.Pool.Revision() {
		clear(c.filters)
		clear(c.passed)
		c.pool, c.revision = w.Pool, w.Pool.Revision()
	}
	k := projectionKey{site: id + 1}
	h := uint64(id) * 0x9e3779b97f4a7c15
	for j, input := range q.Inputs[:q.Count] {
		var x value.Word
		switch input.Op {
		case p.Current:
			if from == nil {
				return projectionKey{}, 0, false
			}
			x = w.current(from, input.Slot)
		case p.After:
			if !w.after.Present() {
				return projectionKey{}, 0, false
			}
			x = w.destination(input.Slot)
		case p.Local:
			x = w.locals[input.Slot]
		default:
			return projectionKey{}, 0, false
		}
		if x.Temporary() && input.Op != p.Local {
			x = w.keepBounded(x, maxObjectWords, &c.spent)
		}
		if x.Temporary() {
			return projectionKey{}, 0, false
		}
		k.args[j] = x
		h = (h ^ uint64(x)) * 0x517cc1b727220a95
		h ^= h >> 31
	}
	return k, h, true
}

func (w *Worker) cachedFilter(id int, i p.Instr, from state.View, q p.Projection) value.Word {
	key, h, ok := w.projectionKey(id, q, from)
	if !ok {
		return w.complex(id, i, from)
	}
	c := &w.exec.reuse
	if c.filters == nil {
		c.filters = make([]filterEntry, filterBuckets)
	}
	slot := &c.filters[h%filterBuckets]
	if slot.key == key {
		w.checkNow()
		return slot.set
	}
	set := w.complex(id, i, from)
	set = w.keepBounded(set, maxFilterWords, &c.spent)
	if !set.Temporary() {
		*slot = filterEntry{key, set}
	}
	return set
}
