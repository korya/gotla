package store

import (
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

// Bound scratch on the stack. Wider rows use ordinary permutation search.
const (
	maxColumns      = 8
	maxColumnFields = 12
)

// columnPermutation applies only to one sorted group. Each atom has a
// column made up of its membership in subsets and its images under total
// functions. Other fields and all function results must be fixed under
// renaming. The preceding occurrence count bounds the expanded traversal.
func (s *Symmetric) columnPermutation(row state.View) int {
	var fields [maxColumnFields][maxColumns]value.Word
	for i, x := range row {
		if !s.columnField(x, &fields[i]) {
			return -1
		}
	}

	// The store orders by decreasing occurrence count first. For ties,
	// compare the first field that would change on exchanging two atoms.
	// Equal columns give identical rows, so retain their original order.
	var rank [maxColumns]int
	for j := range s.symbols {
		for k := 0; k < j; k++ {
			diff := s.counts[k] - s.counts[j]
			for i := 0; diff == 0 && i < len(row); i++ {
				diff = s.pool.Compare(fields[i][j], fields[i][k])
			}
			if diff < 0 {
				rank[k]++
			} else {
				rank[j]++
			}
		}
	}

	// Reuse the existing permutation index for cache keys.
next:
	for index, perm := range s.permutations {
		for dst, src := range perm {
			if rank[src] != dst {
				continue next
			}
		}
		return index
	}
	return -1
}

func (s *Symmetric) columnField(x value.Word, field *[maxColumns]value.Word) bool {
	switch value.KindOf(x) {
	case value.Mapping:
		items := s.pool.Items(x)
		if len(items) == 2*len(s.symbols) && items[0] == s.symbols[0] {
			for j, atom := range s.symbols {
				if items[2*j] != atom || !s.fixed(items[2*j+1]) {
					return false
				}
				field[j] = items[2*j+1]
			}
			return true
		}
	case value.Set:
		items := s.pool.Items(x)
		if len(items) > 0 {
			if _, ok := s.atoms[items[0]]; ok {
				for _, member := range items {
					j, ok := s.atoms[member]
					if !ok {
						return false
					}
					// In a sorted subset, assigning the smaller name to
					// a member minimizes the first differing element.
					field[j] = value.Int(-1)
				}
				return true
			}
		}
	}
	return s.fixed(x)
}

func (s *Symmetric) fixed(x value.Word) bool {
	switch value.KindOf(x) {
	case value.Atom:
		_, moves := s.atoms[x]
		return !moves
	case value.Mapping, value.Set:
		for _, item := range s.pool.Items(x) {
			if !s.fixed(item) {
				return false
			}
		}
	}
	return true
}
