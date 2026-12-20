package eval

import (
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

// Keep one bit per retained composite for the first 65,536 ordinals.
// Larger ordinals simply use the interpreter. Only true results are reusable.
type invariantCache struct {
	pool     *value.Pool
	revision uint64
	passed   *[1024]uint64
}

func (w *Worker) memoizedInvariant(id int, from state.View, slot int) (bool, error) {
	c := &w.exec.invariant
	ordinal, ok := w.Pool.Ordinal(w.current(from, slot))
	if !ok || ordinal >= len(c.passed)*64 {
		return w.predicate(id, from)
	}
	if c.pool != w.Pool || c.revision != w.Pool.Revision() {
		if c.passed == nil {
			c.passed = new([1024]uint64)
		} else {
			clear(c.passed[:])
		}
		c.pool = w.Pool
		c.revision = w.Pool.Revision()
	}
	word := &c.passed[ordinal/64]
	mask := uint64(1) << (ordinal % 64)
	if *word&mask != 0 {
		if err := w.Context.Err(); err != nil {
			return false, err
		}
		return true, nil
	}
	passed, err := w.predicate(id, from)
	if err == nil && passed {
		*word |= mask
	}
	return passed, err
}
