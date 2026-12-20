// Package search explores scripted or compiled transitions breadth first.
package search

import (
	"context"
	"errors"

	"github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/result"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/trace"
)

type Steps interface {
	Initial(context.Context, state.Emit) error
	Next(context.Context, state.View, state.Emit) error
}

// Visited assigns consecutive IDs starting at one. A successful lookup
// remains readable across all insertions in the current expansion.
type Visited interface {
	Intern(state.View) (state.ID, bool, error)
	Lookup(state.ID) (state.View, error)
}

type Checks struct {
	Project  trace.Projection
	Finished func(count, diameter int) error
	Record   func(from, to state.ID, via state.ActionID, fresh bool) error
	Complete func(context.Context, int) (result.Result, error)
	// Successor replaces State only for a non-initial candidate whose parent passed.
	Successor func(from, row state.View) (string, program.Rule, error)
	State     func(row state.View, seed bool) (kind string, rule program.Rule, err error)
	Admit     func(from, to state.View) (bool, error)
	Edge      func(from, to state.View) (program.Rule, error)
}

type traversal struct {
	ctx      context.Context
	code     *program.Program
	store    Visited
	checks   Checks
	frontier int
	parents  trace.Table
	id       state.ID
	from     state.View
	enabled  bool
	out      result.Result
}

var found = errors.New("violation")

func (t *traversal) fail(kind string, rule program.Rule, id state.ID, last state.View, via state.ActionID) error {
	tr, err := t.parents.Build(t.ctx, t.code, t.store, id, last, via, t.checks.Project)
	if err != nil {
		return err
	}
	name := rule.Name
	t.out = result.Result{Outcome: "violation", Kind: kind, Property: name, Completed: []string{name}, Trace: tr}
	if kind != "deadlock" && rule.Expr < len(t.code.Locations) {
		at := t.code.Locations[rule.Expr]
		t.out.File, t.out.Line, t.out.Column = at.File, at.Line, at.Column
	}
	for _, k := range t.code.Checks {
		if k != name {
			t.out.Pending = append(t.out.Pending, k)
		}
	}
	return found
}

func (t *traversal) visit(action state.ActionID, v state.View) error {
	if err := t.ctx.Err(); err != nil {
		return err
	}
	seed := t.id == 0
	t.enabled = true
	admitted := true
	var err error
	if t.checks.Admit != nil {
		admitted, err = t.checks.Admit(t.from, v)
		if err != nil {
			return err
		}
	}
	var id state.ID
	fresh := false
	if admitted {
		id, fresh, err = t.store.Intern(v)
		if err != nil {
			return err
		}
		if fresh {
			if int(id) != t.parents.Len()+1 {
				return errors.New("nonconsecutive state ID")
			}
			t.parents.Append(trace.Parent{From: t.id, Action: action})
		}
	}
	if fresh || !admitted {
		var kind string
		var name program.Rule
		if t.checks.Successor != nil && !seed {
			kind, name, err = t.checks.Successor(t.from, v)
		} else {
			kind, name, err = t.checks.State(v, seed)
		}
		if err != nil {
			return err
		}
		if name.Name != "" {
			if fresh {
				return t.fail(kind, name, id, nil, 0)
			}
			return t.fail(kind, name, t.id, v, action)
		}
	}
	if !seed && t.checks.Edge != nil {
		name, err := t.checks.Edge(t.from, v)
		if err != nil {
			return err
		}
		if name.Name != "" {
			return t.fail("action", name, t.id, v, action)
		}
	}
	if admitted && t.checks.Record != nil {
		if err := t.checks.Record(t.id, id, action, fresh); err != nil {
			return err
		}
	}
	if fresh {
		t.frontier++
	}
	return nil
}

func Explore(ctx context.Context, p *program.Program, steps Steps, visited Visited, checks Checks) (result.Result, error) {
	if p.Temporal != nil && (checks.Record == nil || checks.Complete == nil) {
		return result.Result{}, errors.New("missing temporal analysis")
	}
	t := traversal{ctx: ctx, code: p, store: visited, checks: checks}
	emit := t.visit
	err := steps.Initial(ctx, emit)
	// The end of each BFS layer gives TLC's diameter without retaining
	// a distance for every state. The initial layer has depth one.
	layerEnd, diameter := 0, 0
	for head := 0; err == nil && head < t.frontier; head++ {
		if err = ctx.Err(); err != nil {
			break
		}
		// IDs are dense and issued in discovery order. The unexpanded
		// interval is the BFS queue, so it needs no second array of IDs.
		if checks.Finished != nil && head == layerEnd {
			layerEnd = t.frontier
			diameter++
		}
		t.id = state.ID(head + 1)
		t.from, err = visited.Lookup(t.id)
		if err != nil {
			break
		}
		t.enabled = false
		err = steps.Next(ctx, t.from, emit)
		if err == nil && !t.enabled && p.Deadlock != "" {
			err = t.fail("deadlock", program.Rule{Name: p.Deadlock}, t.id, nil, 0)
		}
	}
	if err == found {
		return t.out, nil
	}
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		return result.Result{}, err
	}
	count := t.parents.Len()
	out := result.Result{Outcome: "pass", Count: count, Exhaustive: true, Completed: p.Checks}
	if p.Temporal != nil {
		out, err = checks.Complete(ctx, count)
		if err != nil || out.Outcome != "pass" {
			return out, err
		}
	}
	if checks.Finished != nil {
		if err = checks.Finished(count, diameter); err != nil {
			return result.Result{}, err
		}
	}
	return out, nil
}
