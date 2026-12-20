package store

import (
	"math/bits"

	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

// Wait until the search is large enough to justify rebuilding the index.
// Only one conversion is attempted, regardless of the final search size.
const packThreshold = 1 << 16

type packedField struct {
	base, mask value.Word
	low, shift uint
}

// layout reserves a contiguous range for the varying bits of each word.
// Spare bits extend each range upwards to accommodate growing handle IDs.
// The sample suggests a layout only. Every subsequent row must fit exactly.
func layout(rows *Store) []packedField {
	fields := make([]packedField, rows.width)
	for j, x := range rows.row(1) {
		fields[j].base = x
	}
	for i := range rows.count {
		for j, x := range rows.row(state.ID(i + 1)) {
			fields[j].mask |= x ^ fields[j].base
		}
	}
	free := 64
	for j := range fields {
		f := &fields[j]
		f.low = uint(min(4, bits.TrailingZeros64(uint64(f.mask))))
		free -= max(1, bits.Len64(uint64(f.mask>>f.low)))
	}
	if free < 0 {
		return nil
	}
	var shift uint
	for j := range fields {
		f := &fields[j]
		extra := free / (len(fields) - j)
		free -= extra
		size := max(1, bits.Len64(uint64(f.mask>>f.low))) + extra
		f.shift = shift
		f.mask = (1<<size - 1) << f.low
		shift += uint(size)
	}
	return fields
}

func pack(fields []packedField, row state.View) (value.Word, bool) {
	var key value.Word
	for j, x := range row {
		f := &fields[j]
		diff := x ^ f.base
		if diff&^f.mask != 0 {
			return 0, false
		}
		key |= (diff >> f.low) << f.shift
	}
	return key, true
}

// Compact owns an ordinary composite store. After conversion the first
// store holds one exact word per ID. An outlier seals that prefix and
// starts a full-width suffix, avoiding a rebuild of a potentially huge set.
type Compact struct {
	base    *Composite
	key     [1]value.Word
	fields  []packedField
	decoded state.View
	suffix  *Store
	tried   bool
}

// WithPacking takes ownership of a fresh, unprojected composite store.
func WithPacking(base *Composite) *Compact { return &Compact{base: base} }

func (c *Compact) convert() error {
	c.tried = true
	old := c.base.Store
	fields := layout(old)
	if fields == nil {
		return nil
	}
	next := New(old.ctx, 1, old.limit)
	next.hash = old.hash
	for i := range old.count {
		id := state.ID(i + 1)
		key, fits := pack(fields, old.row(id))
		c.key[0] = key
		got, fresh, err := next.Intern(c.key[:])
		if err != nil {
			return err
		}
		if !fits || !fresh || got != id {
			// Keep the original rows if the conversion cannot preserve IDs.
			return nil
		}
	}
	c.fields = fields
	c.decoded = make(state.View, old.width)
	c.base.Store = next
	return nil
}

func (c *Compact) Intern(v state.View) (state.ID, bool, error) {
	if len(v) != len(c.base.row) {
		return 0, false, errWidth
	}
	if !c.tried && c.base.count == packThreshold && len(v) >= 2 && len(v) <= 8 && c.base.limit > packThreshold {
		if err := c.convert(); err != nil {
			return 0, false, err
		}
	}
	if c.fields == nil {
		return c.base.Intern(v)
	}
	mark := c.base.promote(v)
	id, fresh, err := c.insert(c.base.row)
	if !fresh {
		c.base.pool.Rollback(mark)
	}
	return id, fresh, err
}

func (c *Compact) insert(row state.View) (state.ID, bool, error) {
	prefix := c.base.Store
	key, fits := pack(c.fields, row)
	c.key[0] = key
	if fits && c.suffix == nil {
		return prefix.Intern(c.key[:])
	}
	if err := prefix.ctx.Err(); err != nil {
		return 0, false, err
	}
	// A fitting row may already exist on either side of the boundary.
	// A non-fitting row cannot equal any prefix key.
	if fits {
		at, err := prefix.find(prefix.slots, c.key[:])
		if err != nil {
			return 0, false, err
		}
		if id := prefix.slots[at]; id != 0 {
			return id, false, nil
		}
	}
	if c.suffix == nil {
		if prefix.count == prefix.limit {
			return 0, false, ErrCapacity
		}
		c.suffix = New(prefix.ctx, len(row), prefix.limit-prefix.count)
		c.suffix.hash = prefix.hash
	}
	id, fresh, err := c.suffix.Intern(row)
	if err != nil {
		return 0, false, err
	}
	return id + state.ID(prefix.count), fresh, nil
}

// Lookup borrows a decoded row until the next lookup. Intern never writes it.
func (c *Compact) Lookup(id state.ID) (state.View, error) {
	if c.suffix != nil && uint32(id) > c.base.count {
		return c.suffix.Lookup(id - state.ID(c.base.count))
	}
	row, err := c.base.Lookup(id)
	if err != nil || c.fields == nil {
		return row, err
	}
	for j, f := range c.fields {
		c.decoded[j] = f.base ^ ((row[0] >> f.shift) << f.low & f.mask)
	}
	return c.decoded, nil
}

func (c *Compact) Text(row state.View, i int) string { return c.base.Text(row, i) }
