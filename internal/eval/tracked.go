package eval

import (
	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

const trackedFilterBuckets = 32768

type retainedInput struct {
	occurrence, canonical value.Word
	tag                   uint16
}

// Share the existing promotion budget across keys and retained results.
// Limit the descriptor dictionary to 64 KiB of constructor bytes.
type trackedCache struct {
	inputs            [1024]retainedInput
	pool              *value.Pool
	revision          uint64
	spent             int
	forms             map[value.Forms]uint16
	filters           []trackedEntry
	scalars           []trackedEntry
	compositeProducts uint64
}

type trackedKey struct {
	projectionKey
	forms [len(p.Projection{}.Inputs)]uint16
}

type trackedEntry struct {
	key trackedKey
	out value.Word
}

func scalarFactor(items []value.Word) bool {
	if len(items) > maxFilterWords {
		return false
	}
	for _, x := range items {
		if value.KindOf(x) >= value.Set {
			return false
		}
	}
	return true
}

func (c *trackedCache) valid(pool *value.Pool) bool {
	return c.pool == pool && c.revision == pool.Revision()
}

func (w *Worker) trackedKey(id int, q p.Projection, from state.View) (trackedKey, uint64, bool) {
	c := w.exec.tracked
	if !c.valid(w.Pool) {
		clear(c.filters)
		clear(c.scalars)
		clear(c.forms)
		clear(c.inputs[:])
		c.pool, c.revision = w.Pool, w.Pool.Revision()
	}
	var key trackedKey
	key.site = id + 1
	h := uint64(id) * 0x9e3779b97f4a7c15
	for j, input := range q.Inputs[:q.Count] {
		var x value.Word
		switch input.Op {
		case p.Current:
			if from == nil {
				return trackedKey{}, 0, false
			}
			x = w.current(from, input.Slot)
		case p.After:
			if !w.after.Present() {
				return trackedKey{}, 0, false
			}
			x = w.destination(input.Slot)
		case p.Save:
			if !w.saved[input.Slot] {
				return trackedKey{}, 0, false
			}
			x = w.locals[input.Slot]
		case p.Local:
			x = w.locals[input.Slot]
		default:
			return trackedKey{}, 0, false
		}
		if value.KindOf(x) >= value.Set {
			var ok bool
			x, key.forms[j], ok = c.input(w, x)
			if !ok {
				return trackedKey{}, 0, false
			}
		}
		key.args[j] = x
		h = (h ^ uint64(x)) * 0x517cc1b727220a95
		h ^= h >> 31
	}
	return key, h, true
}

// Retained occurrences are immutable within a pool revision. Match the
// full occurrence before stripping its spelling. Scratch handles can be
// recycled or normalized in place, so always inspect their current form.
func (c *trackedCache) input(w *Worker, x value.Word) (value.Word, uint16, bool) {
	slot := &c.inputs[(x>>4)%value.Word(len(c.inputs))]
	if !x.Temporary() && slot.occurrence == x {
		return slot.canonical, slot.tag, true
	}
	forms, ok := w.Pool.InputForms(x)
	if !ok {
		return 0, 0, false
	}
	if c.forms == nil {
		c.forms = make(map[value.Forms]uint16)
	}
	tag := c.forms[forms]
	if tag == 0 {
		if len(c.forms) >= 1024 {
			return 0, 0, false
		}
		tag = uint16(len(c.forms) + 1)
		c.forms[forms] = tag
	}
	if x.Temporary() {
		kept := w.keepBounded(x, maxObjectWords, &c.spent)
		return kept, tag, !kept.Temporary()
	}
	canonical := w.Pool.Keep(x)
	*slot = retainedInput{x, canonical, tag}
	return canonical, tag, true
}

func (w *Worker) trackedFilter(id int, i p.Instr, from state.View, q p.Projection) value.Word {
	key, h, ok := w.trackedKey(id, q, from)
	if !ok {
		return w.complex(id, i, from)
	}
	c := w.exec.tracked
	if c.filters == nil {
		c.filters = make([]trackedEntry, trackedFilterBuckets)
	}
	slot := &c.filters[h%trackedFilterBuckets]
	if slot.key == key {
		w.checkNow()
		// Preserve canonical set order. Consumers request TLC ordering separately.
		a := w.Pool.Items(slot.out)
		out, items := w.Pool.Alloc(value.Set, len(a))
		for j, t := range a {
			pair := w.Pool.Items(t)
			items[j] = w.Pool.Tuple([]value.Word{pair[1], pair[3]})
		}
		return out
	}
	pool, revision := c.pool, c.revision
	comparisons, products := w.Pool.IdentityComparisons(), c.compositeProducts
	set := w.complex(id, i, from)
	if pool != w.Pool || revision != w.Pool.Revision() || comparisons != w.Pool.IdentityComparisons() || products != c.compositeProducts || !w.canReplayPairs(set) {
		return set
	}
	if stored := w.keepBounded(set, maxFilterWords, &c.spent); !stored.Temporary() {
		*slot = trackedEntry{key, stored}
	}
	return set
}

func (w *Worker) canReplayPairs(set value.Word) bool {
	if !set.Temporary() || w.Pool.Unknown(set) || w.Pool.Form(set) != value.Plain {
		return false
	}
	items := w.Pool.Items(set)
	if len(items) > maxFilterWords/5 {
		return false
	}
	for _, t := range items {
		if !t.Temporary() || value.KindOf(t) != value.Mapping || w.Pool.Form(t) != value.Sequence || w.Pool.Unknown(t) {
			return false
		}
		a := w.Pool.Items(t)
		if len(a) != 4 || value.KindOf(a[1]) >= value.Set || value.KindOf(a[3]) >= value.Set {
			return false
		}
	}
	return true
}

// Preserve the original call path when a key is unavailable or cold.
// In particular, a projected miss must still consult the closed-call table.
func (w *Worker) trackedScalar(id int, i p.Instr, from state.View, q p.Projection) value.Word {
	c := w.exec.tracked
	key, h, ok := w.trackedKey(id, q, from)
	var slot *trackedEntry
	if ok {
		if c.scalars == nil {
			c.scalars = make([]trackedEntry, filterBuckets)
		}
		slot = &c.scalars[h%filterBuckets]
		if slot.key == key {
			w.poll()
			return slot.out
		}
	}
	pool, revision := c.pool, c.revision
	before := w.Pool.IdentityComparisons()
	var x value.Word
	if i.Op == p.CachedCall {
		x = w.call(id, i, from)
	} else {
		x = w.scope(i, from)
	}
	if ok && value.KindOf(x) < value.Set && pool == w.Pool && revision == w.Pool.Revision() && before == w.Pool.IdentityComparisons() {
		*slot = trackedEntry{key, x}
	}
	return x
}
