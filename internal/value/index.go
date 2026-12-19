package value

import "math"

// valueIndex stores one typed handle per bucket. The full hash and the next
// handle already live in each retained entry. Zero ends a chain.
type valueIndex struct {
	heads  []Word
	active int // buckets available for lookup, including completed splits
}

// The high half of a new directory starts empty. Until its turn to split,
// each high bucket still shares a chain with the corresponding low bucket.
func (x *valueIndex) bucket(hash uint64) int {
	b := int(hash) & (len(x.heads) - 1)
	if b >= x.active {
		b -= len(x.heads) / 2
	}
	return b
}

func (x *valueIndex) head(hash uint64) Word {
	if len(x.heads) == 0 {
		return 0
	}
	return x.heads[x.bucket(hash)]
}

// Grow only on a miss. Start doubling at 1.5 entries per bucket and split
// one chain per insertion so no single promotion walks the entire table.
func (x *valueIndex) insert(t *entryTable, id Word, e entry) {
	n := len(x.heads)
	switch {
	case n == 0:
		x.heads = make([]Word, 16)
		x.active = len(x.heads)
	case x.active == n && n <= math.MaxInt/16 && t.Len() >= n+n/2:
		heads := make([]Word, 2*n)
		copy(heads, x.heads)
		x.heads = heads
	}
	if x.active < len(x.heads) {
		x.split(t)
	}
	b := x.bucket(e.hash)
	e.next = x.heads[b]
	t.Append(e)
	x.heads[b] = id
}

// Keep both chains newest first. Rollback removes entries in reverse order,
// so the last live entry must always be the head of its current bucket.
func (x *valueIndex) split(t *entryTable) {
	bit := len(x.heads) / 2
	low, high := &x.heads[x.active-bit], &x.heads[x.active]
	for id := *low; id != 0; {
		e := t.At(stableIndex(id))
		if int(e.hash)&bit == 0 {
			*low = id
			low = &e.next
		} else {
			*high = id
			high = &e.next
		}
		id = e.next
	}
	*low, *high = 0, 0
	x.active++
}

func (x *valueIndex) removeLatest(e *entry) {
	x.heads[x.bucket(e.hash)] = e.next
}
