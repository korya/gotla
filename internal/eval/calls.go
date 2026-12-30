package eval

import (
	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

type unarySite struct{ def, arg int }

type memoTable [512]memoEntry

type memoEntry struct {
	def      int
	arg, out value.Word
}

// A site fixes the body and arity. The map compares all tagged arguments.
type callKey struct {
	site int
	args [4]value.Word
}

const maxCalls = 2048
const maxCallWords = 12

// Do not promote an unbounded graph of temporary values into the pool.
// Cap each entry at twelve scalar words, excluding the fixed-size key.
func (w *Worker) cacheable(x value.Word) bool {
	if value.KindOf(x) < value.Set {
		return true
	}
	if w.code.Rendering != nil && (value.KindOf(x) != value.Set || !x.Temporary() || w.Pool.Form(x) != value.Plain || w.Pool.Unknown(x)) {
		return false
	}
	items := w.Pool.Items(x)
	if len(items) > maxCallWords {
		return false
	}
	for _, v := range items {
		if value.KindOf(v) >= value.Set {
			return false
		}
	}
	return true
}

// A fresh set must stay distinct from other equal occurrences. Sharing a
// canonical word can skip a nested ordering check in Pool.Enumeration.
// Keep the payload private and return the original on the first evaluation.
func (w *Worker) storeCall(x value.Word) (stored, result value.Word) {
	if value.KindOf(x) < value.Set {
		return x, x
	}
	stored = w.Pool.Keep(x)
	if w.code.Rendering != nil {
		return stored, x
	}
	return stored, stored
}

func (w *Worker) reuseCall(x value.Word) value.Word {
	w.poll()
	if w.code.Rendering != nil && value.KindOf(x) == value.Set {
		return w.copyCall(value.Set, w.Pool.Items(x))
	}
	return x
}

func (w *Worker) copyCall(kind value.Kind, src []value.Word) value.Word {
	out, items := w.Pool.Alloc(kind, len(src))
	copy(items, src)
	return out
}

// Rollback can recycle a retained word. Validate before any key probes,
// including probes of nested calls.
func (e *execution) resetCalls(pool *value.Pool) {
	if e.fast != nil {
		clear(e.fast[:])
	}
	if e.recursive != nil {
		clear(e.recursive[:])
	}
	if e.overflow != nil {
		clear(e.overflow[:])
	}
	clear(e.calls)
	e.callPool, e.callRevision = pool, pool.Revision()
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

// A collision only changes the lookup path. Both the identity and
// the complete tagged argument must match before reusing a result.
func (table *memoTable) slot(def int, x value.Word) (*memoEntry, bool) {
	j := ((uint64(x)*0x9e3779b97f4a7c15)>>55 + uint64(def)*37) & 511
	slot := &table[j]
	return slot, slot.def == def && slot.arg == x
}

func (e *execution) unarySlot(def int, x value.Word) (*memoEntry, bool) {
	return e.fast.slot(def, x)
}

// A completed, closed helper depends on its argument, not the caller's
// depth. Keep recursive keys out of the ordinary fallback map. A walk
// over many distinct arguments could otherwise exhaust its capacity.
func (w *Worker) recursiveCall(id int, i p.Instr, from state.View) value.Word {
	e := w.exec
	args := e.plan.Calls[id]
	if len(args) != 1 {
		return w.scope(i, from)
	}
	x, ready := w.peek(args[0], from, 16, false)
	if !ready || value.KindOf(x) >= value.Set {
		return w.scope(i, from)
	}
	if e.recursive == nil {
		e.recursive = new(memoTable)
	}
	site := id + 1 // Zero marks a vacant slot.
	slot, hit := e.recursive.slot(site, x)
	if hit {
		return w.reuseCall(slot.out)
	}
	if slot.def != 0 {
		return w.overflowCall(site, x, i, from)
	}
	return w.fillCall(slot, site, x, i, from)
}

func (w *Worker) fillCall(slot *memoEntry, identity int, x value.Word, i p.Instr, from state.View) value.Word {
	y := w.scope(i, from)
	// An inner call may have filled the slot while evaluating the body.
	if slot.def == 0 && w.cacheable(y) {
		stored, result := w.storeCall(y)
		*slot = memoEntry{identity, x, stored}
		return result
	}
	return y
}

func (w *Worker) call(id int, i p.Instr, from state.View) value.Word {
	if w.post {
		return w.scope(i, from)
	}
	e := w.exec
	if w.code.Rendering != nil && (e.callPool != w.Pool || e.callRevision != w.Pool.Revision()) {
		e.resetCalls(w.Pool)
	}
	if w.depth != 0 {
		return w.recursiveCall(id, i, from)
	}
	if site, ok := e.unary[id]; ok {
		x, ready := w.peek(site.arg, from, 16, true)
		if !ready || value.KindOf(x) >= value.Set {
			return w.scope(i, from)
		}
		slot, hit := e.unarySlot(site.def, x)
		if hit {
			return w.reuseCall(slot.out)
		}
		if slot.def == 0 {
			return w.fillCall(slot, site.def, x, i, from)
		}
		return w.remember(callKey{site: -site.def, args: [4]value.Word{x}}, i, from)
	}
	key, ok := w.scalarKey(id)
	if !ok {
		return w.scope(i, from)
	}
	return w.remember(key, i, from)
}

// A composite argument could carry comparison order or tuple provenance
// that is absent from its canonical representation.
func (w *Worker) scalarKey(id int) (callKey, bool) {
	key := callKey{site: id}
	for j, arg := range w.exec.plan.Calls[id] {
		v, ok := w.available(arg)
		if !ok || value.KindOf(v) >= value.Set {
			return callKey{}, false
		}
		key.args[j] = v
	}
	return key, true
}

func (w *Worker) remember(key callKey, i p.Instr, from state.View) value.Word {
	e := w.exec
	if x, ok := e.calls[key]; ok {
		return w.reuseCall(x)
	}
	x := w.scope(i, from)
	if len(e.calls) < maxCalls && w.cacheable(x) {
		if e.calls == nil {
			e.calls = make(map[callKey]value.Word)
		}
		e.calls[key], x = w.storeCall(x)
	}
	return x
}

func (w *Worker) resetArguments(i p.Instr) {
	clear(w.saved[i.A:i.B])
	if w.code.PostArgs {
		clear(w.postSaved[i.A:i.B])
	}
}

func (w *Worker) scope(i p.Instr, from state.View) value.Word {
	w.resetArguments(i)
	return w.get(int(i.Value), from)
}

// Only read materialized values. An unavailable argument or missing key
// falls through to ordinary demand-driven evaluation.
func (w *Worker) peek(id int, from state.View, left int, calls bool) (value.Word, bool) {
	for ; left > 0; left-- {
		i := w.code.Code[id]
		if i.Effect {
			return 0, false
		}
		switch i.Op {
		case p.Literal:
			return i.Value, true
		case p.Current:
			if from == nil {
				return 0, false
			}
			return w.current(from, i.A), true
		case p.Local:
			return w.locals[i.A], true
		case p.Fixed:
			return w.fixed[i.B], w.ready[i.B]
		case p.Forward:
			id = i.A
		case p.Save:
			if i.Value != 0 {
				return 0, false
			}
			if w.saved[i.A] {
				return w.locals[i.A], true
			}
			id = i.B
		case p.CachedCall:
			// Only call arguments may follow a warm unary entry. Never
			// evaluate a miss: the outer body may ignore this argument.
			if !calls {
				return 0, false
			}
			site, ok := w.exec.unary[id]
			if !ok {
				return 0, false
			}
			x, ready := w.peek(site.arg, from, left-1, calls)
			if !ready || value.KindOf(x) >= value.Set {
				return 0, false
			}
			slot, hit := w.exec.unarySlot(site.def, x)
			if !hit || w.code.Rendering != nil && value.KindOf(slot.out) >= value.Set {
				return 0, false
			}
			return slot.out, true
		case p.Field:
			return w.Pool.Lookup(w.locals[i.A], i.Value)
		case p.Apply:
			v, ok := w.peek(i.A, from, left-1, calls)
			if !ok {
				return 0, false
			}
			k, ok := w.peek(i.B, from, left-1, calls)
			if !ok {
				return 0, false
			}
			return w.Pool.Lookup(v, k)
		default:
			return 0, false
		}
	}
	return 0, false
}
