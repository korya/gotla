// Package trace owns parent links and copies witnesses before teardown.
package trace

import (
	"context"
	"errors"
	"maps"
	"strconv"

	"github.com/korya/gotla/internal/blocks"
	"github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/result"
	"github.com/korya/gotla/internal/state"
)

type Parent struct {
	From   state.ID
	Action state.ActionID
}

// Projection supplies optional display fields without replacing replay data.
type Projection func(from, to state.View) (map[string]string, error)

func (project Projection) apply(ctx context.Context, out *result.Trace, j int, from, to state.View) error {
	if project == nil {
		return nil
	}
	if out.Aliases == nil {
		out.Aliases = make([]map[string]string, len(out.States))
	}
	fields, err := project(from, to)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		fields = maps.Clone(out.States[j])
		fields["_ALIASEvalError"] = strconv.Quote(err.Error())
	} else if fields == nil {
		fields = out.States[j]
	}
	out.Aliases[j] = fields
	return nil
}

// Table keeps one parent per admitted state, in discovery order.
// The zero value is ready to use. Do not copy a live table.
type Table struct {
	rows blocks.Table[Parent]
}

func (t *Table) Len() int { return t.rows.Len() }

func (t *Table) Append(parent Parent) { t.rows.Append(parent) }

// Reader lends a row until the next lookup. Projections may need two rows.
type Reader interface {
	Lookup(state.ID) (state.View, error)
}

// A value-aware store can also render borrowed and retained words.
type witnessRenderer interface {
	Witness(state.View, int) (string, error)
}
type renderer interface{ Text(state.View, int) string }

// Build accepts an optional last step for a rejected or repeated destination.
func (t *Table) Build(ctx context.Context, p *program.Program, store Reader, id state.ID, last state.View, via state.ActionID, project Projection) (*result.Trace, error) {
	depth := 0
	for at := id; at != 0; at = t.rows.At(int(at - 1)).From {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if int(at) > t.Len() || depth >= t.Len() {
			return nil, errors.New("invalid parent chain")
		}
		depth++
	}
	n := depth
	if last != nil {
		n++
	}
	out := &result.Trace{States: make([]map[string]string, n), Steps: make([]result.Step, n)}

	if last != nil {
		if err := add(out, p, store, depth, last, via); err != nil {
			return nil, err
		}
		if err := project.apply(ctx, out, depth, last, last); err != nil {
			return nil, err
		}
	}
	var saved state.View
	for id != 0 {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		row, err := store.Lookup(id)
		if err != nil {
			return nil, err
		}
		step := t.rows.At(int(id - 1))
		depth--
		if err := add(out, p, store, depth, row, step.Action); err != nil {
			return nil, err
		}
		if last == nil {
			last = row
		}
		if err := project.apply(ctx, out, depth, row, last); err != nil {
			return nil, err
		}
		if project != nil {
			saved = append(saved[:0], row...)
			last = saved
		}
		id = step.From
	}
	return out, nil
}

func add(out *result.Trace, p *program.Program, store Reader, j int, row state.View, action state.ActionID) error {
	vars, err := fields(p, store, row)
	if err != nil {
		return err
	}
	out.States[j] = vars
	out.Steps[j] = step(p, action)
	return nil
}

func fields(p *program.Program, store Reader, row state.View) (map[string]string, error) {
	witness, _ := store.(witnessRenderer)
	render, _ := store.(renderer)
	vars := make(map[string]string, len(row))
	for i, v := range row {
		if witness != nil {
			text, err := witness.Witness(row, i)
			if err != nil {
				return nil, err
			}
			vars[p.Variables[i]] = text
		} else if render != nil {
			vars[p.Variables[i]] = render.Text(row, i)
		} else {
			vars[p.Variables[i]] = v.Text(p.Strings)
		}
	}
	return vars, nil
}

func step(p *program.Program, action state.ActionID) result.Step {
	a := p.Steps[action]
	return result.Step{Action: a.Name, File: a.At.File, Line: a.At.Line, Column: a.At.Column}
}

// Loop copies a validated walk. The final outgoing edge is encoded by
// its destination index, without appending a second copy of that state.
func Loop(ctx context.Context, p *program.Program, store Reader, ids []state.ID, actions []state.ActionID, loop int, project Projection, targets []state.View) (*result.Trace, error) {
	if targets != nil && len(targets) != len(ids) || len(ids) != len(actions) || loop < 1 || loop > len(ids) {
		return nil, errors.New("invalid loop")
	}
	out := &result.Trace{States: make([]map[string]string, len(ids)), Steps: make([]result.Step, len(ids)), Loop: loop}
	// A jump to a representative is not a concrete transition. Display
	// the generated successor and bind ALIAS to that same state.
	if targets != nil {
		out.Loop, out.ViewLoop = 0, loop
		out.Successors = make([]map[string]string, len(ids))
		closing := actions[len(actions)-1]
		if int(closing) >= len(p.Steps) {
			return nil, errors.New("invalid closing action")
		}
		last := result.Step{Action: "Stutter"}
		if closing != state.Initial {
			last = step(p, closing)
		}
		out.ClosingStep = &last
	}
	connect := func(i int, from, to state.View) error {
		if targets != nil {
			if targets[i] != nil {
				to = targets[i]
			}
			var err error
			out.Successors[i], err = fields(p, store, to)
			if err != nil {
				return err
			}
		}
		return project.apply(ctx, out, i, from, to)
	}
	var previous, target state.View
	via := state.Initial
	for j, id := range ids {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		stuttering := j > 0 && via == state.Initial
		if int(via) >= len(p.Steps) || stuttering && (targets == nil || ids[j-1] != id || targets[j-1] != nil) {
			return nil, errors.New("invalid trace action")
		}
		row, err := store.Lookup(id)
		if err != nil {
			return nil, err
		}
		if err := add(out, p, store, j, row, via); err != nil {
			return nil, err
		}
		if stuttering {
			out.Steps[j] = result.Step{Action: "Stutter"}
		}
		if j > 0 {
			if err := connect(j-1, previous, row); err != nil {
				return nil, err
			}
		}
		if project != nil || targets != nil {
			if j == loop-1 {
				target = append(state.View(nil), row...)
			}
			previous = append(previous[:0], row...)
		}
		via = actions[j]
	}
	if err := connect(len(ids)-1, previous, target); err != nil {
		return nil, err
	}
	return out, nil
}
