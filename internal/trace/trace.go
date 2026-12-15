// Package trace owns parent links and copies a finite witness before teardown.
package trace

import (
	"context"
	"errors"

	"github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/result"
	"github.com/korya/gotla/internal/state"
)

type Parent struct {
	From   state.ID
	Action state.ActionID
}

type Table []Parent
type Reader interface {
	Lookup(state.ID) (state.View, error)
}

// A value-aware store can also render borrowed and retained words.
type renderer interface{ Text(state.View, int) string }

// Build accepts an optional last step for a rejected or repeated destination.
func (t Table) Build(ctx context.Context, p *program.Program, store Reader, id state.ID, last state.View, via state.ActionID) (*result.Trace, error) {
	depth := 0
	for at := id; at != 0; at = t[at-1].From {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if int(at) > len(t) || depth >= len(t) {
			return nil, errors.New("invalid parent chain")
		}
		depth++
	}
	n := depth
	if last != nil {
		n++
	}
	out := &result.Trace{States: make([]map[string]string, n), Steps: make([]result.Step, n)}
	render, _ := store.(renderer)
	add := func(j int, row state.View, action state.ActionID) {
		vars := make(map[string]string, len(row))
		for i, v := range row {
			if render != nil {
				vars[p.Variables[i]] = render.Text(row, i)
			} else {
				vars[p.Variables[i]] = v.Text(p.Strings)
			}
		}
		out.States[j] = vars
		a := p.Steps[action]
		out.Steps[j] = result.Step{Action: a.Name, File: a.At.File, Line: a.At.Line, Column: a.At.Column}
	}
	if last != nil {
		add(depth, last, via)
	}
	for id != 0 {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		row, err := store.Lookup(id)
		if err != nil {
			return nil, err
		}
		step := t[id-1]
		depth--
		add(depth, row, step.Action)
		id = step.From
	}
	return out, nil
}
