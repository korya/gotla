package store

import (
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

// representatives records the first concrete row of each orbit. Each state
// has one index entry. Zero selects the canonical row, other entries are
// one-based row numbers in the independently growing saved blocks.
type representatives struct {
	index [][]uint32
	rows  concreteRows
	saved uint32
}

// record runs exactly once per fresh ID, before the caller resets scratch.
// A nil original means the canonical key already holds the concrete row.
func (r *representatives) record(id state.ID, original state.View, pool *value.Pool) {
	b, off, size := address(uint32(id - 1))
	if b == len(r.index) {
		r.index = append(r.index, make([]uint32, size))
	}
	if original == nil {
		return
	}

	// saved < id, so incrementing cannot wrap. Block sizes never decrease:
	// the canonical store already checked a block at least this large for
	// the same width. Multiply only the offset within a block by the width.
	r.rows.save(r.saved, original, pool)
	r.saved++
	r.index[b][off] = r.saved
}

// entry requires an ID already validated by the canonical store.
func (r *representatives) entry(id state.ID) uint32 {
	b, off, _ := address(uint32(id - 1))
	return r.index[b][off]
}

func (r *representatives) row(entry uint32, width int) state.View {
	return r.rows.at(entry-1, width)
}

// concreteRows stores immutable, fixed-width rows by zero-based ordinal.
// VIEW saves every representative. Symmetry saves only nonidentity winners.
type concreteRows [][]value.Word

// Save consecutive rows only after the key store checked the block size.
func (rows *concreteRows) save(i uint32, original state.View, pool *value.Pool) {
	block, slot, count := address(i)
	width := len(original)
	if block == len(*rows) {
		*rows = append(*rows, make([]value.Word, count*width))
	}
	dst := (*rows)[block][slot*width : (slot+1)*width]
	for j, x := range original {
		dst[j] = pool.Keep(x)
	}
}

// Clip capacity so an append cannot overwrite the next saved row.
func (rows concreteRows) at(i uint32, width int) state.View {
	block, slot, _ := address(i)
	start := slot * width
	end := start + width
	return rows[block][start:end:end]
}
