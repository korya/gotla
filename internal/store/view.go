package store

import "github.com/korya/gotla/internal/state"

// Projected indexes only the configured variables. Preserve the first
// concrete representative for expansion, invariant checks and traces.
type Projected struct {
	*Composite
	width    int
	slots    []int
	key      state.View
	concrete []state.View
}

func WithView(c *Composite, slots []int) *Projected {
	index := WithPool(New(c.ctx, len(slots), c.limit), c.pool)
	return &Projected{Composite: index, width: c.width, slots: slots, key: make(state.View, len(slots))}
}

func (s *Projected) Intern(row state.View) (state.ID, bool, error) {
	if len(row) != s.width {
		return 0, false, errWidth
	}
	for i, slot := range s.slots {
		s.key[i] = row[slot]
	}
	id, fresh, err := s.Composite.Intern(s.key)
	if fresh {
		v := make(state.View, len(row))
		for j, x := range row {
			v[j] = s.pool.Keep(x)
		}
		s.concrete = append(s.concrete, v)
	}
	return id, fresh, err
}

func (s *Projected) Lookup(id state.ID) (state.View, error) {
	if _, err := s.Store.Lookup(id); err != nil {
		return nil, err
	}
	return s.concrete[id-1], nil
}
