package eval

import (
	"cmp"
	"slices"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

// A prepared lookup is borrowed for one expression, never a pool key.
// A fresh enumeration retains source order. Normalization reverses the
// operands of comparison and can make a binary search order-dependent.
type lookup struct {
	items []value.Word
	elem  *p.Shape
	order p.SetOrder
}

func (w *Worker) origin(id int) *p.Shape {
	if w.code.Comparisons == nil {
		return nil
	}
	return w.code.Comparisons.Code[id]
}

func (w *Worker) prepare(id int, from state.View) lookup {
	i := w.code.Code[id]
	s := w.origin(id)
	l := lookup{elem: s.Member()}
	if s != nil {
		l.order = s.Order
	}
	switch i.Op {
	case p.Forward:
		return w.prepare(i.A, from)
	case p.Scope, p.CachedCall:
		w.resetArguments(i)
		return w.prepare(int(i.Value), from)
	case p.Conditional:
		return w.prepare(w.selectedArm(id, i, from), from)
	case p.Set:
		args := w.code.Args[i.A:i.B]
		if len(args) > maxElements {
			w.unsupported(id, "collection size")
		}
		_, l.items = w.Pool.Alloc(value.Set, len(args))
		for j, k := range args {
			w.poll()
			l.items[j] = w.get(k, from)
		}
		if l.order == p.Normalized {
			l.items = w.Pool.Items(w.enumeration(id, l.items))
		}
	case p.Image:
		// Use one traversal for ordinary and planned lookup. In particular,
		// never evaluate the body again to recover order from a sorted set.
		l.items = w.imageValues(id, i, from)
		if l.order == p.Normalized {
			l.items = w.Pool.Items(w.enumeration(id, l.items))
		}
	case p.Union, p.Intersect, p.Difference:
		return w.combinedLookup(id, i, from)
	default:
		return w.materialized(id, w.items(id, w.get(id, from), value.Set))
	}
	return l
}

func (w *Worker) materialized(id int, items []value.Word) lookup {
	s := w.origin(id)
	l := lookup{items: items, elem: s.Member()}
	// Materialization through a lazy local may have erased source order.
	if s != nil && (s.Order != p.Fresh || len(items) <= 1) {
		l.order = s.Order
	}
	return l
}

func (w *Worker) imageValues(id int, i p.Instr, from state.View) []value.Word {
	groups := w.code.Args[i.A : i.B-1]
	body := w.code.Args[i.B-1]
	var out []value.Word
	var visit func(int) bool
	visit = func(j int) bool {
		if j == len(groups) {
			if len(out) >= maxElements {
				w.unsupported(id, "collection size")
			}
			out = append(out, w.get(body, from))
			return true
		}
		return w.iterateDomain(groups[j], from, nil, false, true, func(value.Word) bool { return visit(j + 1) })
	}
	visit(0)
	return out
}

func (w *Worker) combinedLookup(id int, i p.Instr, from state.View) lookup {
	a, b := w.prepare(i.A, from), w.prepare(i.B, from)
	if i.Op == p.Union {
		if len(a.items) == 0 {
			return b
		}
		if len(a.items)+len(b.items) > maxElements {
			w.unsupported(id, "collection size")
		}
		result := lookup{elem: w.origin(id).Member(), order: p.Fresh, items: append([]value.Word(nil), a.items...)}
		for _, v := range w.normalize(i.B, b) {
			w.poll()
			if !w.probeSet(id, a, v, b.elem) {
				result.items = append(result.items, v)
			}
		}
		return result
	}
	out := lookup{elem: a.elem, order: a.order}
	for _, v := range a.items {
		w.poll()
		if w.probeSet(id, b, v, a.elem) == (i.Op == p.Intersect) {
			out.items = append(out.items, v)
		}
	}
	return out
}

// An unknown origin is relevant only if the values actually cross the
// text/mapping boundary. Most dynamic sets contain ordinary scalar values.
func (w *Worker) crosses(x, y value.Word, depth int) bool {
	a, b := value.KindOf(x), value.KindOf(y)
	if a != value.Mapping || b != value.Mapping {
		return a == value.Text && b == value.Mapping || b == value.Text && a == value.Mapping
	}
	if x == y || !w.Pool.Sequence(x) || !w.Pool.Sequence(y) {
		return false
	}
	xs, ys := w.Pool.Items(x), w.Pool.Items(y)
	if len(xs) != len(ys) {
		return false
	}
	if depth >= 256 {
		return true
	}
	for j := 1; j < len(xs); j += 2 {
		w.poll()
		if w.crosses(xs[j], ys[j], depth+1) {
			return true
		}
		if !w.equal(xs[j], ys[j]) {
			return false
		}
	}
	return false
}

func (w *Worker) probeSet(id int, l lookup, x value.Word, probe *p.Shape) bool {
	if l.order == p.Fresh {
		for _, item := range l.items {
			w.poll()
			if w.directional(id, item, x, l.elem, probe, 0) {
				return true
			}
		}
		return false
	}
	// The pool orders by kind before comparing payloads. A scalar
	// probe cannot cross kinds in a set without mappings.
	if len(l.items) == 0 {
		return false
	}
	if k := value.KindOf(x); k != value.Mapping && (k != value.Text || value.KindOf(l.items[len(l.items)-1]) < value.Mapping) {
		return w.has(l.items, x)
	}
	if len(l.items) == 1 && l.order == p.Normalized {
		return w.directional(id, x, l.items[0], probe, l.elem, 0)
	}
	if l.order == p.Normalized && value.KindOf(l.items[0]) == value.Text &&
		value.KindOf(l.items[len(l.items)-1]) == value.Text && probe.IsTuple() && w.Pool.Sequence(x) {
		return w.searchText(id, l.items, x)
	}
	for _, item := range l.items {
		w.poll()
		if w.crosses(x, item, 0) {
			w.unsupported(id, "mixed set lookup order")
		}
	}
	return w.has(l.items, x)
}

func (w *Worker) textRank(id int, s string) int {
	if w.code.Comparisons != nil {
		if rank, ok := w.code.Comparisons.Ranks[s]; ok {
			return rank
		}
	}
	w.unsupported(id, "mixed set lookup order")
	return 0
}

// Sort a private copy only. The canonical slice remains in pool order.
// Check all ranks before the first visit, including any short-circuit.
func (w *Worker) sortText(id int, words []value.Word) {
	for _, x := range words {
		w.poll()
		w.textRank(id, w.Pool.Strings[x>>2])
	}
	ranks := w.code.Comparisons.Ranks
	slices.SortFunc(words, func(a, b value.Word) int {
		w.poll()
		return cmp.Compare(ranks[w.Pool.Strings[a>>2]], ranks[w.Pool.Strings[b>>2]])
	})
}

// Images and choices can observe string order without a ToString call.
// They must use the same order in the interpreter and the planned scan.
func (w *Worker) orderedDomain(group int, items []value.Word, probe bool) []value.Word {
	f := w.code.Comparisons
	if f == nil || len(f.Ordered) == 0 || f.Ordered[group] == p.PoolOrder || len(items) < 2 {
		return items
	}
	// Pure images need no ranks when every result is materialized.
	// A mixed pair that could depend on insertion order is checked below
	// in normalizedItems, before choosing a survivor.
	if !probe && f.Ordered[group] == p.ProbeOrder && f.Ranks == nil {
		return items
	}
	id := w.code.Bounds[group].Domain
	first, last := value.KindOf(items[0]), value.KindOf(items[len(items)-1])
	if first != value.Text || last != value.Text {
		if first <= value.Text && last >= value.Text {
			w.unsupported(id, "mixed set lookup order")
		}
		if last >= value.Set {
			budget := maxElements
			for _, x := range items[1:] {
				w.checkTextOrder(id, items[0], x, 0, &budget)
			}
		}
		return items
	}
	out := slices.Clone(items)
	w.sortText(id, out)
	return out
}

// Equal record keys and constant tags, for example, cannot distinguish
// two witnesses. Decline varying nested strings instead of using lexical
// order. Bound comparisons even when subvalues share a large DAG.
func (w *Worker) checkTextOrder(id int, a, b value.Word, depth int, budget *int) {
	w.poll()
	*budget--
	if depth > 256 || *budget < 0 {
		w.unsupported(id, "mixed set lookup order")
	}
	if a == b {
		return
	}
	ka, kb := value.KindOf(a), value.KindOf(b)
	if ka == value.Text || kb == value.Text {
		w.unsupported(id, "mixed set lookup order")
	}
	if ka < value.Set && kb < value.Set {
		return
	}
	var left, right []value.Word
	if ka >= value.Set {
		left = w.Pool.Items(a)
	}
	if kb >= value.Set {
		right = w.Pool.Items(b)
	}
	for j := range max(len(left), len(right)) {
		var x, y value.Word
		if j < len(left) {
			x = left[j]
		}
		if j < len(right) {
			y = right[j]
		}
		w.checkTextOrder(id, x, y, depth+1, budget)
	}
}

// TLC's ValueVec.search takes the upper midpoint and compares the probe
// on the left. The set is sorted by whole string tokens but the tuple
// compares length and individual character tokens. A linear scan or a
// conventional lower-bound search can therefore give a different verdict.
func (w *Worker) searchText(id int, items []value.Word, tuple value.Word) bool {
	var local [8]value.Word
	ordered := append(local[:0], items...)
	w.sortText(id, ordered)
	parts := w.Pool.Items(tuple)
	lo, hi := 0, len(ordered)
	for lo < hi {
		mid := (lo + hi) / 2
		text := w.Pool.Strings[ordered[mid]>>2]
		d := cmp.Compare(len(parts)/2, len(text))
		if d == 0 {
			for j := 1; j < len(parts); j += 2 {
				w.poll()
				if value.KindOf(parts[j]) != value.Text {
					w.unsupported(id, "mixed set lookup order")
				}
				a, b := w.Pool.Strings[parts[j]>>2], text[:1]
				if a != b {
					d = cmp.Compare(w.textRank(id, a), w.textRank(id, b))
					break
				}
				text = text[1:]
			}
		}
		if d == 0 {
			return true
		}
		if d < 0 {
			hi = mid
		} else {
			lo = mid + 1
		}
	}
	return false
}

// Normalization is different from a membership probe. TLC compares the
// incoming value against an earlier element and keeps the first on a tie.
// For larger mixed domains the ordering of TLC's interned strings matters.
func (w *Worker) enumeration(id int, items []value.Word) value.Word {
	return w.Pool.Set(w.normalizedItems(id, lookup{items: items, elem: w.origin(id).Member()}))
}
func (w *Worker) normalize(id int, l lookup) []value.Word {
	if l.order == p.Normalized {
		return l.items
	}
	return w.Pool.Items(w.Pool.Set(w.normalizedItems(id, l)))
}
func (w *Worker) normalizedItems(id int, l lookup) []value.Word {
	xs := l.items
	if len(xs) < 2 {
		return xs
	}
	if p.MayCompare(l.elem, l.elem) {
		if len(xs) == 2 && w.crosses(xs[1], xs[0], 0) {
			if i := w.code.Code[id]; i.Op == p.Image && w.code.Rendering == nil {
				f := w.code.Comparisons
				if f != nil && f.Ranks == nil && len(f.Ordered) > 0 {
					for _, g := range w.code.Args[i.A : i.B-1] {
						if f.Ordered[g] == p.ProbeOrder {
							w.unsupported(id, "mixed set enumeration order")
						}
					}
				}
			}
			if w.directional(id, xs[1], xs[0], l.elem, l.elem, 0) {
				return xs[:1]
			}
		} else if len(xs) > 2 {
			w.checkEnumeration(id, xs)
		}
	}
	return xs
}

// The first item need not participate in a mixed pair. Scan all outer
// tags, then compare only possible sequence pairs. Bound ambiguous work
// rather than sorting by the pool's order and guessing TLC's survivor.
func (w *Worker) checkEnumeration(id int, xs []value.Word) {
	var text, mapping, nested bool
	for _, x := range xs {
		w.poll()
		switch value.KindOf(x) {
		case value.Text:
			text = true
		case value.Mapping:
			mapping = true
			if !nested && w.Pool.Sequence(x) {
				parts := w.Pool.Items(x)
				for j := 1; j < len(parts); j += 2 {
					w.poll()
					if value.KindOf(parts[j]) == value.Mapping {
						nested = true
						break
					}
				}
			}
		}
		if text && mapping {
			w.unsupported(id, "mixed set enumeration order")
		}
	}
	if !nested {
		return
	}
	budget := maxElements
	for j, x := range xs {
		if !w.Pool.Sequence(x) {
			continue
		}
		for _, y := range xs[:j] {
			w.poll()
			budget--
			if budget < 0 || w.crosses(x, y, 0) {
				w.unsupported(id, "mixed set enumeration order")
			}
		}
	}
}

func (w *Worker) mixedMember(id int, i p.Instr, from state.View) bool {
	x := w.get(i.A, from)
	return w.testMember(id, x, w.origin(i.A), i.B, from)
}

func (w *Worker) testMember(id int, x value.Word, left *p.Shape, domain int, from state.View) bool {
	var normalized bool
	if value.KindOf(x) == value.Text {
		domain, normalized = w.textOperand(domain, from)
		if op := w.code.Code[domain].Op; op == p.Product || op == p.Cartesian {
			return w.textProduct(domain, []value.Word{x}, from, normalized)
		}
	}
	rhs := w.code.Code[domain]
	switch rhs.Op {
	case p.CachedCall:
		// Tracked calls need the original ordered probe, even on a hit.
		if w.code.Rendering == nil && value.KindOf(x) == value.Text && !w.post && w.depth == 0 {
			if hit, ok := w.textMember(id, domain, rhs, x, from); ok {
				return hit
			}
		}
	case p.Range, p.FunctionSpace, p.RecordSpace, p.Product, p.Cartesian:
		return w.member(x, domain, from)
	case p.Power:
		return value.KindOf(x) == value.Set && w.mixedSubset(id, w.Pool.Items(x), left.Member(), rhs.A, from)
	}
	if k := value.KindOf(x); k != value.Text && k != value.Mapping {
		return w.member(x, domain, from)
	}
	return w.probeSet(id, w.prepareOperand(domain, from, normalized), x, left)
}

// A closed call with scalar inputs can reuse a text-only result for a
// text probe. On a miss retain construction order until every item has
// proved safe. Never cache an ambiguous lookup or a temporary handle.
func (w *Worker) textMember(site, id int, i p.Instr, x value.Word, from state.View) (bool, bool) {
	e := w.exec
	key, ok := w.scalarKey(id)
	if !ok {
		return false, false
	}
	if set, ok := e.calls[key]; ok {
		w.poll()
		// Other uses of this call can cache non-text scalars.
		if value.KindOf(set) != value.Set {
			return false, false
		}
		xs := w.Pool.Items(set)
		if len(xs) > 0 && (value.KindOf(xs[0]) != value.Text || value.KindOf(xs[len(xs)-1]) != value.Text) {
			return false, false
		}
		return w.has(xs, x), true
	}
	w.resetArguments(i)
	l := w.prepare(int(i.Value), from)
	if len(l.items) <= maxCallWords && len(e.calls) < maxCalls {
		for _, item := range l.items {
			if value.KindOf(item) != value.Text {
				return w.probeSet(site, l, x, nil), true
			}
		}
		if e.calls == nil {
			e.calls = make(map[callKey]value.Word)
		}
		e.calls[key] = w.Pool.Keep(w.Pool.Set(l.items))
	}
	return w.probeSet(site, l, x, nil), true
}

func (w *Worker) mixedSubset(id int, xs []value.Word, shape *p.Shape, rhs int, from state.View) bool {
	var normalized bool
	if len(xs) > 0 && value.KindOf(xs[0]) == value.Text {
		rhs, normalized = w.textOperand(rhs, from)
		if op := w.code.Code[rhs].Op; op == p.Product || op == p.Cartesian {
			return w.textProduct(rhs, xs, from, normalized)
		}
	}
	switch w.code.Code[rhs].Op {
	case p.Product, p.Cartesian, p.FunctionSpace, p.RecordSpace, p.Power, p.Range:
		return w.subset(xs, rhs, from)
	}
	l := w.prepareOperand(rhs, from, normalized)
	for _, x := range xs {
		if !w.probeSet(id, l, x, shape) {
			return false
		}
	}
	return true
}
