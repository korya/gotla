// Package blocks stores append-only records without moving earlier records.
package blocks

const (
	pageSize = 256
	maxBatch = 16
)

// Table is a zero-based sequence owned by one traversal. Its zero value is empty.
// Do not copy a Table after first use. Records must be safe to copy by value.
type Table[T any] struct {
	pages []*[pageSize]T
	n     int
}

// Len returns the number of records appended.
func (t *Table[T]) Len() int { return t.n }

// Append stores v at the end of the table.
func (t *Table[T]) Append(v T) {
	i := t.n
	if i/pageSize == len(t.pages) {
		t.grow()
	}
	t.pages[i/pageSize][i%pageSize] = v
	t.n++
}

func (t *Table[T]) grow() {
	// After 1, 3, 7 and 15 pages, add 16 pages at a time. Only the
	// directory needs to copy pointers when it runs out of space.
	batch := make([][pageSize]T, min(len(t.pages)+1, maxBatch))
	for i := range batch {
		t.pages = append(t.pages, &batch[i])
	}
}

// At returns a pointer that remains valid across appends.
// It panics if i is outside [0, Len()).
func (t *Table[T]) At(i int) *T {
	if uint(i) >= uint(t.n) {
		panic("blocks: index out of range")
	}
	return &t.pages[uint(i)/pageSize][uint(i)%pageSize]
}
