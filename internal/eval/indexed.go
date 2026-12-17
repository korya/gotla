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

// Share the domain with recursive calls, never the value returned for a
// key. The body can read the current state, capture locals or emit output.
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
	// Ordinary call sites have their own slots. Only a self-reference
	// can re-enter the same body before the caller has returned.
	if f.Recursive {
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
	return w.get(f.Body, from)
}

// PrepareFunctions retains only complete tables. A bad unused key does
// not invalidate a later lookup. Keep output emitted before the failure
// and propagate cancellation and output failures to the caller.
func (w *Worker) PrepareFunctions() error {
	for _, id := range w.code.Precompute {
		if err := w.tryTable(id); err != nil {
			if e, ok := err.(*source.Error); !ok || (e.Kind != "evaluation" && e.Kind != "unsupported") {
				return err
			}
		}
	}
	return nil
}

func (w *Worker) tryTable(id int) (err error) {
	defer catch(&err)
	defer w.Pool.Reset(w.Pool.Mark())
	w.checkNow()
	w.get(id, nil)
	return nil
}
