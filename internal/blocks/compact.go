package blocks

// Compact is a single-owner sequence with stable indices and tail removal.
// Its first block starts at four slots and doubles until it reaches compactSize.
// The zero value is empty. Records must be safe to copy by value.
// Do not copy a Compact after first use.
type Compact[T any] struct {
	pages [][]T
	n     int
}

const compactSize = 1024

// Len returns the number of live records.
func (t *Compact[T]) Len() int { return t.n }

// At returns a pointer valid until the next Append or Pop on this table.
// It panics if i is outside [0, Len()).
func (t *Compact[T]) At(i int) *T {
	if uint(i) >= uint(t.n) {
		panic("blocks: index out of range")
	}
	return &t.pages[uint(i)/compactSize][uint(i)%compactSize]
}

// Append stores v at the end of the table.
func (t *Compact[T]) Append(v T) {
	block, slot := t.n/compactSize, t.n%compactSize
	if block == len(t.pages) || slot == len(t.pages[block]) {
		t.grow(block, slot)
	}
	t.pages[block][slot] = v
	t.n++
}

func (t *Compact[T]) grow(block, slot int) {
	switch {
	case len(t.pages) == 0: // Popping every record leaves the existing blocks available.
		t.pages = append(t.pages, make([]T, 4))
	case block == len(t.pages):
		t.pages = append(t.pages, make([]T, compactSize))
	default:
		// Only the first block can run out of slots before a block boundary.
		first := make([]T, 2*slot)
		copy(first, t.pages[0])
		t.pages[0] = first
	}
}

// Pop clears the last record and keeps its slot for reuse.
// It panics if the table is empty.
func (t *Compact[T]) Pop() {
	var zero T
	*t.At(t.n - 1) = zero
	t.n--
}

// Reserved reports the number of allocated item slots and page headers.
// Callers with byte budgets must account for both, including spare slots.
func (t *Compact[T]) Reserved() (items, headers int) {
	if len(t.pages) != 0 {
		items = len(t.pages[0]) + (len(t.pages)-1)*compactSize
	}
	return items, cap(t.pages)
}
