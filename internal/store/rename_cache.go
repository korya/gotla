package store

import "github.com/korya/gotla/internal/value"

// Only stable composites can be keys. Scratch handles may already denote
// different values on the next visit, even within the same candidate.
type renameEntry struct {
	input, output value.Word
	permutation   int
}

const (
	renameBits    = 13
	renameBudget  = 1 << 18 // cumulative words, including a charge per pool entry
	maxRenameCost = 128
)

type renameCache struct {
	table     *[1 << renameBits]renameEntry
	remaining int
}

func renameSlot(x value.Word, permutation int) uint64 {
	// Mix the high bits since handles of one kind share their low tag bits.
	return (uint64(x)*0x9e3779b97f4a7c15 ^ uint64(permutation)*0xd6e8feb86659fd93) >> (64 - renameBits)
}

func (s *Symmetric) cachedRename(x value.Word, k value.Kind) value.Word {
	c := &s.cache
	if c.table == nil {
		c.table = new([1 << renameBits]renameEntry)
		c.remaining = renameBudget
	}
	e := &c.table[renameSlot(x, s.permutation)]
	if e.input == x && e.permutation == s.permutation {
		return e.output
	}
	out := s.renameComposite(x, k)
	if out.Temporary() {
		// Promote at most one node. Children have already had their own
		// chance to enter the cache. Never promote a skipped subtree here.
		items := s.pool.Items(out)
		cost := len(items) + 5 // payload and the pool entry, excluding index overhead
		if cost > maxRenameCost || cost > c.remaining {
			return out
		}
		for _, item := range items {
			if item.Temporary() {
				return out
			}
		}
		// Composite.Intern takes its rollback mark after renaming. Neither
		// rejecting a row nor resetting scratch can invalidate these words.
		// Eviction cannot recover pool space, so never refund the charge.
		c.remaining -= cost
		out = s.pool.Keep(out)
	}
	*e = renameEntry{x, out, s.permutation}
	return out
}
