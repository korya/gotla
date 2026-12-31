package eval

import (
	"slices"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

// Bound values are local slots, never state variables. Returning false
// short-circuits every outer domain without generating additional choices.
// Only a constructor or a selector needs a tuple key for shared variables.
func (w *Worker) iterate(g int, from state.View, budget *temporalBudget, needKey bool, visit func(value.Word) bool) bool {
	return w.iterateDomain(g, from, budget, needKey, false, visit)
}

func (w *Worker) iterateDomain(g int, from state.View, budget *temporalBudget, needKey, probe bool, visit func(value.Word) bool) bool {
	b := w.code.Bounds[g]
	// Iterate a range directly so a witness or state limit can stop an
	// otherwise very large finite enumeration at its first few elements.
	if r := w.code.Code[b.Domain]; r.Op == p.Range && !b.Tuple && len(b.Slots) == 1 {
		lo := w.integer(b.Domain, w.get(r.A, from))
		hi := w.integer(b.Domain, w.get(r.B, from))
		for i := lo; i <= hi; i++ {
			w.poll()
			if budget != nil {
				budget.charge(1)
			}
			v, _ := value.Integer(i)
			w.locals[b.Slots[0]] = v
			if !visit(v) {
				return false
			}
		}
		return true
	}
	domain := w.get(b.Domain, from)
	items := w.items(b.Domain, domain, value.Set)
	if w.code.Rendering != nil && w.code.Rendering.Ordered {
		var err error
		items, err = w.Pool.Enumeration(items)
		w.renderError(b.Domain, err)
	} else {
		items = w.orderedDomain(g, items, probe)
	}
	if b.Tuple || len(b.Slots) == 1 {
		for _, v := range items {
			w.poll()
			if budget != nil {
				budget.charge(len(b.Slots))
			}
			if b.Tuple {
				a := w.seq(b.Domain, v)
				if len(a) != len(b.Slots)*2 {
					w.bad(b.Domain, "tuple arity mismatch")
				}
				for j, k := range b.Slots {
					w.locals[k] = a[2*j+1]
				}
			} else {
				w.locals[b.Slots[0]] = v
			}
			if !visit(v) {
				return false
			}
		}
		return true
	}
	var tuple []value.Word
	if needKey {
		tuple = make([]value.Word, len(b.Slots))
	}
	var next func(int) bool
	next = func(j int) bool {
		if j == len(b.Slots) {
			if tuple == nil {
				return visit(0)
			}
			return visit(w.Pool.Tuple(tuple))
		}
		for _, v := range items {
			w.poll()
			if budget != nil {
				budget.charge(1)
			}
			if tuple != nil {
				tuple[j] = v
			}
			w.locals[b.Slots[j]] = v
			if !next(j + 1) {
				return false
			}
		}
		return true
	}
	return next(0)
}
func (w *Worker) quantify(id int, i p.Instr, from state.View) value.Word {
	groups := w.code.Args[i.A : i.B-1]
	body := w.code.Args[i.B-1]
	if i.Op == p.Function && w.exec != nil && len(groups) == 1 && w.simpleBounds(groups) {
		b := w.code.Bounds[groups[0]]
		items := w.items(b.Domain, w.get(b.Domain, from), value.Set)
		// The domain is already sorted and unique. Fill the final mapping
		// directly. Evaluate up to the size limit so earlier errors still win.
		x, a := w.Pool.Alloc(value.Mapping, 2*min(len(items), maxElements/2))
		for j, k := range items {
			w.poll()
			if j == maxElements/2 {
				w.unsupported(id, "collection size")
			}
			w.locals[b.Slots[0]] = k
			a[2*j], a[2*j+1] = k, w.get(body, from)
		}
		return x
	}
	var keys []value.Word
	var small [12]value.Word
	out := small[:0]
	if len(groups) > 1 && i.Op == p.Function {
		keys = make([]value.Word, len(groups))
	}
	var chosen value.Word
	needKey := i.Op == p.Function || i.Op == p.Choose || i.Op == p.Filter
	test := i.Op == p.ForAll || i.Op == p.Exists
	var visit func(int, value.Word) bool
	visit = func(j int, key value.Word) bool {
		if j < len(groups) {
			group := groups[j]
			slots := w.code.Bounds[group].Slots
			// Only the innermost selector returns a key from its input.
			// An outer iteration must keep any nested domain that owns it.
			selector := j+1 == len(groups) && (i.Op == p.Choose || i.Op == p.Filter)
			recycle := (test || selector) && len(slots) > 0
			return w.iterate(group, from, nil, needKey, func(k value.Word) bool {
				if keys != nil {
					keys[j] = k
				}
				if !recycle {
					return visit(j+1, k)
				}
				mark := w.markBody()
				more := visit(j+1, k)
				w.recycle(mark, slots[0])
				return more
			})
		}
		if len(out) >= maxElements {
			w.unsupported(id, "collection size")
		}
		switch i.Op {
		case p.ForAll:
			return w.yes(body, from)
		case p.Exists:
			return !w.yes(body, from)
		case p.Choose:
			if w.yes(body, from) {
				chosen = key
				return false
			}
		case p.Image:
			out = append(out, w.get(body, from))
		case p.Filter:
			if w.yes(body, from) {
				out = append(out, key)
			}
		case p.Function:
			if keys != nil {
				key = w.Pool.Tuple(keys)
			}
			out = append(out, key, w.get(body, from))
		}
		return true
	}
	complete := visit(0, 0)
	switch i.Op {
	case p.ForAll:
		return value.Bool(complete)
	case p.Exists:
		return value.Bool(!complete)
	case p.Choose:
		if complete {
			w.bad(id, "CHOOSE has no witness")
		}
		return chosen
	case p.Function:
		return w.Pool.MarkForm(w.mapping(id, out), value.Function, nil)
	}
	if w.code.Mixed(id) {
		return w.enumeration(id, out)
	}
	return w.Pool.Set(out)
}

type pair struct{ key, val value.Word }

func (w *Worker) mapping(id int, words []value.Word) value.Word {
	// Most constructors already enumerate keys in canonical order.
	sorted := true
	for j := 2; j < len(words); j += 2 {
		if w.Pool.Compare(words[j-2], words[j]) >= 0 {
			sorted = false
			break
		}
	}
	x, out := w.Pool.Alloc(value.Mapping, len(words))
	if sorted {
		copy(out, words)
		return x
	}
	pairs := make([]pair, len(words)/2)
	for j := range pairs {
		pairs[j] = pair{words[2*j], words[2*j+1]}
	}
	slices.SortFunc(pairs, func(a, b pair) int { return w.Pool.Compare(a.key, b.key) })
	for j, e := range pairs {
		if j > 0 && w.equal(e.key, pairs[j-1].key) {
			w.bad(id, "duplicate key")
		}
		out[j*2], out[j*2+1] = e.key, e.val
	}
	return x
}

// The compiler nests consecutive EXCEPT clauses. Each path therefore
// reads the updated base and binds @ only for its own replacement.
func (w *Worker) update(id int, args []int, from state.View) value.Word {
	base := w.get(args[0], from)
	slot, expr := args[len(args)-2], args[len(args)-1]
	if len(args) == 4 {
		a := w.items(id, base, value.Mapping)
		key := w.get(args[1], from)
		for j := 0; j < len(a); j += 2 {
			if w.equal(a[j], key) {
				w.locals[slot] = a[j+1]
				v := w.get(expr, from)
				if v == a[j+1] && !w.Pool.Tracking() {
					return base
				}
				return w.Pool.WithValue(base, j+1, v)
			}
		}
		return base
	}
	var replace func(value.Word, []int) value.Word
	replace = func(x value.Word, path []int) value.Word {
		if len(path) == 0 {
			w.locals[slot] = x
			return w.get(expr, from)
		}
		a := w.items(id, x, value.Mapping)
		key := w.get(path[0], from)
		for j := 0; j < len(a); j += 2 {
			if w.equal(a[j], key) {
				y, out := w.Pool.Alloc(value.Mapping, len(a))
				copy(out, a)
				out[j+1] = replace(a[j+1], path[1:])
				return w.Pool.Updated(y, x)
			}
		}
		return x
	}
	return replace(base, args[1:len(args)-2])
}

// Both mappings have sorted unique keys. On a collision @@ uses the left
// value, including when the operands are records or sequences.
func (w *Worker) override(id int, left, right value.Word) value.Word {
	a, b := w.items(id, left, value.Mapping), w.items(id, right, value.Mapping)
	if len(a) == 0 && !w.Pool.Tracking() {
		return right
	}
	if len(b) == 0 && !w.Pool.Tracking() {
		return left
	}
	if len(a)+len(b) > 2*maxElements {
		w.unsupported(id, "function size")
	}
	v, out := w.Pool.Alloc(value.Mapping, len(a)+len(b))
	n := 0
	for len(a) > 0 && len(b) > 0 {
		w.poll()
		cmp := w.Pool.Compare(a[0], b[0])
		if cmp <= 0 {
			out[n], out[n+1] = a[0], a[1]
			a = a[2:]
		} else {
			out[n], out[n+1] = b[0], b[1]
		}
		if cmp >= 0 {
			b = b[2:]
		}
		n += 2
	}
	n += copy(out[n:], a)
	n += copy(out[n:], b)
	return w.Pool.OverrideForm(w.Pool.FinishMapping(v, n/2), left, right)
}
