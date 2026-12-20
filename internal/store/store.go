// Package store keeps one immutable copy per distinct state. Row blocks
// never move during an expansion. Only the open-addressed index is rebuilt.
package store

import (
	"context"
	"errors"
	"math"
	"math/bits"
	"slices"

	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

var errWidth = errors.New("state width mismatch")
var ErrCapacity = errors.New("state-limit")

type Store struct {
	ctx           context.Context
	width         int
	concreteWidth int // A projected key and its representative grow together.
	limit         uint32
	hash          func([]value.Word) uint64
	slots         []uint32 // Low bits hold the ID, high bits filter collisions. Zero is empty.
	blocks        [][]value.Word
	count         uint32
}

func New(ctx context.Context, width int, limit uint32) *Store {
	if limit == 0 {
		limit = math.MaxUint32
	}
	return &Store{ctx: ctx, width: width, limit: limit, hash: value.Hash, slots: make([]uint32, 16)}
}

// Begin with 16 rows, double up to 4096, then use fixed size blocks.
// Powers of two allow constant-time lookup without a pointer per row.
func address(i uint32) (block, off, size int) {
	x := uint64(i) + 16
	exp := min(bits.Len64(x)-1, 12)
	return exp - 4 + int(x>>exp) - 1, int(x & (1<<exp - 1)), 1 << exp
}

func (s *Store) row(id state.ID) state.View {
	b, o, _ := address(uint32(id - 1))
	start := o * s.width
	return s.blocks[b][start : start+s.width : start+s.width]
}

func (s *Store) checkID(id state.ID) error {
	if id == 0 || uint32(id) > s.count {
		return errors.New("unknown state ID")
	}
	return nil
}

func (s *Store) Lookup(id state.ID) (state.View, error) {
	if err := s.checkID(id); err != nil {
		return nil, err
	}
	return s.row(id), nil
}

// A table at most half full has enough low bits for every dense ID.
// Use spare high bits for a hash filter. At 2^32 slots this becomes zero.
func indexTag(hash uint64, mask int) uint32 { return uint32(hash>>32) &^ uint32(mask) }

// find returns the decoded ID on a hit or the insertion position and ID zero.
func (s *Store) find(v state.View, h uint64) (int, state.ID, error) {
	mask := len(s.slots) - 1
	at := int(h) & mask
	tag := indexTag(h, mask)
	for probes := 0; ; probes++ {
		slot := s.slots[at]
		if slot == 0 {
			return at, 0, nil
		}
		if probes&255 == 0 && s.ctx.Err() != nil {
			return 0, 0, s.ctx.Err()
		}
		if slot&^uint32(mask) == tag {
			id := state.ID(slot & uint32(mask))
			if slices.Equal(s.row(id), v) {
				return at, id, nil
			}
		}
		at = (at + 1) & mask
	}
}

func (s *Store) grow() error {
	if len(s.slots) > math.MaxInt/8 {
		return ErrCapacity
	}
	next := make([]uint32, len(s.slots)*2)
	mask := len(next) - 1
	// The rows are unique. Reinsert in discovery order without equality checks.
	for i := uint32(0); i < s.count; i++ {
		if i&255 == 0 && s.ctx.Err() != nil {
			return s.ctx.Err()
		}
		id := state.ID(i + 1)
		h := s.hash(s.row(id))
		at := int(h) & mask
		for probes := 0; next[at] != 0; probes++ {
			if probes&255 == 0 && s.ctx.Err() != nil {
				return s.ctx.Err()
			}
			at = (at + 1) & mask
		}
		next[at] = uint32(id) | indexTag(h, mask)
	}
	s.slots = next
	return nil
}

func (s *Store) Intern(v state.View) (state.ID, bool, error) {
	if len(v) != s.width {
		return 0, false, errWidth
	}
	if err := s.ctx.Err(); err != nil {
		return 0, false, err
	}
	h := s.hash(v)
	at, id, err := s.find(v, h)
	if err != nil {
		return 0, false, err
	}
	if id != 0 {
		return id, false, nil
	}
	if s.count >= s.limit {
		return 0, false, ErrCapacity
	}
	if int(s.count) >= len(s.slots)/2 {
		if err := s.grow(); err != nil {
			return 0, false, err
		}
		// Growth changes both the starting bucket and the tag mask.
		at, _, err = s.find(v, h)
		if err != nil {
			return 0, false, err
		}
	}
	b, _, size := address(s.count)
	if b == len(s.blocks) {
		if max(s.width, s.concreteWidth) > math.MaxInt/8/size {
			return 0, false, ErrCapacity
		}
		s.blocks = append(s.blocks, make([]value.Word, size*s.width))
	}
	s.count++
	id = state.ID(s.count)
	copy(s.row(id), v)
	s.slots[at] = uint32(id) | indexTag(h, len(s.slots)-1)
	return id, true, nil
}
