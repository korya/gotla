package eval

import (
	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

// Only checked evaluator failures unwind through nested comprehensions.
// A programming error must remain visible to the caller.
type fault struct{ err error }

func catch(err *error) {
	if v := recover(); v != nil {
		if e, ok := v.(fault); ok {
			*err = e.err
		} else {
			panic(v)
		}
	}
}
func (w *Worker) bad(id int, msg string) { panic(fault{w.fail(id, msg)}) }
func (w *Worker) unsupported(id int, msg string) {
	panic(fault{&source.Error{Kind: "unsupported", Message: "unsupported:" + msg, Location: w.code.Locations[id]}})
}

// Limit the work between context reads by poll count. Keep mandatory
// checks on action steps, recursive entry and model output independent.
const pollInterval = 32

func (w *Worker) poll() {
	if w.untilPoll > 0 {
		w.untilPoll--
		return
	}
	w.untilPoll = pollInterval - 1
	w.checkNow()
}

func (w *Worker) checkNow() {
	if err := w.Context.Err(); err != nil {
		panic(fault{err})
	}
}
func (w *Worker) get(id int, from state.View) value.Word {
	x, e := w.expr(id, from)
	if e != nil {
		panic(fault{e})
	}
	return x
}
func (w *Worker) yes(id int, from state.View) bool {
	ok, e := w.test(id, from)
	if e != nil {
		panic(fault{e})
	}
	return ok
}
func compatible(a, b value.Word) bool {
	return a.SameType(b) || value.KindOf(a) == value.Atom || value.KindOf(b) == value.Atom
}
func (w *Worker) equal(a, b value.Word) bool { return a == b || w.Pool != nil && w.Pool.Equal(a, b) }
func (w *Worker) Predicate(id int, from state.View) (bool, error) {
	if w.exec != nil {
		memo := w.exec.plan.InvariantMemo
		if memo != nil && memo.Expr == id && from != nil && !w.after.Present() && !w.post && w.Pool != nil {
			return w.memoizedInvariant(id, from, memo.Variable)
		}
	}
	return w.predicate(id, from)
}

func (w *Worker) predicate(id int, from state.View) (ok bool, err error) {
	defer catch(&err)
	w.untilPoll = 0
	if w.Pool != nil {
		defer w.Pool.Reset(w.Pool.Mark())
	}
	if w.exec != nil && len(w.exec.functions) > 0 {
		w.exec.active = true
		defer w.exec.endPredicate()
	}
	return w.test(id, from)
}
func (w *Worker) Pair(id int, from, to state.View) (bool, error) {
	return w.pair(id, from, state.BorrowTarget(to, nil))
}

func (w *Worker) pair(id int, from state.View, to state.Target) (bool, error) {
	previous := w.post
	w.after = to
	ok, err := w.Predicate(id, from)
	// A fault can unwind a lazy primed argument before it restores post.
	w.post = previous
	w.after = state.Target{}
	if w.exec != nil {
		clear(w.exec.pairChoices)
	}
	return ok, err
}
func (w *Worker) integer(id int, x value.Word) int64 {
	n, ok := x.Int()
	if !ok {
		w.bad(id, "expected integer")
	}
	return n
}
func (w *Worker) number(id int, n int64) value.Word {
	x, ok := value.Integer(n)
	if !ok {
		w.unsupported(id, "integer range")
	}
	return x
}
func (w *Worker) items(id int, v value.Word, k value.Kind) []value.Word {
	if value.KindOf(v) != k {
		w.bad(id, "invalid collection operand")
	}
	return w.Pool.Items(v)
}
func (w *Worker) seq(id int, v value.Word) []value.Word {
	if !w.Pool.Sequence(v) {
		w.bad(id, "expected sequence")
	}
	return w.Pool.Items(v)
}

// Recursive calls share instructions, but the caller owns its bound slots
// until the callee returns. Evaluate actuals before installing a new frame.
func (w *Worker) recursive(id int, args []int, from state.View) value.Word {
	w.checkNow()
	if w.depth >= 256 {
		w.unsupported(id, "recursion depth")
	}
	f := w.code.Frames[args[0]]
	base := w.enter(f)
	defer w.leave(f, base)
	values := make([]value.Word, len(args)-1)
	for j, a := range args[1:] {
		values[j] = w.get(a, from)
	}
	copy(w.locals[f.First:], values)
	for j := range values {
		w.saved[f.First+j] = true
	}
	return w.get(f.Body, from)
}
func (w *Worker) enter(f p.Frame) int {
	base := len(w.frames)
	w.depth++
	w.frames = append(w.frames, w.locals[f.First:f.End]...)
	w.flags = append(w.flags, w.saved[f.First:f.End]...)
	return base
}
func (w *Worker) leave(f p.Frame, base int) {
	copy(w.locals[f.First:f.End], w.frames[base:])
	copy(w.saved[f.First:f.End], w.flags[base:])
	w.frames, w.flags = w.frames[:base], w.flags[:base]
	w.depth--
}

// ViewKey borrows scratch space until the store interns the projection.
func (w *Worker) ViewKey(row state.View) (key value.Word, err error) {
	defer catch(&err)
	return w.get(w.code.ComputedView.Expr, row), nil
}
