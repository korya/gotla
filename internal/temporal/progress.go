package temporal

import (
	"context"
	"errors"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/state"
)

// ErrConcrete asks the caller to start a concrete search. A failed proof
// says nothing about whether there is a counterexample.
var ErrConcrete = errors.New("concrete temporal graph required")

// CanProveProgress limits speculative search to repeatable models and
// goals implied by satisfaction in every state of the final orbit.
func CanProveProgress(code *p.Program) bool {
	if code.Effects || code.Temporal == nil || len(code.Temporal.Goals) == 0 {
		return false
	}
	for _, g := range code.Temporal.Goals {
		switch g.Kind {
		case p.Eventually, p.Recurs, p.Stabilizes:
		default:
			return false
		}
	}
	for _, i := range code.Code {
		if i.Op == p.RandomElement {
			return false
		}
	}
	return true
}

// Progress uses discovery order as a candidate rank. A nondecreasing
// sequence of finitely many orbit IDs must eventually stay in one orbit.
type Progress struct {
	internal []bool
}

func (r *Progress) Record(from, to state.ID, _ state.ActionID, fresh bool) error {
	if from > to {
		return ErrConcrete
	}
	if fresh {
		r.internal = append(r.internal, false)
	}
	if from == to {
		// A step within one orbit might actually change concrete state.
		r.internal[to-1] = true
	}
	return nil
}

// Prove checks every renaming, since a bound action or goal can distinguish
// members of an orbit. Without an internal edge only synthetic stuttering
// can stay here forever. Both WF and SF exclude that suffix if any assumed
// changing action is enabled. Otherwise require all targets right here.
func (r *Progress) Prove(ctx context.Context, t *p.Temporal, images func(state.ID, func(state.View) error) error, e Evaluator) error {
	// Images visits synchronously. Reuse one callback for all orbits.
	var internal bool
	visit := func(row state.View) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		satisfied := true
		for _, g := range t.Goals {
			ok, err := e.Predicate(t.Predicates[g.Target], row)
			if err != nil {
				return err
			}
			satisfied = satisfied && ok
		}
		if satisfied {
			return nil
		}
		if !internal {
			for _, f := range t.Assumptions {
				enabled, err := e.Enabled(t.Actions[f.Action], row)
				if err != nil {
					return err
				}
				if enabled {
					return nil
				}
			}
		}
		return ErrConcrete
	}
	for i := range r.internal {
		internal = r.internal[i]
		if err := images(state.ID(i+1), visit); err != nil {
			return err
		}
	}
	return ctx.Err()
}
