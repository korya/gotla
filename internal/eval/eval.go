// Package eval interprets a compiled program in one reusable worker.
package eval

import (
	"context"
	"fmt"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

// A choice resumes at a sibling with the original action label and bindings.
type choice struct {
	pc, undo int
	action   state.ActionID
}

type Worker struct {
	choices []choice
	code    *p.Program
	row     state.View
	set     []bool
	undo    []int
}

func New(code *p.Program) *Worker {
	n := len(code.Variables)
	return &Worker{code: code, row: make(state.View, n), set: make([]bool, n), undo: make([]int, 0, n)}
}

func (w *Worker) fail(id int, msg string) error {
	return &source.Error{Kind: "evaluation", Message: msg, Location: w.code.Locations[id]}
}

func (w *Worker) expr(id int, from state.View) (value.Word, error) {
	i := w.code.Code[id]
	switch i.Op {
	case p.And, p.Or:
		for _, id := range w.code.Args[i.A:i.B] {
			v, err := w.Predicate(id, from)
			if err != nil {
				return 0, err
			}
			if v == (i.Op == p.Or) {
				return value.Bool(v), nil
			}
		}
		return value.Bool(i.Op == p.And), nil
	case p.Not:
		v, err := w.Predicate(i.A, from)
		return value.Bool(!v), err
	case p.Boolean:
		v, err := w.expr(i.A, from)
		return value.Bool(v.Boolean()), err
	case p.Literal:
		return i.Value, nil
	case p.Current:
		return from[i.A], nil
	case p.Candidate:
		if !w.set[i.A] {
			return 0, w.fail(id, "unassigned variable "+w.code.Variables[i.A])
		}
		return w.row[i.A], nil
	}
	x, err := w.expr(i.A, from)
	if err != nil {
		return 0, err
	}
	y, err := w.expr(i.B, from)
	if err != nil {
		return 0, err
	}
	if i.Op == p.Equal {
		if !x.SameType(y) {
			return 0, w.fail(id, "incompatible equality operands")
		}
		return value.Bool(x == y), nil
	}
	a, ok := x.Int()
	b, ok2 := y.Int()
	if !ok || !ok2 {
		return 0, w.fail(id, "expected integer operands")
	}
	switch i.Op {
	case p.Add:
		v, ok := value.Integer(a + b)
		if !ok {
			return 0, &source.Error{Kind: "unsupported", Message: "unsupported:integer range", Location: w.code.Locations[id]}
		}
		return v, nil
	case p.Mod:
		if b <= 0 {
			return 0, w.fail(id, "expected positive modulus")
		}
		n := a % b
		if n < 0 {
			n += b
		}
		v, _ := value.Integer(n)
		return v, nil
	case p.Less:
		return value.Bool(a < b), nil
	case p.LessEqual:
		return value.Bool(a <= b), nil
	case p.Greater:
		return value.Bool(a > b), nil
	case p.GreaterEqual:
		return value.Bool(a >= b), nil
	default:
		panic("invalid expression opcode")
	}
}

func (w *Worker) Predicate(id int, row state.View) (bool, error) {
	v, err := w.expr(id, row)
	if err != nil {
		return false, err
	}
	if !v.Boolean() {
		return false, w.fail(id, "expected Boolean predicate")
	}
	return v == value.True, nil
}

func (w *Worker) Initial(ctx context.Context, emit state.Emit) error {
	return w.run(ctx, w.code.Init, state.Initial, nil, emit)
}

func (w *Worker) Next(ctx context.Context, from state.View, emit state.Emit) error {
	return w.run(ctx, w.code.Next, 1, from, emit)
}

func (w *Worker) rollback(n int) {
	for _, slot := range w.undo[n:] {
		w.set[slot] = false
	}
	w.undo = w.undo[:n]
}

func (w *Worker) run(ctx context.Context, pc int, action state.ActionID, from state.View, emit state.Emit) error {
	defer w.rollback(0)
	w.choices = w.choices[:0]
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		i := w.code.Flow[pc]
		pc++
		switch i.Op {
		case p.Split:
			w.choices = append(w.choices, choice{i.A, len(w.undo), action})
		case p.Jump:
			pc = i.A
		case p.Mark:
			action = state.ActionID(i.A)
		case p.Bind:
			v, err := w.expr(i.B, from)
			if err != nil {
				return err
			}
			if w.set[i.A] {
				if !w.row[i.A].SameType(v) {
					return w.fail(i.B, "incompatible assignment")
				}
				if w.row[i.A] != v {
					goto resume
				}
			} else {
				w.undo = append(w.undo, i.A)
				w.set[i.A] = true
				w.row[i.A] = v
			}
		case p.Guard:
			ok, err := w.Predicate(i.B, from)
			if err != nil {
				return err
			}
			if !ok {
				goto resume
			}
		case p.Emit:
			if len(w.undo) != len(w.set) {
				for j, assigned := range w.set {
					if !assigned {
						name := w.code.Variables[j]
						return &source.Error{Kind: "incomplete-assignment", Property: name, Message: fmt.Sprintf("missing assignment for %s", name), Location: w.code.Steps[action].At}
					}
				}
			}
			if err := emit(action, w.row); err != nil {
				return err
			}
			goto resume
		default:
			panic("invalid action opcode")
		}
		continue
	resume:
		// A failed guard or completed branch resumes the nearest pending alternative.
		if len(w.choices) == 0 {
			return nil
		}
		j := len(w.choices) - 1
		ch := w.choices[j]
		w.choices = w.choices[:j]
		w.rollback(ch.undo)
		pc, action = ch.pc, ch.action
	}
}
