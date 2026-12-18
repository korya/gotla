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
	slots         []state.ID
	blocks        [][]value.Word
	count         uint32
}

func New(ctx context.Context, width int, limit uint32) *Store {
	if limit == 0 {
		limit = math.MaxUint32
	}
	return &Store{ctx: ctx, width: width, limit: limit, hash: value.Hash, slots: make([]state.ID, 16)}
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

func (s *Store) find(slots []state.ID, v state.View) (int, error) {
	mask := len(slots) - 1
	at := int(s.hash(v)) & mask
	for probes := 0; slots[at] != 0; probes++ {
		if probes&255 == 0 && s.ctx.Err() != nil {
			return 0, s.ctx.Err()
		}
		if slices.Equal(s.row(slots[at]), v) {
			break
		}
		at = (at + 1) & mask
	}
	return at, nil
}

func (s *Store) grow() error {
	if len(s.slots) > math.MaxInt/8 {
		return ErrCapacity
	}
	next := make([]state.ID, 2*len(s.slots))
	for i, id := range s.slots {
		if i&255 == 0 && s.ctx.Err() != nil {
			return s.ctx.Err()
		}
		if id != 0 {
			at, err := s.find(next, s.row(id))
			if err != nil {
				return err
			}
			next[at] = id
		}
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
	at, err := s.find(s.slots, v)
	if err != nil {
		return 0, false, err
	}
	if id := s.slots[at]; id != 0 {
		return id, false, nil
	}
	if s.count >= s.limit {
		return 0, false, ErrCapacity
	}
	if int(s.count) >= len(s.slots)/2 {
		if err := s.grow(); err != nil {
			return 0, false, err
		}
		at, err = s.find(s.slots, v)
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
	id := state.ID(s.count)
	copy(s.row(id), v)
	s.slots[at] = id
	return id, true, nil
}
