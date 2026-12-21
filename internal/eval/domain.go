package eval

import (
	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

func (w *Worker) integerMember(id int, x value.Word, op p.Op) bool {
	if value.KindOf(x) == value.Atom {
		return false
	}
	n := w.integer(id, x)
	return op == p.InInt || n >= 0
}

func (w *Worker) inDomain(id int, x value.Word, d *p.DomainTest, from state.View) bool {
	// Keep prepared sequence domains local to this membership check.
	// A filter can re-enter the evaluator while the outer probe is live.
	probe := domainProbe{Worker: w, sequences: make(map[*p.DomainTest]elementDomain)}
	probe.prepareDomain(id, d, from)
	return probe.domainMember(id, x, d, from)
}

type domainProbe struct {
	*Worker
	sequences map[*p.DomainTest]elementDomain
}

// Evaluate operands once, in source order, even for empty candidates.
// Filter bodies are lazy and run only after the base set accepts the item.
func (w *domainProbe) prepareDomain(id int, d *p.DomainTest, from state.View) {
	w.poll()
	if d.Op == p.InSequence && len(d.Parts) == 0 {
		test := w.code.SequenceTests[d.Expr]
		w.sequences[d] = w.prepareDomainElement(id, test.Element, from)
		return
	}
	if d.Op == p.Contains || d.Op == p.FunctionSpace {
		v := w.get(d.Expr, from)
		if value.KindOf(v) != value.Set {
			w.bad(d.Expr, "expected set")
		}
		w.locals[d.Slot] = v
	}
	for i := range d.Parts {
		w.prepareDomain(id, &d.Parts[i], from)
	}
}

func (w *domainProbe) domainMember(id int, x value.Word, d *p.DomainTest, from state.View) bool {
	w.poll()
	switch d.Op {
	case p.InSequence:
		if len(d.Parts) != 0 {
			if value.KindOf(x) == value.Atom {
				return false
			}
			if value.KindOf(x) == value.Text {
				if w.Pool.Strings[x>>2] == "" {
					return true
				}
				w.unsupported(id, "string in symbolic sequence domain")
			}
			a := w.seq(id, x)
			for j := 1; j < len(a); j += 2 {
				if !w.domainMember(id, a[j], &d.Parts[0], from) {
					return false
				}
			}
			return true
		}
		element := w.sequences[d]
		return element.sequence(w.Worker, x, w.code.SequenceTests[d.Expr].Depth)
	case p.InString:
		element := elementDomain{id: id, element: p.DomainString}
		return element.contains(w.Worker, x)
	case p.InInt, p.InNat:
		return w.integerMember(id, x, d.Op)
	case p.Contains:
		a := w.Pool.Items(w.locals[d.Slot])
		if len(a) > 0 && !compatible(x, a[0]) {
			w.bad(d.Expr, "incompatible membership operands")
		}
		return w.has(a, x)
	case p.Union:
		a, b := &d.Parts[0], &d.Parts[1]
		// TLC tests an explicit finite alternative before an infinite set.
		if b.Op == p.Contains {
			a, b = b, a
		}
		return w.domainMember(id, x, a, from) || w.domainMember(id, x, b, from)
	case p.Difference:
		return w.domainMember(id, x, &d.Parts[0], from) && !w.domainMember(id, x, &d.Parts[1], from)
	case p.Filter:
		if !w.domainMember(id, x, &d.Parts[0], from) {
			return false
		}
		w.locals[d.Slot] = x
		return w.yes(d.Expr, from)
	case p.Power:
		if value.KindOf(x) == value.Atom {
			return false
		}
		for _, v := range w.items(id, x, value.Set) {
			if !w.domainMember(id, v, &d.Parts[0], from) {
				return false
			}
		}
		return true
	case p.FunctionSpace:
		if value.KindOf(x) == value.Atom {
			return false
		}
		a := w.items(id, x, value.Mapping)
		keys := w.Pool.Items(w.locals[d.Slot])
		if len(a) != 2*len(keys) {
			return false
		}
		for j, key := range keys {
			w.poll()
			if !compatible(key, a[j*2]) {
				w.bad(id, "incompatible function domain keys")
			}
			if !w.equal(key, a[j*2]) {
				return false
			}
		}
		for j := 1; j < len(a); j += 2 {
			if !w.domainMember(id, a[j], &d.Parts[0], from) {
				return false
			}
		}
		return true
	case p.RecordSpace:
		if value.KindOf(x) == value.Atom {
			return false
		}
		a := w.items(id, x, value.Mapping)
		for i := 0; i < len(a); i += 2 {
			w.poll()
			if value.KindOf(a[i]) != value.Text {
				w.bad(id, "expected record")
			}
		}
		if len(a) != 2*len(d.Parts) {
			return false
		}
		for _, i := range d.Order {
			f := &d.Parts[i]
			v, ok := w.Pool.Lookup(x, f.Key)
			if !ok || !w.domainMember(id, v, f, from) {
				return false
			}
		}
		return true
	default:
		panic("invalid symbolic domain")
	}
}
