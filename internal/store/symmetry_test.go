package store

import (
	"context"
	"errors"
	"testing"

	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

func symmetryFixture(ctx context.Context, limit uint32) (*Symmetric, []value.Word) {
	pool := &value.Pool{Strings: []string{"a", "b", "c", "d", "e", "fixed"}}
	var atoms []value.Word
	for i := range pool.Strings {
		atoms = append(atoms, value.Model(uint32(i)))
	}
	store := WithPool(New(ctx, 2, limit), pool)
	return WithSymmetry(store, [][]value.Word{atoms[:3], atoms[3:5]}), atoms
}

func TestSymmetricStore(t *testing.T) {
	t.Run("exhaustive orbit partition", func(t *testing.T) {
		s, atoms := symmetryFixture(t.Context(), 0)
		// Collide every hash. The oracle assigns names in first-use order,
		// independently of the store's occurrence counts and sort order.
		s.hash = func([]value.Word) uint64 { return 0 }
		want := map[[5]int]state.ID{}
		for code := 0; code < 6*6*6*6*6; code++ {
			n := code
			var names, raw [5]int
			assigned := [6]int{}
			next := [3]int{1, 4, 6}
			for i := range raw {
				x := n % 6
				n /= 6
				raw[i] = x
				if assigned[x] == 0 {
					group := 0
					if x >= 3 {
						group = 1
					}
					if x == 5 {
						group = 2
					}
					assigned[x] = next[group]
					next[group]++
				}
				names[i] = assigned[x]
			}
			values := []value.Word{atoms[raw[1]], atoms[raw[2]], atoms[raw[3]], atoms[raw[4]]}
			row := state.View{atoms[raw[0]], s.pool.Tuple(values)}
			before := s.pool.Mark()
			id, fresh, err := s.Intern(row)
			if want[names] == 0 {
				want[names] = state.ID(len(want) + 1)
			} else if fresh {
				t.Fatalf("duplicate %v admitted", raw)
			}
			if err != nil || id != want[names] || s.pool.Mark() != before {
				t.Fatal(raw, id, want[names], err)
			}
			s.pool.Reset(0)
		}
	})
	t.Run("nested keys values and concrete witness", func(t *testing.T) {
		s, a := symmetryFixture(t.Context(), 1)
		makeRow := func(i, j, k, l int) state.View {
			// Both sets are keys. Their order can reverse after renaming.
			left, right := s.pool.Set([]value.Word{a[i], a[k]}), s.pool.Set([]value.Word{a[j], a[l]})
			f, pairs := s.pool.Alloc(value.Mapping, 4)
			copy(pairs, []value.Word{left, a[i], right, a[j]})
			if s.pool.Compare(left, right) > 0 {
				pairs[0], pairs[1], pairs[2], pairs[3] = right, a[j], left, a[i]
			}
			return state.View{a[i], s.pool.Tuple([]value.Word{f, f, a[5]})}
		}
		row := makeRow(2, 0, 4, 3)
		original := s.Text(row, 1)
		id, fresh, err := s.Intern(row)
		if err != nil || !fresh || id != 1 {
			t.Fatal(id, fresh, err)
		}
		s.pool.Reset(0)
		kept := s.pool.Retained()
		row = makeRow(0, 1, 3, 4)
		if other, fresh, err := s.Intern(row); other != id || fresh || err != nil {
			t.Fatal(other, fresh, err)
		}
		row[0] = a[2]
		if _, _, err := s.Intern(row); !errors.Is(err, ErrCapacity) || s.pool.Retained() != kept {
			t.Fatal(err)
		}
		s.pool.Reset(0)
		got, err := s.Lookup(id)
		if err != nil || got[0] != a[2] || s.Text(got, 1) != original {
			t.Fatal(got, err)
		}
		if _, err = s.Lookup(0); err == nil {
			t.Fatal("invalid id")
		}
		if _, _, err = s.Intern(nil); err == nil {
			t.Fatal("invalid width")
		}
	})
	t.Run("shared values and expansion cutoff", func(t *testing.T) {
		s, a := symmetryFixture(t.Context(), 1)
		for i := range 3 {
			v := a[i]
			for range 16 {
				v = s.pool.Tuple([]value.Word{v, v})
			}
			if id, fresh, err := s.Intern(state.View{a[i], v}); err != nil || id != 1 || fresh != (i == 0) {
				t.Fatal(id, fresh, err)
			}
			s.pool.Reset(0)
		}
	})
	t.Run("cancelled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		s, a := symmetryFixture(ctx, 0)
		cancel()
		if _, _, err := s.Intern(a[:2]); !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	})
}

func BenchmarkSymmetricHit(b *testing.B) {
	s, a := symmetryFixture(b.Context(), 1)
	row := state.View{a[2], s.pool.Set(a[:5])}
	if _, _, err := s.Intern(row); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if id, fresh, err := s.Intern(row); err != nil || fresh || id != 1 {
			b.Fatal(id, fresh, err)
		}
	}
}

func TestOrbitImages(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	s, a := symmetryFixture(ctx, 0)
	id, _, err := s.Intern(state.View{a[2], s.pool.Tuple([]value.Word{a[1], a[4], a[2], a[5]})})
	if err != nil {
		t.Fatal(err)
	}
	s.pool.Reset(0)
	kept := s.pool.Retained()
	seen := map[[3]value.Word]bool{}
	err = s.Images(id, func(row state.View) error {
		items := s.pool.Items(row[1])
		if row[0] != items[5] || items[7] != a[5] || items[1] == row[0] {
			t.Fatal(row, items)
		}
		seen[[3]value.Word{row[0], items[1], items[3]}] = true
		return nil
	})
	if err != nil || len(seen) != 12 || s.pool.Mark() != 0 || s.pool.Retained() != kept {
		t.Fatal(err, seen)
	}
	if err := s.Images(0, nil); err == nil {
		t.Fatal("invalid id")
	}
	stop := errors.New("stop")
	err = s.Images(id, func(row state.View) error {
		if row[1].Temporary() {
			return stop
		}
		return nil
	})
	if !errors.Is(err, stop) || s.pool.Mark() != 0 {
		t.Fatal(err)
	}
	cancel()
	if err := s.Images(id, nil); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
