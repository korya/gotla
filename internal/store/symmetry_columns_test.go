package store

import (
	"slices"
	"testing"

	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

func columnStore(t testing.TB, width int) (*Symmetric, []value.Word) {
	p := &value.Pool{Strings: []string{"a", "b", "c", "fixed"}}
	group := []value.Word{value.Model(0), value.Model(1), value.Model(2)}
	return WithSymmetry(WithPool(New(t.Context(), width, 0), p), [][]value.Word{group}), group
}

func columnMapping(p *value.Pool, domain, images []value.Word) value.Word {
	f, pairs := p.Alloc(value.Mapping, 2*len(domain))
	for i, key := range domain {
		pairs[2*i], pairs[2*i+1] = key, images[i]
	}
	return f
}

// Enumerate every permutation with the store's occurrence order. Materialize
// each eligible row without the cross-state cache or column shortcut.
func exhaustiveKey(s *Symmetric, row state.View) state.View {
	clear(s.counts)
	s.count(row, 1<<16)
	s.permutation = 0
	var best state.View
	for _, perm := range s.permutations {
		if !s.selectImage(perm) {
			continue
		}
		clear(s.memo)
		key := make(state.View, len(row))
		for i, x := range row {
			key[i] = s.pool.Keep(s.rename(x))
		}
		if best == nil || slices.CompareFunc(key, best, s.pool.Compare) < 0 {
			best = key
		}
	}
	return best
}

func TestSymmetryColumns(t *testing.T) {
	s, a := columnStore(t, 3)
	p := s.pool
	if !s.columns {
		t.Fatal("expected direct ordering for three sorted atoms")
	}
	var sets [8]value.Word
	for mask := range sets {
		var members []value.Word
		for i, atom := range a {
			if mask&(1<<i) != 0 {
				members = append(members, atom)
			}
		}
		sets[mask] = p.Keep(p.Set(members))
	}
	var results [3]value.Word
	for j := range results {
		results[j] = p.Keep(p.Tuple([]value.Word{value.Model(3), value.Int(j - 1)}))
	}
	// All pairs of subsets and all 27 total functions, in both field
	// orders. Include rows without functions so atoms may also be absent.
	for code := -1; code < 27; code++ {
		f := results[0]
		if code >= 0 {
			f = p.Keep(columnMapping(p, a, []value.Word{results[code%3], results[code/3%3], results[code/9]}))
		}
		for _, x := range sets {
			for _, y := range sets {
				for _, row := range []state.View{{x, y, f}, {f, x, y}} {
					p.Reset(0)
					want := exhaustiveKey(s, row)
					if s.columnPermutation(row) < 0 {
						t.Fatal("unexpected fallback", row)
					}
					p.Reset(0)
					id, _, err := s.Intern(row)
					if err != nil || !slices.Equal(s.Store.row(id), want) || p.Mark() != 0 {
						t.Fatalf("row %v got id %v, want key %v, err %v", row, id, want, err)
					}
				}
			}
		}
	}
}

func TestLargestSymmetryGroup(t *testing.T) {
	// Seven atoms reach the evaluator's 5,040-permutation limit. Every
	// occurrence count ties. Only the total function breaks the tie.
	p := &value.Pool{Strings: []string{"a", "b", "c", "d", "e", "f", "g"}}
	var group, ascending, descending []value.Word
	for i := range p.Strings {
		group = append(group, value.Model(uint32(i)))
		ascending = append(ascending, value.Int(i))
		descending = append(descending, value.Int(len(p.Strings)-i-1))
	}
	s := WithSymmetry(WithPool(New(t.Context(), 1, 1), p), [][]value.Word{group})
	first := p.Keep(columnMapping(p, group, descending))
	want := p.Keep(columnMapping(p, group, ascending))
	for i, f := range []value.Word{first, want} {
		id, fresh, err := s.Intern(state.View{f})
		if err != nil || fresh != (i == 0) || id != 1 || s.Store.row(id)[0] != want {
			t.Fatal(id, fresh, err)
		}
	}
	row, err := s.Lookup(1)
	if err != nil || row[0] != first {
		t.Fatal(row, err)
	}
}

func TestColumnFallback(t *testing.T) {
	s, a := columnStore(t, 1)
	p := s.pool
	fixed := value.Model(3)
	for _, x := range []value.Word{
		a[0], p.Set([]value.Word{a[1], fixed}), p.Set([]value.Word{value.Int(0), a[0]}),
		columnMapping(p, a[:2], a[:2]), columnMapping(p, []value.Word{a[0], a[1], fixed}, a),
		columnMapping(p, a, []value.Word{fixed, fixed, p.Tuple([]value.Word{a[2]})}),
		p.Tuple([]value.Word{p.Set(a)}),
	} {
		row := state.View{x}
		want := exhaustiveKey(s, row)
		if s.columnPermutation(row) >= 0 {
			t.Fatal("accepted unsafe field", p.Text(x))
		}
		if id, _, err := s.Intern(row); err != nil || !slices.Equal(s.Store.row(id), want) {
			t.Fatal(p.Text(x), id, err)
		}
	}
	for _, groups := range [][][]value.Word{{a[:2]}, {{a[1], a[0], a[2]}}, {a, {fixed}}} {
		if WithSymmetry(s.Composite, groups).columns {
			t.Fatal("unexpected shortcut", groups)
		}
	}
	if wide, _ := columnStore(t, maxColumnFields+1); wide.columns {
		t.Fatal("wide row")
	}
}

func BenchmarkSymmetryColumns(b *testing.B) {
	s, a := columnStore(b, 2)
	row := state.View{s.pool.Keep(s.pool.Set(a[1:])), s.pool.Keep(columnMapping(s.pool, a, []value.Word{value.Int(2), value.Int(1), value.Int(0)}))}
	if _, _, err := s.Intern(row); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if id, fresh, err := s.Intern(row); err != nil || fresh || id != 1 {
			b.Fatal(id, fresh, err)
		}
	}
}
