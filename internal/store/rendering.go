package store

import (
	"github.com/korya/gotla/internal/blocks"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

type visited interface {
	Intern(state.View) (state.ID, bool, error)
	Lookup(state.ID) (state.View, error)
}

// Rendered wraps the outermost store, including a computed VIEW. The inner
// store sees the original row and hashes only canonical words. Defer saving
// occurrences until the final ID is known, so speculative inserts never
// publish metadata, even when the canonical pool did not grow.
type Rendered struct {
	base         visited
	pool         *value.Pool
	projected    *Projected
	rows         blocks.Compact[[]field]
	decoded      state.View
	CompareEdges bool
	Different    bool
}

type field struct {
	slot int
	word value.Word
}

func WithRendering(base visited, pool *value.Pool, edges bool) *Rendered {
	v, _ := base.(*Projected)
	return &Rendered{base: base, pool: pool, projected: v, CompareEdges: edges}
}

func (s *Rendered) Intern(row state.View) (state.ID, bool, error) {
	s.Different = false
	for _, x := range row {
		s.pool.Normalize(x)
	}
	if err := s.pool.Charge(0); err != nil {
		return 0, false, err
	}
	id, fresh, err := s.base.Intern(row)
	if err != nil {
		return 0, false, err
	}
	if fresh {
		n := 0
		for _, x := range row {
			if value.KindOf(x) >= value.Set {
				n++
			}
		}
		cost := 16 * n
		if s.rows.Len()%1024 == 0 {
			cost += 32 * 1024
		}
		if err := s.pool.Charge(cost); err != nil {
			return 0, false, err
		}
		fields := make([]field, 0, n)
		for j, x := range row {
			if value.KindOf(x) < value.Set {
				continue
			}
			v, err := s.pool.RetainOccurrence(x)
			if err != nil {
				return 0, false, err
			}
			fields = append(fields, field{j, v})
		}
		s.rows.Append(fields)
	} else if s.projected != nil && s.projected.Target != nil {
		// Only an actual VIEW merge can create a projected successor.
		for j, x := range row {
			v, err := s.pool.RetainOccurrence(x)
			if err != nil {
				return 0, false, err
			}
			s.projected.Target[j] = v
		}
	} else if s.CompareEdges {
		for _, f := range *s.rows.At(int(id - 1)) {
			if !s.pool.SameOccurrence(row[f.slot], f.word) {
				if err := s.pool.Charge(0); err != nil {
					return 0, false, err
				}
				s.Different = true
				break
			}
		}
	}
	return id, fresh, nil
}

func (s *Rendered) Lookup(id state.ID) (state.View, error) {
	row, err := s.base.Lookup(id)
	if err != nil {
		return nil, err
	}
	s.decoded = append(s.decoded[:0], row...)
	for _, f := range *s.rows.At(int(id - 1)) {
		s.decoded[f.slot] = f.word
	}
	return s.decoded, nil
}

func (s *Rendered) Witness(row state.View, i int) (string, error) {
	text, ok, err := s.pool.ModelText(row[i], 8<<20, true)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", value.ErrRenderingWitness
	}
	return text, nil
}
