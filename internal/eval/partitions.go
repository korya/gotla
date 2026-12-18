package eval

import (
	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

func (w *Worker) orderedSpace(id int, f p.FiniteFilter, from state.View) (value.Word, bool) {
	width, total := int(f.Ranges[0].Hi), f.Ranges[1].Hi
	if w.post || width > 256-w.depth || total > maxElements {
		return 0, false
	}
	// Preserve the ordinary scan for products within its original budget.
	size := 1
	for range width {
		if size > maxElements/int(total) {
			return w.orderedSet(id, f, from, maxElements, maxElements), true
		}
		size *= int(total)
	}
	return 0, false
}

func (w *Worker) orderedSet(id int, f p.FiniteFilter, from state.View, work, retained int) value.Word {
	old := w.locals[f.Slot]
	defer func() { w.locals[f.Slot] = old }()
	var out []value.Word
	w.partitions(f, work, func(parts []int) {
		mark := w.markBody()
		v, a := w.Pool.Alloc(value.Mapping, 2*len(parts))
		for j, d := range parts {
			a[2*j], a[2*j+1] = value.Int(j+1), value.Int(d)
		}
		w.locals[f.Slot] = v
		if !w.matches(f.Body, f.Slot, from) {
			w.recycle(mark, f.Slot)
			return
		}
		retained -= len(parts)
		if retained < 0 {
			w.unsupported(id, "collection size")
		}
		out = append(out, v)
	})
	return w.Pool.Set(out)
}

// A prefix is viable only if its remainder can be split into k parts
// no smaller than the last part. The leaf callback borrows the tuple.
func (w *Worker) partitions(f p.FiniteFilter, work int, visit func([]int)) {
	total := int(f.Ranges[1].Hi)
	parts := make([]int, int(f.Ranges[0].Hi))
	var walk func(int, int, int)
	walk = func(j, lo, left int) {
		w.poll()
		if work == 0 {
			w.unsupported(f.Space, "function space size")
		}
		work--
		k := len(parts) - j
		if k == 0 {
			if left == 0 {
				visit(parts)
			}
			return
		}
		// Each future part is at most total. Only the last position
		// tightens this lower bound, forcing it to consume the remainder.
		if k == 1 {
			lo = max(lo, left)
		}
		for d := lo; d <= left/k; d++ {
			parts[j] = d
			walk(j+1, d, left-d)
		}
	}
	walk(0, 1, total)
}
