package store

import (
	"context"
	"testing"

	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

func nested(p *value.Pool, i int) value.Word {
	x := p.Set([]value.Word{value.Int(i + 1), value.Int(i), value.Int(i)})
	return p.Tuple([]value.Word{x, x})
}
func TestComposite(t *testing.T) {
	t.Run("capacity at a retained entry boundary", testCompositeBoundary)
	t.Run("cancellation during index growth", func(t *testing.T) {
		var pool value.Pool
		var keys [24]value.Word
		for i := range keys {
			keys[i] = pool.Keep(pool.Set([]value.Word{value.Int(i)}))
			pool.Reset(0)
		}
		// The child and parent are promoted before the store observes
		// cancellation. Both promotions must be reversible across a split.
		ctx, cancel := context.WithCancel(t.Context())
		s := WithPool(New(ctx, 1, 0), &pool)
		row := state.View{nested(&pool, 42)}
		cancel()
		if id, fresh, err := s.Intern(row); err != context.Canceled || fresh || id != 0 || pool.Retained() != len(keys) {
			t.Fatal(id, fresh, err, pool.Retained())
		}
		for i, key := range keys {
			if pool.Keep(pool.Set([]value.Word{value.Int(i)})) != key {
				t.Fatal("lost value", i)
			}
		}
		retry := WithPool(New(t.Context(), 1, 0), &pool)
		if _, fresh, err := retry.Intern(row); err != nil || !fresh || pool.Retained() != len(keys)+2 {
			t.Fatal("invalid retry after rollback", err, pool.Retained())
		}
	})
	var pool value.Pool
	s := WithPool(New(t.Context(), 1, 128), &pool)
	s.hash = func([]value.Word) uint64 { return 0 }
	ids := map[int]state.ID{}
	for i := range 2048 {
		n := i % 128
		v := state.View{nested(&pool, n)}
		id, newRow, err := s.Intern(v)
		old, found := ids[n]
		if err != nil || newRow == found || found && old != id {
			t.Fatal(i, id, err)
		}
		ids[n] = id
		clear(pool.Items(v[0]))
		pool.Reset(0)
	}
	mark := pool.Retained()
	for i := range 100 {
		v := state.View{nested(&pool, i+200)}
		if _, fresh, err := s.Intern(v); err != ErrCapacity || fresh || pool.Retained() != mark {
			t.Fatal(err)
		}
		if !pool.Equal(v[0], nested(&pool, i+200)) {
			t.Fatal("borrowed candidate corrupted by rollback")
		}
		pool.Reset(0)
	}
	row, err := s.Lookup(ids[0])
	if err != nil || mark != 256 || s.Text(row, 0) != "<<{0, 1}, {0, 1}>>" {
		t.Fatal(mark, row, err)
	}
}

func testCompositeBoundary(t *testing.T) {
	var pool value.Pool
	var ids [512]state.ID
	s := WithPool(New(t.Context(), 1, 512), &pool)
	s.hash = func([]value.Word) uint64 { return 0 }
	for i := range ids {
		id, fresh, err := s.Intern(state.View{nested(&pool, i)})
		if err != nil || !fresh {
			t.Fatal(i, err)
		}
		ids[i] = id
		pool.Reset(0)
	}
	// Every row retained one set and a tuple using it twice.
	if pool.Retained() != 1024 {
		t.Fatal(pool.Retained())
	}
	for i := range 100 {
		n := len(ids) + i
		v := state.View{nested(&pool, n)}
		if _, fresh, err := s.Intern(v); err != ErrCapacity || fresh || pool.Retained() != 1024 {
			t.Fatal("capacity rollback", n, err, pool.Retained())
		}
		if !pool.Equal(v[0], nested(&pool, n)) {
			t.Fatal("borrowed candidate changed", n)
		}
		pool.Reset(0)
		for _, j := range []int{0, len(ids) - 1} {
			x := nested(&pool, j)
			id, fresh, err := s.Intern(state.View{x})
			if id != ids[j] || fresh || err != nil || pool.Retained() != 1024 {
				t.Fatal("duplicate at capacity", j, id, err)
			}
			row, err := s.Lookup(id)
			if err != nil || !pool.Equal(row[0], x) {
				t.Fatal("lost row", j, err)
			}
			pool.Reset(0)
		}
	}
}

func BenchmarkPromotion(b *testing.B) {
	ctx := b.Context()
	var retained, peak int
	row := make(state.View, 1)
	for b.Loop() {
		var pool value.Pool
		s := WithPool(New(ctx, 1, 256), &pool)
		for i := range 256 {
			row[0] = nested(&pool, i)
			if _, fresh, err := s.Intern(row); !fresh || err != nil {
				b.Fatal(err)
			}
			peak = max(peak, pool.Mark())
			pool.Reset(0)
		}
		retained = pool.Retained()
	}
	b.ReportMetric(float64(retained), "values/op")
	b.ReportMetric(float64(peak), "peak-scratch-values")
	// One state slot, two set elements, two key/value pairs. Excludes indexes.
	b.ReportMetric(7*8, "payload-B/state")
}
func BenchmarkCompositeHit(b *testing.B) {
	var pool value.Pool
	s := WithPool(New(b.Context(), 1, 1), &pool)
	row := state.View{nested(&pool, 1)}
	if _, _, e := s.Intern(row); e != nil {
		b.Fatal(e)
	}
	pool.Reset(0)
	for b.Loop() {
		row[0] = nested(&pool, 1)
		if _, fresh, e := s.Intern(row); fresh || e != nil {
			b.Fatal(e)
		}
		pool.Reset(0)
	}
	if pool.Retained() != 2 {
		b.Fatal(pool.Retained())
	}
}
