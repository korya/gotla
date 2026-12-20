package store

import (
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

// Composite promotes only admitted candidates, without changing the
// evaluator's borrowed row. Store still compares exact canonical words.
type Composite struct {
	*Store
	pool *value.Pool
	row  state.View
}

func WithPool(s *Store, p *value.Pool) *Composite { return &Composite{s, p, make(state.View, s.width)} }
func (c *Composite) Intern(v state.View) (state.ID, bool, error) {
	if len(v) != len(c.row) {
		return c.Store.Intern(v)
	}
	mark := c.promote(v)
	id, fresh, err := c.Store.Intern(c.row)
	if !fresh {
		c.pool.Rollback(mark)
	}
	return id, fresh, err
}
func (c *Composite) Text(row state.View, i int) string { return c.pool.Text(row[i]) }

func (c *Composite) promote(v state.View) int {
	mark := c.pool.Retained()
	for j, x := range v {
		c.row[j] = c.pool.Keep(x)
	}
	return mark
}
