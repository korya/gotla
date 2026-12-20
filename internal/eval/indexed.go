package eval

import (
	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

func (w *Worker) lookup(id int, table, key value.Word) value.Word {
	y, ok := w.Pool.Lookup(table, key)
	if !ok {
		w.bad(id, "key outside function domain")
	}
	return y
}

type keyDomain struct {
	frame int
	elementDomain
}

// A worker borrows results only while one outer application is on the
// stack. The domain stack position identifies that invocation. Nested
// functions and separate calls can see different states or captured locals.
type recursiveMemo struct {
	owner   int // one-based domain stack position, zero when inactive
	entries [32]recursiveResult
}

type recursiveResult struct {
	key, result value.Word
	depth       int // zero means vacant
}

func (m *recursiveMemo) reset() { *m = recursiveMemo{} }

func (w *Worker) indexed(id int, i p.Instr, from state.View) value.Word {
	f := &w.code.Indexed[i.A]
	if f.Local != 0 && !w.post {
		if w.saved[f.Local-1] {
			return w.lookup(id, w.locals[f.Local-1], w.get(i.B, from))
		}
		w.saved[f.Local] = true
	}
	if f.Table != 0 {
		slot := w.code.Code[f.Table].B
		if w.ready[slot] {
			return w.lookup(id, w.fixed[slot], w.get(i.B, from))
		}
	}
	if f.Recursive {
		w.checkNow()
		if w.depth >= 256 {
			w.unsupported(id, "recursion depth")
		}
	} else {
		w.poll()
	}
	if w.exec != nil && w.exec.plan.Identity != nil && w.exec.plan.Identity[i.A] {
		domain := w.prepareDomainElement(id, w.code.Bounds[f.Groups[0]].Domain, from)
		key := w.get(i.B, from)
		if !domain.contains(w, key) {
			w.bad(id, "key outside function domain")
		}
		return key
	}
	base := len(w.domains)
	start := base - len(f.Groups)
	if start < 0 || w.domains[start].frame != i.A {
		start = base
		defer func() { w.domains = w.domains[:base] }()
		for _, group := range f.Groups {
			d := w.prepareDomainElement(id, w.code.Bounds[group].Domain, from)
			w.domains = append(w.domains, keyDomain{i.A, d})
		}
	}
	key := w.get(i.B, from)
	var entry *recursiveResult
	// Ordinary call sites have their own slots. Only a self-reference
	// can re-enter the same body before the caller has returned.
	if f.Recursive {
		if w.exec != nil && w.exec.recursion != nil && !w.post && !w.probing {
			memo := w.exec.recursion
			if w.depth == 0 && w.exec.plan.RecursiveMemo[i.A] {
				memo.owner = start + 1
				defer memo.reset()
			} else if memo.owner == start+1 {
				entry = &memo.entries[(key>>2)%value.Word(len(memo.entries))]
				// A deeper call might hit the recursion limit even though
				// the same key succeeded earlier at a shallower depth.
				if entry.depth >= w.depth && entry.key == key {
					return entry.result
				}
			}
		}
		mark := w.enter(f.Frame)
		defer w.leave(f.Frame, mark)
	}
	width := f.Width
	var tuple []value.Word
	if width > 1 {
		tuple = w.seq(id, key)
		if len(tuple) != 2*width {
			w.bad(id, "function key arity mismatch")
		}
	}
	pos := 0
	for j, g := range f.Groups {
		b := w.code.Bounds[g]
		for _, slot := range b.Slots {
			item := key
			if width > 1 {
				item = tuple[2*pos+1]
			}
			pos++
			if !w.domains[start+j].contains(w, item) {
				w.bad(id, "key outside function domain")
			}
			if b.Tuple {
				a := w.seq(id, item)
				if len(a) != 2*len(b.Slots) {
					w.bad(id, "tuple arity mismatch")
				}
				for k, dest := range b.Slots {
					w.locals[dest] = a[2*k+1]
				}
				break
			}
			w.locals[slot] = item
		}
	}
	result := w.get(f.Body, from)
	if entry != nil {
		*entry = recursiveResult{key, result, w.depth - 1}
	}
	return result
}

// PrepareFunctions retains only complete tables. A bad unused key does
// not invalidate a later lookup. Keep output emitted before the failure
// and propagate cancellation and output failures to the caller.
func (w *Worker) PrepareFunctions() error {
	for _, id := range w.code.Precompute {
		if err := w.tryTable(id); err != nil {
			if !tableFailure(err) {
				return err
			}
		}
	}
	return nil
}

func (w *Worker) tryTable(id int) (err error) {
	defer catch(&err)
	defer w.Pool.Reset(w.Pool.Mark())
	if w.exec != nil && w.exec.active {
		// The attempt releases its scratch before the predicate ends.
		w.exec.active = false
		defer func() { w.exec.active = true }()
	}
	w.checkNow()
	w.get(id, nil)
	return nil
}

// Only complete tables can populate a fixed slot. A partial function
// falls back to a checked application without retrying the whole table.
func (w *Worker) constantLookup(id int, i p.Instr, from state.View) (value.Word, error) {
	table := w.code.Code[i.A]
	if w.partial == nil || !w.partial[table.B] {
		if err := w.tryTable(i.A); err == nil {
			return w.lookup(id, w.fixed[table.B], w.get(i.B, from)), nil
		} else if !tableFailure(err) {
			return 0, err
		}
		if w.partial == nil {
			w.partial = make([]bool, w.code.Fixed)
		}
		w.partial[table.B] = true
	}
	fn := w.code.Code[table.A]
	b := w.code.Bounds[w.code.Args[fn.A]]
	d := w.prepareDomainElement(id, b.Domain, from)
	key := w.get(i.B, from)
	if !d.contains(w, key) {
		w.bad(id, "key outside function domain")
	}
	w.locals[b.Slots[0]] = key
	return w.expr(w.code.Args[fn.B-1], from)
}

func tableFailure(err error) bool {
	e, ok := err.(*source.Error)
	return ok && (e.Kind == "evaluation" || e.Kind == "unsupported")
}
