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
	if f, ok := w.code.FiniteFilters[id]; ok && f.Ordered {
		if set, handled := w.orderedSpace(id, f, from); handled {
			return set, true
		}
	}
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
	if scope.Op == p.Power {
		if v, ok := w.cardinalityFilter(id, filter, b, scope, from); ok {
			return v, true
		}
		// Stream pure filters in the same order as a materialized
		// powerset. Only passing subsets must survive the predicate.
		a := w.items(id, w.get(scope.A, from), value.Set)
		slot, body := b.Slots[0], w.code.Args[filter.B-1]
		var out []value.Word
		mark := w.markBody()
		for v := range w.subsets(id, a, 0, len(a)) {
			w.locals[slot] = v
			if w.matches(body, slot, from) {
				out = append(out, v)
			} else {
				w.recycle(mark, slot)
			}
			mark = w.markBody()
		}
		result, items := w.Pool.Alloc(value.Set, len(out))
		copy(items, out)
		return result, true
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
			mark := w.markBody()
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

// {E \in SUBSET (SUBSET S) : \A e \in E : Cardinality(e) = k}
// equals the powerset of the k-element subsets of S. Only move this
// total predicate across the binder. Other predicates may have effects,
// depend on E or fail on individual elements.
func (w *Worker) cardinalityFilter(id int, filter p.Instr, outer p.Bound, power p.Instr, from state.View) (value.Word, bool) {
	code, args := w.code.Code, w.code.Args
	all := code[args[filter.B-1]]
	if code[power.A].Op != p.Power || all.Op != p.ForAll || all.B-all.A != 2 {
		return 0, false
	}
	inner := w.code.Bounds[args[all.A]]
	source := code[inner.Domain]
	test := code[args[all.A+1]]
	if inner.Tuple || len(inner.Slots) != 1 || source.Op != p.Local || source.A != outer.Slots[0] || test.Op != p.Equal {
		return 0, false
	}
	size, expected := code[test.A], code[test.B]
	if size.Op != p.Size || expected.Op != p.Literal || code[size.A].Op != p.Local || code[size.A].A != inner.Slots[0] {
		return 0, false
	}
	k, ok := expected.Value.Int()
	if !ok {
		return 0, false
	}
	var allowed []value.Word
	for _, item := range w.items(id, w.get(power.A, from), value.Set) {
		w.poll()
		if int64(len(w.Pool.Items(item))) == k {
			allowed = append(allowed, item)
		}
	}
	return w.power(id, allowed), true
}
