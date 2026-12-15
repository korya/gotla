package eval

import (
	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

// All mutable state belongs to one worker, including lookup hints. The
// plan and the program it describes can be shared by independent workers.
type execution struct {
	plan      *p.Plan
	functions []value.Word
	active    bool
	hints     *[64]int
	calls     map[callKey]value.Word
}

func NewPlanned(plan *p.Plan) *Worker {
	w := New(plan.Program)
	if !plan.Program.Composite && plan.Program.Locals == 0 {
		return w
	}
	w.exec = &execution{plan: plan}
	if plan.Slots > 0 {
		w.exec.functions = make([]value.Word, plan.Slots+1)
	}
	if plan.Fields {
		w.exec.hints = new([64]int)
	}
	return w
}

func (e *execution) endPredicate() {
	e.active = false
	clear(e.functions)
}

// A successful function construction always returns a nonzero mapping.
// Borrow its handle only until the enclosing predicate resets scratch.
func (w *Worker) function(id int, i p.Instr, from state.View) value.Word {
	e := w.exec
	if e != nil && e.active && !w.post {
		if slot := e.plan.Functions[id]; slot != 0 {
			if x := e.functions[slot]; x != 0 {
				w.poll()
				return x
			}
			x := w.quantify(id, i, from)
			e.functions[slot] = x
			return x
		}
	}
	return w.quantify(id, i, from)
}

// The same instruction can see unrelated record shapes. A hint never
// establishes a match without checking both the bounds and the actual key.
func (w *Worker) field(id int, i p.Instr) value.Word {
	v := w.locals[i.A]
	if value.KindOf(v) == value.Mapping {
		a := w.Pool.Items(v)
		hint := &w.exec.hints[id%len(w.exec.hints)]
		if j := *hint; j < len(a) && a[j] == i.Value {
			return a[j+1]
		}
		for j := 0; j < len(a); j += 2 {
			if a[j] == i.Value {
				*hint = j
				return a[j+1]
			}
		}
	}
	w.bad(id, "key outside function domain")
	return 0
}

// A site fixes the body and arity. The map compares all tagged arguments.
type callKey struct {
	site int
	args [4]value.Word
}

const maxCalls = 2048

// Do not promote an unbounded graph of temporary values into the pool.
// Cap each entry at twelve scalar words, excluding the fixed-size key.
func (w *Worker) cacheable(x value.Word) bool {
	if value.KindOf(x) < value.Set {
		return true
	}
	items := w.Pool.Items(x)
	if len(items) > 12 {
		return false
	}
	for _, v := range items {
		if value.KindOf(v) >= value.Set {
			return false
		}
	}
	return true
}

// available never evaluates an argument. In particular, a cache miss cannot
// force an unused expression that would fail or produce an event.
func (w *Worker) available(id int) (value.Word, bool) {
	for range 16 {
		i := w.code.Code[id]
		if i.Effect {
			break
		}
		switch i.Op {
		case p.Literal:
			return i.Value, true
		case p.Local:
			return w.locals[i.A], true
		case p.Fixed:
			return w.fixed[i.B], w.ready[i.B]
		case p.Save:
			if i.Value != 0 {
				return 0, false
			}
			if w.saved[i.A] {
				return w.locals[i.A], true
			}
			id = i.B
		default:
			return 0, false
		}
	}
	return 0, false
}

func (w *Worker) call(id int, i p.Instr, from state.View) value.Word {
	if w.post || w.depth != 0 {
		return w.scope(i, from)
	}
	e := w.exec
	key := callKey{site: id}
	for j, arg := range e.plan.Calls[id] {
		v, ok := w.available(arg)
		if !ok || value.KindOf(v) >= value.Set {
			return w.scope(i, from)
		}
		key.args[j] = v
	}
	if x, ok := e.calls[key]; ok {
		w.poll()
		return x
	}
	x := w.scope(i, from)
	if len(e.calls) < maxCalls && w.cacheable(x) {
		if e.calls == nil {
			e.calls = make(map[callKey]value.Word)
		}
		if value.KindOf(x) >= value.Set {
			x = w.Pool.Keep(x)
		}
		e.calls[key] = x
	}
	return x
}

func (w *Worker) scope(i p.Instr, from state.View) value.Word {
	clear(w.saved[i.A:i.B])
	if w.code.PostArgs {
		clear(w.postSaved[i.A:i.B])
	}
	return w.get(int(i.Value), from)
}
