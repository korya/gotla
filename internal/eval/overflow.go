package eval

import (
	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

// Each worker allocates this table only on a recursive collision. The
// primary entry stays warm even if a deeper call would exhaust its frames.
type overflowTable [8]overflowEntry

type overflowEntry struct {
	site  int
	arg   value.Word
	kind  value.Kind
	n     uint8
	items [maxCallWords]value.Word
}

func (t *overflowTable) slot(site int, arg value.Word) *overflowEntry {
	// Fold adjacent groups so small integer strides use different slots.
	u := uint64(arg)
	index := ((u>>2 ^ u>>5 ^ u>>8) + uint64(site)*37) & (uint64(len(t)) - 1)
	return &t[index]
}

func (w *Worker) overflowCall(site int, arg value.Word, i p.Instr, from state.View) value.Word {
	if w.exec.overflow == nil {
		w.exec.overflow = new(overflowTable)
	}
	entry := w.exec.overflow.slot(site, arg)
	if entry.site == site && entry.arg == arg {
		w.poll()
		if entry.kind < value.Set {
			return entry.items[0]
		}
		// The caller can outlive this entry, including across nested replacements.
		out, items := w.Pool.Alloc(entry.kind, int(entry.n))
		copy(items, entry.items[:entry.n])
		return out
	}

	out := w.scope(i, from)
	if w.cacheable(out) {
		// Copy flat contents only. Keeping each replacement in the pool would
		// retain every distinct result long after its key left the table.
		entry.site, entry.arg, entry.kind = site, arg, value.KindOf(out)
		if entry.kind < value.Set {
			entry.items[0] = out
			entry.n = 0
		} else {
			entry.n = uint8(copy(entry.items[:], w.Pool.Items(out)))
		}
	}
	return out
}
