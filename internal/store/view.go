package store

import (
	"errors"

	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

var ErrViewCollision = errors.New("VIEW merges distinct states during temporal checking")

// ViewPolicy controls how a repeated key with different concrete values
// is handled. Safety needs only the first representative.
type ViewPolicy uint8

const (
	FirstRepresentative ViewPolicy = iota
	RejectMerge
	RetainTarget
)

// Projected indexes the configured view. Preserve the first
// concrete representative for expansion, invariant checks and traces.
type Projected struct {
	*Composite
	width    int
	slots    []int
	key      state.View
	concrete concreteRows
	compute  func(state.View) (value.Word, error)
	Policy   ViewPolicy
	// Target is the retained successor when the last Intern merged a
	// different concrete row. It survives the evaluator's pool reset.
	Target state.View
	Merged bool
}

func WithView(c *Composite, slots []int) *Projected {
	s := projected(c, len(slots))
	s.slots = slots
	return s
}

func projected(c *Composite, width int) *Projected {
	index := WithPool(New(c.ctx, width, c.limit), c.pool)
	index.concreteWidth = c.width
	return &Projected{Composite: index, width: c.width, key: make(state.View, width)}
}

// WithComputedView evaluates a borrowed key in the same pool as the row.
func WithComputedView(c *Composite, compute func(state.View) (value.Word, error)) *Projected {
	s := projected(c, 1)
	s.compute = compute
	return s
}

func (s *Projected) Intern(row state.View) (state.ID, bool, error) {
	s.Target = nil
	if len(row) != s.width {
		return 0, false, errWidth
	}
	if s.compute != nil {
		defer s.pool.Reset(s.pool.Mark())
		key, err := s.compute(row)
		if err != nil {
			return 0, false, err
		}
		s.key[0] = key
	} else {
		for i, slot := range s.slots {
			s.key[i] = row[slot]
		}
	}
	id, fresh, err := s.Composite.Intern(s.key)
	if fresh {
		s.concrete.save(uint32(id-1), row, s.pool)
	} else if err == nil && s.Policy != FirstRepresentative {
		first := s.concrete.at(uint32(id-1), s.width)
		for j, x := range row {
			if !s.pool.Equal(x, first[j]) {
				if s.Policy != RetainTarget {
					return 0, false, ErrViewCollision
				}
				s.Target = s.retain(row)
				s.Merged = true
				break
			}
		}
	}
	return id, fresh, err
}

// A merged edge can outlive the next lookup and has no fresh ID of its own.
func (s *Projected) retain(row state.View) state.View {
	v := make(state.View, len(row))
	for j, x := range row {
		v[j] = s.pool.Keep(x)
	}
	return v
}

func (s *Projected) Lookup(id state.ID) (state.View, error) {
	if err := s.checkID(id); err != nil {
		return nil, err
	}
	return s.concrete.at(uint32(id-1), s.width), nil
}
