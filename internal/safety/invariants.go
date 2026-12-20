package safety

import (
	"context"

	"github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/state"
)

// PairCheck evaluates one universal on the keys changed since the parent.
type PairCheck func(program.InvariantClause, state.View, state.View) (bool, error)

// Successor supplies an optional replacement for State after a parent
// passed every invariant. A different word conservatively marks a change,
// even when the candidate borrows an equivalent temporary value.
func (c Checks) Successor(ctx context.Context, clauses []program.InvariantClause, pairs PairCheck) func(state.View, state.View) (string, program.Rule, error) {
	if len(clauses) == 0 {
		return nil
	}
	return func(from, row state.View) (string, program.Rule, error) {
		var changed uint64
		for j, x := range from {
			if x != row[j] {
				changed |= 1 << j
			}
		}
		for j, clause := range clauses {
			if j%128 == 0 && ctx.Err() != nil {
				return "", program.Rule{}, ctx.Err()
			}
			if clause.Reads != 0 && clause.Reads&changed == 0 {
				continue
			}
			var ok bool
			var err error
			if clause.Indexed != ([2]uint64{}) && pairs != nil {
				ok, err = pairs(clause, from, row)
			} else {
				ok, err = c.Predicate(clause.Expr, row)
			}
			if !ok || err != nil {
				return "invariant", clause.Rule, err
			}
		}
		return "", program.Rule{}, nil
	}
}
