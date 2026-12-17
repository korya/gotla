package store

import (
	"testing"

	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

func TestProjectedStore(t *testing.T) {
	var pool value.Pool
	s := WithView(WithPool(New(t.Context(), 3, 2), &pool), []int{2, 0})
	s.hash = func([]value.Word) uint64 { return 0 }
	for j, tc := range []struct {
		key   int
		id    state.ID
		fresh bool
		err   error
	}{
		{1, 1, true, nil}, {2, 2, true, nil}, {1, 1, false, nil}, {3, 0, false, ErrCapacity},
	} {
		row := state.View{nested(&pool, 1), nested(&pool, j), value.Int(tc.key)}
		id, fresh, err := s.Intern(row)
		if id != tc.id || fresh != tc.fresh || err != tc.err {
			t.Fatal(j, id, fresh, err)
		}
		pool.Reset(0)
	}
	for _, id := range []state.ID{1, 2} {
		row, err := s.Lookup(id)
		if err != nil || len(row) != 3 || !pool.Equal(row[1], nested(&pool, int(id-1))) {
			t.Fatal(row, err)
		}
	}
	if _, err := s.Lookup(3); err == nil {
		t.Fatal("missing state")
	}
	if _, _, err := s.Intern(nil); err == nil {
		t.Fatal("missing slots")
	}
}
func BenchmarkProjectedHit(b *testing.B) {
	var pool value.Pool
	s := WithView(WithPool(New(b.Context(), 2, 1), &pool), []int{1})
	row := state.View{0, nested(&pool, 1)}
	if _, fresh, err := s.Intern(row); !fresh || err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		row[0] += value.Int(1)
		if id, fresh, err := s.Intern(row); id != 1 || fresh || err != nil {
			b.Fatal(id, fresh, err)
		}
	}
}

func TestComputedView(t *testing.T) {
	var pool value.Pool
	s := WithComputedView(WithPool(New(t.Context(), 2, 3), &pool), func(row state.View) (value.Word, error) {
		return nested(&pool, int(row[0])), nil
	})
	s.Policy = RejectMerge
	for i := range 2 {
		row := state.View{0, nested(&pool, 1)}
		mark := pool.Mark()
		if id, fresh, err := s.Intern(row); err != nil || id != 1 || fresh != (i == 0) || mark != pool.Mark() {
			t.Fatal(id, fresh, err)
		}
		pool.Reset(0)
	}
	if _, _, err := s.Intern(state.View{0, nested(&pool, 2)}); err != ErrViewCollision {
		t.Fatal(err)
	}
}

func TestViewTarget(t *testing.T) {
	var pool value.Pool
	s := WithView(WithPool(New(t.Context(), 2, 1), &pool), []int{0})
	s.Policy = RetainTarget
	for _, i := range []int{1, 2, 1} {
		id, _, err := s.Intern(state.View{0, nested(&pool, i)})
		pool.Reset(0)
		if err != nil || id != 1 || (s.Target != nil) != (i == 2) {
			t.Fatal(i, id, err)
		}
		if i == 2 && (!s.Merged || !pool.Equal(s.Target[1], nested(&pool, 2))) {
			t.Fatal(s.Target)
		}
	}
	if !s.Merged {
		t.Fatal("lost merge history")
	}
}
