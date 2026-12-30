package eval

import (
	"iter"
	"slices"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

// Bound materialization separately from the number of admitted states.
const maxElements = 1 << 20

// Infinite domains are handled during lowering. Check the argument even
// for constructors whose full enumeration would exceed collection limits.
func (w *Worker) checkFinite(call, id int, from state.View) {
	w.poll()
	i := w.code.Code[id]
	switch i.Op {
	case p.Fixed:
		// A shared constant may occur on both sides of nested products.
		// Remember successful checks without storing a value for the set.
		if w.finite == nil {
			w.finite = make([]bool, w.code.Fixed)
		}
		if !w.finite[i.B] {
			w.checkFinite(call, i.A, from)
			w.finite[i.B] = true
		}
	case p.Range:
		w.integer(id, w.get(i.A, from))
		w.integer(id, w.get(i.B, from))
	case p.Power:
		w.checkFinite(call, i.A, from)
	case p.FunctionSpace, p.Product:
		w.checkFinite(call, i.A, from)
		w.checkFinite(call, i.B, from)
	case p.Cartesian:
		for _, arg := range w.code.Args[i.A:i.B] {
			w.checkFinite(call, arg, from)
		}
	case p.RecordSpace:
		for j := i.A + 1; j < i.B; j += 2 {
			w.checkFinite(call, w.code.Args[j], from)
		}
	default:
		// Pinned TLC treats tuples, records and finite functions as finite.
		if k := value.KindOf(w.get(id, from)); k != value.Set && k != value.Mapping {
			w.bad(call, "invalid IsFiniteSet argument")
		}
	}
}

func (w *Worker) has(set []value.Word, x value.Word) bool {
	if w.code.Rendering != nil && value.KindOf(x) >= value.Set {
		// Equality during membership can normalize a shared record.
		for _, v := range set {
			w.poll()
			w.normalizeComparison(x, v)
			if w.equal(x, v) {
				return true
			}
		}
		return false
	}
	if len(set) < 12 {
		for _, v := range set {
			if w.equal(x, v) {
				return true
			}
		}
		return false
	}
	_, ok := slices.BinarySearchFunc(set, x, w.Pool.Compare)
	return ok
}

func (w *Worker) subset(xs []value.Word, id int, from state.View) bool {
	// A named powerset is still a membership test. Validate its operand
	// even for an empty candidate, without forcing the cached set value.
	if ref := w.code.Code[id]; ref.Op == p.Fixed && !ref.Effect && w.code.Code[ref.A].Op == p.Power {
		w.checkFinite(id, id, from)
		id = ref.A
	}
	// Probe spaces structurally. Constructing [D -> R] would allocate
	// |R|^|D| mappings just to check one value.
	switch w.code.Code[id].Op {
	case p.Product, p.Cartesian:
		return w.productMembers(id, xs, from)
	case p.FunctionSpace, p.RecordSpace, p.Power, p.Union:
		if !w.code.Code[id].Effect {
			for _, x := range xs {
				if !w.member(x, id, from) {
					return false
				}
			}
			return true
		}
	}
	set := w.items(id, w.get(id, from), value.Set)
	for _, x := range xs {
		if !w.has(set, x) {
			return false
		}
	}
	return true
}
func (w *Worker) member(x value.Word, id int, from state.View) bool {
	i := w.code.Code[id]
	if i.Effect && (i.Op == p.Power || i.Op == p.FunctionSpace || i.Op == p.RecordSpace) {
		return w.has(w.items(id, w.get(id, from), value.Set), x)
	}
	if i.Op == p.Set && i.B-i.A <= 8 && w.exec != nil && w.exec.plan.DirectSets {
		// The source order also governs errors and effects after a match.
		found := false
		for _, arg := range w.code.Args[i.A:i.B] {
			if w.equal(x, w.get(arg, from)) {
				found = true
			}
		}
		return found
	}
	if w.code.FiniteFilters != nil && (i.Op == p.Filter || i.Op == p.Fixed) {
		if result, ok := w.filteredMember(x, id, from); ok {
			return result
		}
	}
	switch i.Op {
	case p.Range:
		lo := w.integer(id, w.get(i.A, from))
		hi := w.integer(id, w.get(i.B, from))
		n, ok := x.Int()
		return ok && lo <= n && n <= hi
	case p.Filter:
		// A candidate for a filtered powerset already supplies the binding.
		// Keep the normal enumeration order for effectful expressions.
		if !i.Effect && i.B-i.A == 2 {
			args := w.code.Args[i.A:i.B]
			b := w.code.Bounds[args[0]]
			if !b.Tuple && len(b.Slots) == 1 && w.code.Code[b.Domain].Op == p.Power {
				w.checkFinite(id, b.Domain, from)
				if !w.member(x, b.Domain, from) {
					return false
				}
				w.locals[b.Slots[0]] = x
				return w.yes(args[1], from)
			}
		}
	case p.Power:
		return value.KindOf(x) == value.Set && w.subset(w.Pool.Items(x), i.A, from)
	case p.FunctionSpace:
		return w.functionMember(x, id, i.A, i.B, from)
	case p.RecordSpace:
		if value.KindOf(x) != value.Mapping || len(w.Pool.Items(x)) != i.B-i.A {
			return false
		}
		for j := i.A; j < i.B; j += 2 {
			v, ok := w.Pool.Lookup(x, w.get(w.code.Args[j], from))
			if !ok || !w.member(v, w.code.Args[j+1], from) {
				return false
			}
		}
		return true
	case p.Union:
		if !w.code.Code[id].Effect {
			return w.member(x, i.A, from) || w.member(x, i.B, from)
		}
	case p.Product, p.Cartesian:
		return w.productMembers(id, []value.Word{x}, from)
	}
	set := w.get(id, from)
	if value.KindOf(x) == value.Mapping {
		if member, known := w.Pool.RelationMember(set, x); known {
			return member
		}
	}
	return w.has(w.items(id, set, value.Set), x)
}
func (w *Worker) setExpr(id int, i p.Instr, from state.View) value.Word {
	pool := w.Pool
	set := func(idx int) []value.Word { return w.items(id, w.get(idx, from), value.Set) }
	var small [12]value.Word
	out := small[:0]
	switch i.Op {
	case p.Range:
		lo := w.integer(id, w.get(i.A, from))
		hi := w.integer(id, w.get(i.B, from))
		if hi-lo >= maxElements {
			w.unsupported(id, "collection size")
		}
		x, a := pool.Alloc(value.Set, int(max(0, hi-lo+1)))
		for j := range a {
			if j%256 == 0 {
				w.poll()
			}
			a[j] = w.number(id, lo+int64(j))
		}
		return pool.MarkForm(x, value.Interval, nil)
	case p.BigUnion:
		for _, v := range set(i.A) {
			w.poll()
			a := w.items(id, v, value.Set)
			if len(out)+len(a) > maxElements {
				w.unsupported(id, "collection size")
			}
			out = append(out, a...)
		}
	case p.Union, p.Intersect, p.Difference:
		if w.code.Mixed(id) {
			return w.enumeration(id, w.combinedLookup(id, i, from).items)
		}
		a, b := set(i.A), set(i.B)
		if i.Op == p.Union && len(a)+len(b) > maxElements {
			w.unsupported(id, "collection size")
		}
		if i.Op == p.Union {
			return pool.Union(a, b)
		} else {
			for _, x := range a {
				if w.has(b, x) == (i.Op == p.Intersect) {
					out = append(out, x)
				}
			}
		}
	case p.Cartesian:
		return w.cartesian(id, w.code.Args[i.A:i.B], from)
	case p.Product:
		a, b := set(i.A), set(i.B)
		if w.exec != nil && w.exec.tracked != nil && (!scalarFactor(a) || !scalarFactor(b)) {
			w.exec.tracked.compositeProducts++
		}
		if len(a) > 0 && len(b) > maxElements/len(a) {
			w.unsupported(id, "collection size")
		}
		for _, x := range a {
			for _, y := range b {
				w.poll()
				out = append(out, pool.Tuple([]value.Word{x, y}))
			}
		}
	case p.Power:
		return w.power(id, set(i.A))
	case p.FunctionSpace, p.RecordSpace:
		var keys []value.Word
		var smallDomains [4][]value.Word
		domains := smallDomains[:0]
		if i.Op == p.FunctionSpace {
			keys = set(i.A)
			vals := set(i.B)
			if len(keys) > 256 {
				w.unsupported(id, "function space size")
			}
			for range keys {
				domains = append(domains, vals)
			}
		} else {
			for j := i.A; j < i.B; j += 2 {
				keys = append(keys, w.get(w.code.Args[j], from))
				domains = append(domains, set(w.code.Args[j+1]))
			}
		}
		size := 1
		for _, dom := range domains {
			if len(dom) == 0 {
				return pool.Set(nil)
			}
			if size > maxElements/len(dom)/max(1, len(keys)) {
				w.unsupported(id, "function space size")
			}
			size *= len(dom)
		}
		buf := make([]value.Word, 2*len(keys))
		for n := range size {
			w.poll()
			rank := n
			for j, k := range keys {
				a := domains[j]
				buf[2*j], buf[2*j+1] = k, a[rank%len(a)]
				rank /= len(a)
			}
			f := value.Function
			if i.Op == p.RecordSpace {
				f = value.Record
			}
			out = append(out, pool.MarkForm(w.mapping(id, buf), f, buf))
		}
	default:
		panic("invalid expression opcode")
	}
	return pool.Set(out)
}

const maxPowerBase = 18

// A canonical set orders elements by cardinality, then lexicographically.
// Generate the index combinations in that order. Each subset is already
// sorted, so neither the subsets nor the powerset need another sort.
func (w *Worker) subsets(id int, a []value.Word, first, last int) iter.Seq[value.Word] {
	if len(a) > maxPowerBase {
		w.unsupported(id, "powerset size")
	}
	return func(yield func(value.Word) bool) {
		var positions [maxPowerBase]int
		for size := first; size <= min(last, len(a)); size++ {
			for j := range size {
				positions[j] = j
			}
			for {
				w.poll()
				v, items := w.Pool.Alloc(value.Set, size)
				for j := range items {
					items[j] = a[positions[j]]
				}
				if !yield(v) {
					return
				}
				j := size - 1
				for j >= 0 && positions[j] == len(a)-size+j {
					j--
				}
				if j < 0 {
					break
				}
				positions[j]++
				for k := j + 1; k < size; k++ {
					positions[k] = positions[k-1] + 1
				}
			}
		}
	}
}

func (w *Worker) power(id int, a []value.Word) value.Word {
	if len(a) > maxPowerBase {
		w.unsupported(id, "powerset size")
	}
	result, out := w.Pool.Alloc(value.Set, 1<<len(a))
	for v := range w.subsets(id, a, 0, len(a)) {
		out[0] = v
		out = out[1:]
	}
	return result
}

func (w *Worker) functionMember(x value.Word, id, domain, values int, from state.View) bool {
	if value.KindOf(x) != value.Mapping {
		return false
	}
	a := w.Pool.Items(x)
	keys := w.items(id, w.get(domain, from), value.Set)
	if len(a) != len(keys)*2 {
		return false
	}
	for j, k := range keys {
		if !w.equal(a[2*j], k) || !w.member(a[2*j+1], values, from) {
			return false
		}
	}
	return true
}
