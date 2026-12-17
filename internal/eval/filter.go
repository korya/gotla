package eval

import (
	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

// For a pure filter over [D -> R] or UNION {[D -> R] : i \in S},
// enumerate one mapping at a time. Rejected mappings are scratch. The
// final set restores canonical ordering and removes overlapping results.
func (w *Worker) filterSpaces(id int, filter p.Instr, from state.View) (value.Word, bool) {
	b := w.code.Bounds[w.code.Args[filter.A]]
	if b.Tuple || len(b.Slots) != 1 {
		return 0, false
	}
	code := w.code.Code
	scope := code[b.Domain]
	space := b.Domain
	switch scope.Op {
	case p.Scope, p.CachedCall:
		space = int(scope.Value)
	case p.Forward:
		space = scope.A
	}
	group := -1
	if union := code[space]; union.Op == p.BigUnion {
		image := code[union.A]
		if image.Op != p.Image || image.B-image.A != 2 {
			return 0, false
		}
		group, space = w.code.Args[image.A], w.code.Args[image.A+1]
	}
	f := code[space]
	if f.Op != p.FunctionSpace {
		return 0, false
	}
	if scope.Op == p.Scope || scope.Op == p.CachedCall {
		w.resetArguments(scope)
	}
	slot, body := b.Slots[0], w.code.Args[filter.B-1]
	var out []value.Word
	remaining, retained, spaces := maxElements, maxElements, maxElements
	scan := func(value.Word) bool {
		if spaces == 0 {
			w.unsupported(id, "collection size")
		}
		spaces--
		keys := w.items(space, w.get(f.A, from), value.Set)
		values := w.items(space, w.get(f.B, from), value.Set)
		if len(keys) > 256 {
			w.unsupported(space, "function space size")
		}
		size := 1
		for range keys {
			if len(values) == 0 {
				return true
			}
			if size > remaining/len(values) {
				w.unsupported(space, "function space size")
			}
			size *= len(values)
		}
		if size > remaining {
			w.unsupported(space, "function space size")
		}
		remaining -= size
		for rank := range size {
			w.poll()
			mark := w.Pool.Mark()
			v, words := w.Pool.Alloc(value.Mapping, 2*len(keys))
			for j := len(keys) - 1; j >= 0; j-- {
				words[j*2], words[j*2+1] = keys[j], values[rank%len(values)]
				rank /= len(values)
			}
			w.locals[slot] = v
			if w.matches(body, slot, from) {
				retained -= max(1, len(keys))
				if retained < 0 {
					w.unsupported(id, "collection size")
				}
				out = append(out, v)
			} else {
				w.recycle(mark, slot)
			}
		}
		return true
	}
	if group < 0 {
		scan(0)
	} else {
		w.iterate(group, from, nil, false, scan)
	}
	return w.Pool.Set(out), true
}
