package store

import (
	"slices"
	"sort"

	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

// Symmetric indexes a canonical row in each orbit, but expands the first
// concrete row discovered. This keeps every parent edge replayable without
// having to compose inverse permutations during trace construction.
type Symmetric struct {
	*Composite
	concrete       []state.View
	atoms          map[value.Word]int
	permutations   [][]int // source index for each target atom
	symbols, image []value.Word
	ends, counts   []int
	best           state.View
	memo           map[value.Word]value.Word
	order          keyOrder
	cache          renameCache
	permutation    int // zero disables caching during borrowed image enumeration
	columns        bool
}

// WithSymmetry takes disjoint, bounded groups validated by the evaluator.
func WithSymmetry(c *Composite, groups [][]value.Word) *Symmetric {
	s := &Symmetric{
		Composite: c,
		atoms:     make(map[value.Word]int),
		best:      make(state.View, c.width),
		memo:      make(map[value.Word]value.Word),
	}
	s.order.pool = c.pool
	var image []int
	for _, group := range groups {
		for _, atom := range group {
			s.atoms[atom] = len(image)
			image = append(image, len(image))
			s.symbols = append(s.symbols, atom)
		}
		s.ends = append(s.ends, len(image))
	}
	s.columns = len(groups) == 1 && len(image) >= 3 && len(image) <= maxColumns &&
		c.width <= maxColumnFields && slices.IsSortedFunc(s.symbols, c.pool.Compare)
	s.counts = make([]int, len(image))
	s.image = make([]value.Word, len(image))
	// Swaps stay inside one group. The first leaf is the identity.
	var generate func(int, int)
	generate = func(group, pos int) {
		if pos == len(image) {
			s.permutations = append(s.permutations, slices.Clone(image))
			return
		}
		for pos == s.ends[group] {
			group++
		}
		for j := pos; j < s.ends[group]; j++ {
			image[pos], image[j] = image[j], image[pos]
			generate(group, pos+1)
			image[pos], image[j] = image[j], image[pos]
		}
	}
	generate(0, 0)
	return s
}

func (s *Symmetric) Lookup(id state.ID) (state.View, error) {
	row, err := s.Composite.Lookup(id)
	if err == nil && s.concrete[id-1] != nil {
		row = s.concrete[id-1]
	}
	return row, err
}

// Count occurrences, including repeated references to shared children.
// For an unusually large expanded DAG, fall back to trying all permutations.
// Total expanded size is invariant under renaming, so the cutoff cannot
// change which key is chosen for two equivalent rows.
func (s *Symmetric) count(v state.View, left int) int {
	left -= len(v)
	if left < 0 {
		return left
	}
	for _, x := range v {
		switch value.KindOf(x) {
		case value.Atom:
			if i, ok := s.atoms[x]; ok {
				s.counts[i]++
			}
		case value.Set, value.Mapping:
			left = s.count(s.pool.Items(x), left)
			if left < 0 {
				return left
			}
		}
	}
	return left
}

// Renaming permutes the occurrence counts in exactly the same way as the
// atoms. Require descending counts in each group, then break ties with an
// exact row comparison. Absent atoms can be ordered arbitrarily.
func (s *Symmetric) selectImage(indices []int) bool {
	start := 0
	for _, end := range s.ends {
		for i := start; i < end; i++ {
			src := indices[i]
			if i > start {
				prev := indices[i-1]
				if s.counts[prev] < s.counts[src] || s.counts[prev] == 0 && prev > src {
					return false
				}
			}
			s.image[src] = s.symbols[i]
		}
		start = end
	}
	return true
}

func (s *Symmetric) Intern(row state.View) (state.ID, bool, error) {
	if len(row) != len(s.best) {
		return s.Composite.Intern(row)
	}
	mark := s.pool.Mark()
	defer s.pool.Reset(mark)
	clear(s.counts)
	first, end := 0, len(s.permutations)
	if s.count(row, 1<<16) < 0 {
		for i := range s.counts {
			s.counts[i] = 1
		}
	} else if s.columns {
		if index := s.columnPermutation(row); index >= 0 {
			first, end = index, index+1
		}
	}
	winner := -1
	for index := first; index < end; index++ {
		if err := s.ctx.Err(); err != nil {
			return 0, false, err
		}
		if !s.selectImage(s.permutations[index]) {
			continue
		}
		if index == 0 {
			copy(s.best, row)
			winner = index
			continue
		}
		s.permutation = index
		if winner >= 0 && !s.less(row) {
			continue
		}
		// Release the old key before constructing the new minimum.
		// Temporary storage never grows with the permutation count.
		s.pool.Reset(mark)
		clear(s.memo)
		for i, x := range row {
			s.best[i] = s.rename(x)
		}
		winner = index
	}
	id, fresh, err := s.Composite.Intern(s.best)
	if fresh {
		var original state.View
		if winner != 0 {
			original = make(state.View, len(row))
			for i, x := range row {
				original[i] = s.pool.Keep(x)
			}
		}
		s.concrete = append(s.concrete, original)
	}
	return id, fresh, err
}

func (s *Symmetric) less(row state.View) bool {
	clear(s.memo)
	defer s.pool.Reset(s.pool.Mark())
	for i, x := range row {
		if d := s.pool.Compare(s.rename(x), s.best[i]); d != 0 {
			return d < 0
		}
	}
	return false
}

// Rename all model values under the same permutation, including the
// domain of a function. Re-sort sets and mappings after changing keys.
func (s *Symmetric) rename(x value.Word) value.Word {
	k := value.KindOf(x)
	if k == value.Atom {
		if i, ok := s.atoms[x]; ok {
			return s.image[i]
		}
	}
	if k < value.Set {
		return x
	}
	if s.permutation == 0 || x.Temporary() {
		return s.renameComposite(x, k)
	}
	return s.cachedRename(x, k)
}

func (s *Symmetric) renameComposite(x value.Word, k value.Kind) value.Word {
	if v, ok := s.memo[x]; ok {
		return v
	}
	items := s.pool.Items(x)
	v := x
	var out []value.Word
	sortKeys := false
	for i, item := range items {
		y := s.rename(item)
		if y == item {
			continue
		}
		if v == x {
			v, out = s.pool.Alloc(k, len(items))
			copy(out, items)
		}
		out[i] = y
		sortKeys = sortKeys || i%2 == 0
	}
	if v != x {
		if k == value.Set {
			s.pool.FinishSet(v)
		} else if sortKeys {
			s.order.items = out
			sort.Sort(&s.order)
		}
	}
	s.memo[x] = v
	return v
}

type keyOrder struct {
	pool  *value.Pool
	items []value.Word
}

func (o *keyOrder) Len() int           { return len(o.items) / 2 }
func (o *keyOrder) Less(i, j int) bool { return o.pool.Compare(o.items[2*i], o.items[2*j]) < 0 }
func (o *keyOrder) Swap(i, j int) {
	i, j = 2*i, 2*j
	a := o.items
	a[i], a[j] = a[j], a[i]
	a[i+1], a[j+1] = a[j+1], a[i+1]
}

// Images visits all renamings of the representative, including the identity.
// Each row and its nested values are borrowed for the duration of visit.
func (s *Symmetric) Images(id state.ID, visit func(state.View) error) error {
	row, err := s.Lookup(id)
	if err != nil {
		return err
	}
	mark := s.pool.Mark()
	defer s.pool.Reset(mark)
	s.permutation = 0
	for i, perm := range s.permutations {
		if err := s.ctx.Err(); err != nil {
			return err
		}
		if i == 0 {
			if err := visit(row); err != nil {
				return err
			}
			continue
		}
		s.pool.Reset(mark)
		clear(s.memo)
		for dst, src := range perm {
			s.image[src] = s.symbols[dst]
		}
		for j, x := range row {
			s.best[j] = s.rename(x)
		}
		if err := visit(s.best); err != nil {
			return err
		}
	}
	return nil
}
