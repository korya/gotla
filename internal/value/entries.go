package value

// A full block holds 40 KiB of entry metadata on 64-bit platforms.
// Only the first block grows by copying entries.
const entriesPerBlock = 1024

// An entry's ordinal in the pool is part of its handle. Rollback keeps
// allocated blocks for reuse, so only ordinals below n are live.
type entryTable struct {
	blocks [][]entry
	n      int
}

// The returned pointer is valid only until the next append or rollback.
func (t *entryTable) at(i int) *entry {
	if uint(i) >= uint(t.n) {
		panic("retained value index out of range")
	}
	return &t.blocks[uint(i)/entriesPerBlock][uint(i)%entriesPerBlock]
}

func (t *entryTable) append(e entry) {
	block, slot := t.n/entriesPerBlock, t.n%entriesPerBlock
	switch {
	case len(t.blocks) == 0:
		t.blocks = append(t.blocks, make([]entry, 4))
	case block == len(t.blocks):
		t.blocks = append(t.blocks, make([]entry, entriesPerBlock))
	case block == 0 && slot == len(t.blocks[0]):
		first := make([]entry, 2*slot)
		copy(first, t.blocks[0])
		t.blocks[0] = first
	}
	t.blocks[block][slot] = e
	t.n++
}

func (t *entryTable) removeLast() {
	*t.at(t.n - 1) = entry{}
	t.n--
}
