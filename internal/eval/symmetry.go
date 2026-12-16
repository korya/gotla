package eval

import (
	"slices"

	"github.com/korya/gotla/internal/value"
)

// PrepareSymmetry evaluates the constant domains once. Disjoint domains
// generate the direct product of their permutation groups. Bound the product
// before constructing any permutations, never truncate an orbit.
func (w *Worker) PrepareSymmetry() (groups [][]value.Word, err error) {
	if len(w.code.Symmetry) == 0 {
		return nil, nil
	}
	defer catch(&err)
	defer w.Pool.Reset(w.Pool.Mark())
	w.checkNow()
	const maxPermutations = 5040
	count := 1
	for _, id := range w.code.Symmetry {
		items := w.items(id, w.get(id, nil), value.Set)
		for j, x := range items {
			w.poll()
			if value.KindOf(x) != value.Atom {
				w.bad(id, "symmetry requires a set of model values")
			}
			if len(items) < 2 {
				continue
			}
			for _, g := range groups {
				if slices.Contains(g, x) {
					w.unsupported(id, "overlapping symmetry sets")
				}
			}
			if count > maxPermutations/(j+1) {
				w.unsupported(id, "symmetry permutation limit")
			}
			count *= j + 1
		}
		if len(items) > 1 {
			groups = append(groups, slices.Clone(items))
		}
	}
	return groups, nil
}
