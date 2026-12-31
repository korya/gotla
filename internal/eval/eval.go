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

// bindings is allocated only for operators with locals or cached constants.
type bindings struct {
	temporalScratch []value.Word
	fixed           []value.Word
	ready           []bool
	partial         []bool // small constant tables that failed to materialize
	finite          []bool // independent of materialized constant values
	depth           int
	domains         []keyDomain
	frames          []value.Word
	flags           []bool
	locals          []value.Word
	saved           []bool
	tempSlots       [32]int
	argumentSaves   uint64 // shared with ENABLED probes that can force lazy arguments
}
type Worker struct {
	boundShapes []*p.Shape // origin of the first live assignment in this frame
	firstBind   int        // instruction that assigned slot zero in the current row
	reads       uint8
	stages      map[int]*Worker
	registers   map[int64]value.Word
	stats       *runStats
	postSaved   []int // assignment depth plus one, zero when uncached
	postValues  []value.Word
	probe       *Worker
	fair        *changeProbe
	reduce      bool
	probing     bool
	enabling    bool
	untilPoll   uint8
	exec        *execution
	*bindings
	post      bool
	Context   context.Context
	Sampled   bool // A constant check demanded a random element.
	Pool      *value.Pool
	Print     func(value.Word) error
	PrintPair func(value.Word, value.Word) error
	after     state.Target
	choices   []choice
	code      *p.Program
	row       state.View
	set       []bool
	undo      []int
}

func New(code *p.Program) *Worker {
	n := len(code.Variables)
	w := &Worker{code: code, Context: context.Background(), row: make(state.View, n), set: make([]bool, n), undo: make([]int, 0, n)}
	if code.Comparisons != nil {
		w.boundShapes = make([]*p.Shape, n)
	}
	if code.Fixed > 0 || code.Locals > 0 || len(code.Frames) > 0 {
		w.bindings = &bindings{}
	}
	if code.Fixed > 0 {
		w.fixed = make([]value.Word, code.Fixed)
		w.ready = make([]bool, code.Fixed)
	}
	if code.Locals > 0 {
		w.locals = make([]value.Word, code.Locals)
		w.saved = make([]bool, code.Locals)
	}
	if code.PostArgs {
		w.postSaved = make([]int, code.Locals)
		w.postValues = make([]value.Word, code.Locals)
	}
	if code.Composite {
		w.Pool = &value.Pool{Strings: code.Strings}
		if code.Rendering != nil {
			w.Pool.Track(code.Rendering.Ranks, w.Context)
		}
	}
	return w
}

func (w *Worker) fail(id int, msg string) error {
	return &source.Error{Kind: "evaluation", Message: msg, Location: w.code.Locations[id]}
}

func (w *Worker) expr(id int, from state.View) (value.Word, error) {
again:
	i := &w.code.Code[id]
	if i.Op == p.Forward {
		id = i.A
		i = &w.code.Code[id]
	}
	switch i.Op {
	case p.Conditional:
		id = w.selectedArm(id, *i, from)
		goto again
	case p.Scope:
		if w.exec != nil && w.exec.plan.ScopeInputs != nil && !w.post {
			if q, ok := w.exec.plan.ScopeInputs[id]; ok {
				return w.trackedScalar(id, *i, from, q), nil
			}
		}
		w.resetArguments(*i)
		id = int(i.Value)
		goto again
	case p.Apply:
		if i.Path != p.Generic && w.exec != nil {
			return w.fastApply(id, *i, from)
		}
	case p.Equal, p.NotEqual:
		if i.Path != p.Generic && w.exec != nil {
			ok, err := w.fastEqual(id, *i, from)
			return value.Bool(ok), err
		}
	case p.Contains:
		if i.Value != 0 && w.exec != nil && w.exec.plan.DirectSets {
			x, err := w.expr(i.A, from)
			if err == nil && w.code.Mixed(id) && value.KindOf(x) == value.Mapping {
				return value.Bool(w.testMember(id, x, w.origin(i.A), i.B, from)), nil
			}
			return value.Bool(i.Value&(1<<x) != 0), err
		}
	case p.Record, p.Function, p.IndexCall, p.Choose, p.Filter:
		if w.exec != nil && i.ObjectSlot != 0 && !w.post && (w.bindings == nil || w.depth == 0) {
			return w.object(id, *i, from), nil
		}
		if i.Op == p.Filter && w.exec != nil && w.exec.plan.FilterInputs != nil && !w.post && w.bindings != nil && w.depth == 0 && w.Pool != nil {
			if inputs, ok := w.exec.plan.FilterInputs[id]; ok {
				if w.exec.tracked != nil {
					return w.trackedFilter(id, *i, from, inputs), nil
				}
				return w.cachedFilter(id, *i, from, inputs), nil
			}
		}
	case p.And, p.Or:
		for _, id := range w.code.Args[i.A:i.B] {
			v, err := w.test(id, from)
			if err != nil {
				return 0, err
			}
			if v == (i.Op == p.Or) {
				return value.Bool(v), nil
			}
		}
		return value.Bool(i.Op == p.And), nil
	case p.Not:
		v, err := w.test(i.A, from)
		return value.Bool(!v), err
	case p.Boolean:
		v, err := w.expr(i.A, from)
		return value.Bool(v.Boolean()), err
	case p.Local:
		return w.locals[i.A], nil
	case p.Save:
		if w.post || i.Value == 1 {
			if w.postSaved[i.A] == 0 {
				prev := w.post
				w.post = true
				v, err := w.expr(i.B, from)
				w.post = prev
				if err != nil {
					return 0, err
				}
				w.postSaved[i.A], w.postValues[i.A] = len(w.undo)+1, v
				w.noteSave(i.A, v)
			}
			return w.postValues[i.A], nil
		}
		if !w.saved[i.A] {
			v, err := w.expr(i.B, from)
			if err != nil {
				return 0, err
			}
			w.locals[i.A], w.saved[i.A] = v, true
			w.noteSave(i.A, v)
		}
		return w.locals[i.A], nil
	case p.Fixed:
		if !w.ready[i.B] {
			v, err := w.expr(i.A, from)
			if err != nil {
				return 0, err
			}
			if w.Pool != nil {
				v = w.retain(id, v)
			}
			w.fixed[i.B] = v
			w.ready[i.B] = true
		}
		return w.fixed[i.B], nil
	case p.Literal:
		return i.Value, nil
	case p.After:
		if !w.after.Present() {
			return 0, w.fail(id, "no successor")
		}
		return w.destination(i.A), nil
	case p.Current:
		if w.post {
			if w.after.Present() {
				return w.destination(i.A), nil
			}
			if !w.set[i.A] {
				if w.enabling {
					return 0, w.unknown(id)
				}
				return 0, w.fail(id, "unassigned variable "+w.code.Variables[i.A])
			}
			return w.row[i.A], nil
		}
		if from == nil {
			return 0, w.fail(id, "no current state")
		}
		return w.current(from, i.A), nil
	case p.Candidate:
		if !w.set[i.A] {
			if w.enabling {
				return 0, w.unknown(id)
			}
			return 0, w.fail(id, "unassigned variable "+w.code.Variables[i.A])
		}
		return w.row[i.A], nil
	}
	if i.Op >= p.Local {
		return w.complex(id, *i, from), nil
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
		if w.code.Mixed(id) {
			return value.Bool(w.compare(id, x, y)), nil
		}
		w.normalizeComparison(x, y)
		if !compatible(x, y) {
			return 0, w.fail(id, "incompatible equality operands")
		}
		return value.Bool(w.equal(x, y)), nil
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

func (w *Worker) Initial(ctx context.Context, emit state.Emit) error {
	if w.code.ConstantsOnly {
		return ctx.Err()
	}
	return w.run(ctx, w.code.Init, state.Initial, nil, emit)
}

func (w *Worker) Next(ctx context.Context, from state.View, emit state.Emit) error {
	if w.beginSource(from) {
		defer w.endSource()
	}
	return w.run(ctx, w.code.Next, 1, from, emit)
}

func (w *Worker) rollback(n int) {
	// Primed arguments evaluated beneath the choice point belong to the
	// discarded candidate. Keep values saved before entering the choice.
	if w.code.PostArgs && n < len(w.undo) {
		for slot, depth := range w.postSaved {
			if depth > n+1 {
				w.postSaved[slot] = 0
			}
		}
	}
	for _, slot := range w.undo[n:] {
		w.set[slot] = false
	}
	w.undo = w.undo[:n]
}

func (w *Worker) run(ctx context.Context, pc int, action state.ActionID, from state.View, emit state.Emit) (err error) {
	w.Context = ctx
	w.untilPoll = 0
	defer catch(&err)
	if w.Pool != nil {
		// An enabledness probe can borrow an orbit image from the caller.
		defer w.Pool.Reset(w.Pool.Mark())
	}

	defer w.rollback(0)
	w.choices = w.choices[:0]
	return w.walk(pc, action, from, emit)
}

// Each bounded existential resumes the continuation with its own choice
// stack boundary. A failed guard cannot consume the caller's alternatives.
func (w *Worker) walk(pc int, action state.ActionID, from state.View, emit state.Emit) error {
	base := len(w.choices)
	ctx := w.Context
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		i := w.code.Flow[pc]
		pc++
		switch i.Op {
		case p.Reset:
			w.resetArguments(i)
		case p.Branch:
			ok, e := w.test(i.B, from)
			if e != nil {
				return e
			}
			if !ok {
				pc = i.A
			}
		case p.Compose:
			if err := w.compose(pc, i, action, from, emit); err != nil {
				return err
			}
			goto resume
		case p.Each:
			if w.boundShapes != nil {
				if slot := w.code.Comparisons.Flow[pc-1].Membership - 1; slot >= 0 && w.set[slot] {
					domain := w.code.Bounds[i.A].Domain
					if p.MayCompare(w.boundShapes[slot], w.origin(domain).Member()) {
						if !w.testMember(domain, w.row[slot], w.boundShapes[slot], domain, from) {
							goto resume
						}
						pc++ // skip the paired Bind
						continue
					}
				}
			}
			if w.reduce && !w.post && !w.enabling && action != state.Initial {
				if bind := w.exec.plan.Witnesses[pc-1]; bind != 0 {
					if err := w.quantifiedAction(w.code.Bounds[i.A], pc, bind, action, from, emit); err != nil {
						return err
					}
					goto resume
				}
			}
			if w.exec != nil && w.exec.plan.SubsetGuards != nil && action != state.Initial &&
				!w.post && !w.enabling && w.exec.plan.SubsetGuards[pc-1] {
				if err := w.guardedSubsets(w.code.Bounds[i.A], pc, action, from, emit); err != nil {
					return err
				}
				goto resume
			}
			if action == state.Initial && w.code.FiniteFilters != nil {
				if handled, err := w.initialRecords(i.A, pc, emit); handled {
					return err
				}
			}
			undo := len(w.undo)
			var stop error
			w.iterate(i.A, from, nil, false, func(_ value.Word) bool {
				if stop = w.walk(pc, action, from, emit); stop != nil {
					return false
				}
				w.rollback(undo)
				return true
			})
			if stop != nil {
				return stop
			}
			goto resume
		case p.Split:
			// A hit proves the indexed equality. A missing key,
			// unexpected label or type error must follow the ordinary path.
			if w.exec != nil && w.exec.plan.Actions != nil && from != nil && !w.post && !w.enabling {
				if table, ok := w.exec.plan.Actions[pc-1]; ok {
					label, found := w.current(from, table.Variable), true
					if table.Slot != p.ScalarAction {
						label, found = w.Pool.Lookup(label, w.locals[table.Slot])
					}
					if target, hit := table.Targets[label]; found && hit {
						if table.Slot == p.ScalarAction {
							// Execute the original Mark so traces retain the selected label.
							pc = target
							continue
						}
						// The arm starts with Reset and the exact Guard
						// proved by the lookup. Preserve the argument scope.
						w.resetArguments(w.code.Flow[target])
						pc = target + 2
						continue
					}
				}
			}
			w.choices = append(w.choices, choice{i.A, len(w.undo), action})
		case p.Jump:
			pc = i.A
		case p.Mark:
			action = state.ActionID(i.A)
		case p.Bind:
			if i.A == 0 {
				w.firstBind = pc - 1
			}
			// Copy direct reads such as UNCHANGED. Repeated assignments
			// still check equality and enabledness still tracks reads.
			if x := w.code.Code[i.B]; x.Op == p.Current && from != nil && !w.post && !w.enabling && !w.set[i.A] {
				w.row[i.A] = w.current(from, x.A)
				if w.boundShapes != nil {
					w.boundShapes[i.A] = w.origin(i.B)
				}
				w.set[i.A] = true
				w.undo = append(w.undo, i.A)
				continue
			}
			v, err := w.expr(i.B, from)
			if err != nil {
				return err
			}
			if w.set[i.A] {
				if w.boundShapes != nil && p.MayCompare(w.boundShapes[i.A], w.origin(i.B)) {
					x, y := w.row[i.A], v
					l, r := w.boundShapes[i.A], w.origin(i.B)
					if !w.enabling && w.code.Comparisons.Flow[pc-1].Unchanged {
						x, y = y, x
						l, r = r, l
					}
					if !w.directional(i.B, x, y, l, r, 0) {
						goto resume
					}
					continue
				}
				w.normalizeComparison(w.row[i.A], v)
				if !compatible(w.row[i.A], v) {
					return w.fail(i.B, "incompatible assignment")
				}
				if !w.equal(w.row[i.A], v) {
					goto resume
				}
			} else {
				w.undo = append(w.undo, i.A)
				w.set[i.A] = true
				w.row[i.A] = v
				if w.boundShapes != nil {
					w.boundShapes[i.A] = w.origin(i.B)
				}
			}
		case p.Guard:
			ok, err := w.test(i.B, from)
			if err != nil {
				return err
			}
			if !ok {
				goto resume
			}
		case p.Emit, p.TestEnabled:
			if i.Op == p.Emit && len(w.undo) != len(w.set) {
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
		if len(w.choices) == base {
			return nil
		}
		j := len(w.choices) - 1
		ch := w.choices[j]
		w.choices = w.choices[:j]
		w.rollback(ch.undo)
		pc, action = ch.pc, ch.action
	}
}

func (w *Worker) selectedArm(id int, i p.Instr, from state.View) int {
	args := w.code.Args[i.A:i.B]
	for len(args) > 1 {
		if w.yes(args[0], from) {
			return args[1]
		}
		args = args[2:]
	}
	if len(args) == 0 {
		w.bad(id, "no matching CASE arm")
	}
	return args[0]
}
