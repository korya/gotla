package eval

import (
	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

// Evaluate every factor once before rejecting a candidate. Wrong tuple
// length and empty subsets must not hide errors in later operands.
func (w *Worker) productMembers(id int, xs []value.Word, from state.View) bool {
	if len(xs) > 0 && value.KindOf(xs[0]) == value.Text {
		return w.textProduct(id, xs, from, false)
	}
	factors := w.productFactors(w.code.Code[id])
	var local [4]elementDomain
	domains := local[:0]
	if len(factors) > len(local) {
		domains = make([]elementDomain, 0, len(factors))
	}
	for _, arg := range factors {
		domains = append(domains, w.prepareDomainElement(id, arg, from))
	}
	for _, x := range xs {
		w.poll()
		if value.KindOf(x) == value.Atom {
			return false
		}
		a := w.seq(id, x)
		if len(a) != 2*len(domains) {
			return false
		}
		for j := range domains {
			if !domains[j].contains(w, a[2*j+1]) {
				return false
			}
		}
	}
	return true
}

func (w *Worker) productFactors(i p.Instr) []int {
	if i.Op == p.Cartesian {
		return w.code.Args[i.A:i.B]
	}
	return []int{i.A, i.B}
}

func (w *Worker) cartesian(id int, factors []int, from state.View) value.Word {
	pool := w.Pool
	var local [4][]value.Word
	domains := local[:0]
	if len(factors) > len(local) {
		domains = make([][]value.Word, 0, len(factors))
	}
	empty := false
	for _, arg := range factors {
		xs := w.items(id, w.get(arg, from), value.Set)
		domains = append(domains, xs)
		empty = empty || len(xs) == 0
	}
	if empty {
		return pool.Set(nil)
	}
	// Bound tuple payload as well as cardinality. Enumerate in lexical
	// order, with the rightmost factor varying fastest.
	size := 1
	for _, xs := range domains {
		if size > maxElements/len(xs)/len(domains) {
			w.unsupported(id, "collection size")
		}
		size *= len(xs)
	}
	result, tuples := pool.Alloc(value.Set, size)
	for index := range tuples {
		w.poll()
		tuple, pairs := pool.Alloc(value.Mapping, 2*len(domains))
		pool.MarkForm(tuple, value.Sequence, nil)
		rank := index
		for j := len(domains) - 1; j >= 0; j-- {
			xs := domains[j]
			pairs[2*j], pairs[2*j+1] = value.Int(j+1), xs[rank%len(xs)]
			rank /= len(xs)
		}
		tuples[index] = tuple
	}
	return result
}
