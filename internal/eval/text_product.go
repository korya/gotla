package eval

import (
	"unicode/utf8"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

// Resolve a structural operand before a call or fixed value can turn it
// into a set of mappings. A selected guard must never be evaluated again.
func (w *Worker) textOperand(id int, from state.View) (int, bool) {
	normalized := false
	for {
		w.poll()
		i := w.code.Code[id]
		if s := w.origin(id); s != nil && s.Order == p.Normalized {
			normalized = true
		}
		switch i.Op {
		case p.Forward:
			id = i.A
		case p.Fixed:
			if i.Effect {
				return id, normalized
			}
			switch w.code.Code[i.A].Op {
			case p.Product, p.Cartesian, p.Power, p.FunctionSpace, p.RecordSpace, p.Range, p.Conditional:
				id, normalized = i.A, true
			default:
				return id, normalized
			}
		case p.Scope, p.CachedCall:
			body := int(i.Value)
			b := w.code.Code[body]
			switch b.Op {
			case p.Save:
				// The entire body is one demand for an argument owned by
				// this invocation. Never bypass a shared or primed save.
				if w.post || b.Value != 0 || b.A < i.A || b.A >= i.B {
					return id, normalized
				}
				body = b.B
			case p.Product, p.Cartesian, p.Power, p.FunctionSpace, p.RecordSpace, p.Conditional, p.Scope, p.Forward:
			default:
				return id, normalized
			}
			w.resetArguments(i)
			id = body
		case p.Conditional:
			id = w.selectedArm(id, i, from)
		default:
			return id, normalized
		}
	}
}

// The selected branch may be a fresh literal even though the enclosing
// definition was normalized. Keep the order from the use site.
func (w *Worker) prepareOperand(id int, from state.View, normalized bool) lookup {
	l := w.prepare(id, from)
	if normalized && l.order == p.Fresh {
		l.items = w.normalize(id, l)
		l.order = p.Normalized
	}
	return l
}

// A factor is evaluated before checking arity, but need only be a set
// when a character reaches it. Retain the raw value for that late check.
type characterDomain struct {
	id         int
	op         p.Op
	set        lookup
	raw        value.Word
	emptyRange bool
}

func (w *Worker) characterDomain(id int, from state.View, normalized bool, depth int, budget *int) characterDomain {
	*budget--
	if *budget < 0 || depth > 256 {
		w.unsupported(id, "Cartesian product size")
	}
	ref, fixed := w.textOperand(id, from)
	i := w.code.Code[ref]
	d := characterDomain{id: id, op: i.Op}
	// A character can never match a nested product or a space. Still
	// evaluate every operand in order, including effects and faults.
	visit := func(arg int) { w.characterDomain(arg, from, false, depth+1, budget) }
	switch i.Op {
	case p.Range:
		r := w.prepareDomainElement(id, ref, from)
		d.emptyRange = r.lo > r.hi
	case p.Product, p.Cartesian:
		for _, arg := range w.productFactors(i) {
			visit(arg)
		}
	case p.Power:
		visit(i.A)
	case p.FunctionSpace:
		visit(i.A)
		visit(i.B)
	case p.RecordSpace:
		for j := i.A + 1; j < i.B; j += 2 {
			visit(w.code.Args[j])
		}
	case p.Set, p.Image, p.Union, p.Intersect, p.Difference:
		d.set = w.prepareOperand(ref, from, normalized || fixed)
	default:
		d.raw = w.get(ref, from)
	}
	return d
}

func (d *characterDomain) contains(w *Worker, ch string) bool {
	switch d.op {
	case p.Product, p.Cartesian:
		return false
	case p.Range:
		if d.emptyRange {
			return false
		}
		w.bad(d.id, "expected integer")
	case p.Power, p.FunctionSpace, p.RecordSpace:
		w.bad(d.id, "incompatible Cartesian product element")
	case p.Set, p.Image, p.Union, p.Intersect, p.Difference:
	default:
		d.set = w.materialized(d.id, w.items(d.id, d.raw, value.Set))
	}
	return w.probeSet(d.id, d.set, w.intern(d.id, ch), nil)
}

func (w *Worker) textProduct(id int, xs []value.Word, from state.View, normalized bool) bool {
	factors := w.productFactors(w.code.Code[id])
	var local [4]characterDomain
	domains := local[:0]
	if len(factors) > len(local) {
		domains = make([]characterDomain, 0, len(factors))
	}
	if s := w.origin(id); s != nil && s.Order == p.Normalized {
		normalized = true
	}
	budget := maxElements
	for _, arg := range factors {
		domains = append(domains, w.characterDomain(arg, from, normalized, 0, &budget))
	}
	if value.KindOf(xs[len(xs)-1]) != value.Text {
		w.unsupported(id, "mixed Cartesian product probes")
	}
	for _, x := range xs {
		w.poll()
		text := w.Pool.Strings[x>>2]
		if utf8.RuneCountInString(text) != len(domains) {
			return false
		}
		for j := range domains {
			w.poll()
			_, size := utf8.DecodeRuneInString(text)
			if !domains[j].contains(w, text[:size]) {
				return false
			}
			text = text[size:]
		}
	}
	return true
}
