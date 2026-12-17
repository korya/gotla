package eval

import (
	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

// One prepared domain per sequence predicate or recursive key group.
// Evaluate S even for <<>> so errors and model output survive.
type elementDomain struct {
	id, element int
	set         value.Word
	op          p.Op
	from        state.View
	literal     []value.Word
	lo, hi      int64
}

func (w *Worker) prepareDomainElement(id, element int, from state.View) elementDomain {
	d := elementDomain{id: id, element: element}
	if d.element >= 0 {
		ref := d.element
		for w.code.Code[ref].Op == p.Fixed && !w.code.Code[ref].Effect {
			ref = w.code.Code[ref].A
		}
		i := w.code.Code[ref]
		switch {
		case i.Op == p.Range:
			d.op = p.Range
			d.lo = w.integer(ref, w.get(i.A, from))
			d.hi = w.integer(ref, w.get(i.B, from))
		case i.Op == p.Set && i.B-i.A <= 8:
			// TLC compares small literals in source order. A match can
			// precede an incompatible value, but every expression runs.
			d.op = p.Set
			_, d.literal = w.Pool.Alloc(value.Set, i.B-i.A)
			for j, arg := range w.code.Args[i.A:i.B] {
				d.literal[j] = w.get(arg, from)
			}
		case !i.Effect && (i.Op == p.Power || i.Op == p.FunctionSpace || i.Op == p.RecordSpace || i.Op == p.Product):
			// Validate the operands even for an empty sequence. Use the
			// ordinary structural membership path for each actual element.
			w.checkFinite(id, ref, from)
			d.op, d.element, d.from = i.Op, ref, from
		default:
			d.set = w.get(d.element, from)
		}
	}
	return d
}

func (w *Worker) inSequence(id int, x value.Word, test p.SequenceTest, from state.View) bool {
	var keys []value.Word
	if test.Keys >= 0 {
		keys = w.items(id, w.get(test.Keys, from), value.Set)
	}
	d := w.prepareDomainElement(id, test.Element, from)
	switch {
	case test.Subset:
		for _, v := range w.items(id, x, value.Set) {
			if !d.sequence(w, v, test.Depth) {
				return false
			}
		}
	case test.Keys >= 0:
		if value.KindOf(x) == value.Atom {
			return false
		}
		a := w.items(id, x, value.Mapping)
		if len(a) != len(keys)*2 {
			return false
		}
		for j, k := range keys {
			w.poll()
			if !w.equal(k, a[2*j]) {
				return false
			}
		}
		for j := 1; j < len(a); j += 2 {
			if !d.sequence(w, a[j], test.Depth) {
				return false
			}
		}
	default:
		return d.sequence(w, x, test.Depth)
	}
	return true
}

func (d *elementDomain) sequence(w *Worker, x value.Word, depth int) bool {
	w.poll()
	switch value.KindOf(x) {
	case value.Atom:
		return false
	case value.Text:
		// Each character is itself a one-character sequence at any
		// remaining depth. Never intern new strings in the shared program.
		for _, r := range w.code.Strings[x>>2] {
			w.poll()
			if !d.character(w, string(r)) {
				return false
			}
		}
		return true
	}
	a := w.seq(d.id, x)
	for j := 1; j < len(a); j += 2 {
		w.poll()
		if depth > 1 {
			if !d.sequence(w, a[j], depth-1) {
				return false
			}
		} else if !d.contains(w, a[j]) {
			return false
		}
	}
	return true
}

func (d *elementDomain) contains(w *Worker, x value.Word) bool {
	kind := value.KindOf(x)
	if kind == value.Atom && (d.op == p.Range || d.element < 0) {
		return false
	}
	switch {
	case d.op == p.Range:
		if d.lo > d.hi {
			return false
		}
		n := w.integer(d.id, x)
		return d.lo <= n && n <= d.hi
	case d.element == p.DomainNat:
		return w.integer(d.id, x) >= 0
	case d.element == p.DomainInt:
		w.integer(d.id, x)
		return true
	case d.element == p.DomainString:
		if kind != value.Text {
			w.bad(d.id, "expected string")
		}
		return true
	}
	switch d.op {
	case p.Set:
		for _, v := range d.literal {
			if k := value.KindOf(v); kind != k && kind != value.Atom && k != value.Atom {
				d.incompatible(w)
			}
			if w.equal(v, x) {
				return true
			}
		}
		return false
	case p.Power, p.FunctionSpace, p.RecordSpace, p.Product:
		return w.member(x, d.element, d.from)
	}
	set := w.items(d.id, d.set, value.Set)
	if w.has(set, x) {
		return true
	}
	if len(set) > 0 && !compatible(set[0], x) {
		d.incompatible(w)
	}
	return false
}

func (d *elementDomain) incompatible(w *Worker) {
	if op := w.code.Code[d.id].Op; op == p.IndexCall || op == p.Apply {
		w.bad(d.id, "incompatible function key")
	}
	w.bad(d.id, "incompatible sequence element")
}

func (d *elementDomain) character(w *Worker, char string) bool {
	if d.element == p.DomainString {
		return true
	}
	if d.op == p.Range && d.lo > d.hi {
		return false
	}
	if d.op == p.Range || d.element < 0 {
		w.bad(d.id, "expected integer")
	}
	set := d.literal
	switch d.op {
	case p.Power, p.FunctionSpace, p.RecordSpace, p.Product:
		w.bad(d.id, "incompatible sequence element")
	case p.Set:
		// Keep the original order of the literal.
	default:
		set = w.items(d.id, d.set, value.Set)
	}
	for _, v := range set {
		w.poll()
		switch value.KindOf(v) {
		case value.Text:
			if w.code.Strings[v>>2] == char {
				return true
			}
		case value.Atom:
			continue
		default:
			w.bad(d.id, "incompatible sequence element")
		}
	}
	return false
}
