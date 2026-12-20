package store

import (
	"context"
	"slices"
	"testing"

	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

func TestCompact(t *testing.T) {
	t.Run("stable IDs through conversion and overflow", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		const limit = packThreshold + 4
		var pool value.Pool
		s := WithPacking(WithPool(New(ctx, 5, limit), &pool))
		// Force nonzero tags in both stores. A prefix hit must return the
		// original ID even when the suffix is full.
		s.base.hash = func(row []value.Word) uint64 { return value.Hash(row) | 1<<63 }
		row := func(i int) state.View {
			return state.View{value.Int(i), value.Bool(i%2 == 0), value.String(uint32(i % 19)), nested(&pool, i%7), value.Int(-12)}
		}
		for i := range packThreshold {
			id, fresh, err := s.Intern(row(i))
			if err != nil || !fresh || int(id) != i+1 {
				t.Fatal(i, id, fresh, err)
			}
			pool.Reset(0)
		}
		before, _ := s.Lookup(1)
		saved := slices.Clone(before)
		if id, fresh, err := s.Intern(row(0)); err != nil || fresh || id != 1 || s.base.width != 1 || !slices.Equal(saved, before) {
			t.Fatal(id, fresh, err)
		}
		borrowed, err := s.Lookup(1)
		if err != nil || s.Text(borrowed, 3) != "<<{0, 1}, {0, 1}>>" {
			t.Fatal(borrowed, err)
		}
		// Force a high-bit overflow, then add another fitting key and
		// one with a change below the sampled low bit.
		extra := []state.View{row(packThreshold), row(-1), row(packThreshold + 1), row(0)}
		extra[3][4] = value.Int(-11)
		for j, v := range extra {
			id, fresh, err := s.Intern(v)
			if err != nil || !fresh || int(id) != packThreshold+j+1 || (s.suffix != nil) != (j >= 1) {
				t.Fatal(j, id, fresh, err)
			}
		}
		if !slices.Equal(saved, borrowed) {
			t.Fatal("expansion invalidated its source")
		}
		for j, v := range extra {
			id, fresh, err := s.Intern(v)
			got, e := s.Lookup(id)
			if err != nil || fresh || int(id) != packThreshold+j+1 || e != nil || !pool.Equal(got[3], v[3]) {
				t.Fatal(j, id, err, e)
			}
		}
		for i := packThreshold - 1; i >= 0; i-- {
			v := row(i)
			id, fresh, err := s.Intern(v)
			got, e := s.Lookup(id)
			if err != nil || fresh || int(id) != i+1 || e != nil {
				t.Fatal(i, id, err, e)
			}
			for j, x := range v {
				if !pool.Equal(got[j], x) {
					t.Fatal(i, j, got, v)
				}
			}
			pool.Reset(0)
		}
		for _, id := range []state.ID{0, limit + 1} {
			if _, err := s.Lookup(id); err == nil {
				t.Fatal(id)
			}
		}
		if _, _, err := s.Intern(nil); err != errWidth {
			t.Fatal(err)
		}
		mark := pool.Retained()
		v := row(99)
		v[3] = nested(&pool, 99)
		if id, fresh, err := s.Intern(v); id != 0 || fresh || err != ErrCapacity || pool.Retained() != mark {
			t.Fatal(id, fresh, err)
		}
		cancel()
		if id, fresh, err := s.Intern(row(0)); id != 0 || fresh || err != context.Canceled {
			t.Fatal(id, fresh, err)
		}
	})
	t.Run("full word and collisions at capacity", func(t *testing.T) {
		s := WithPacking(WithPool(New(t.Context(), 2, 3), new(value.Pool)))
		s.base.hash = func([]value.Word) uint64 { return 0 }
		// Two 32-bit fields exactly fill one key. The last value uses bit 63.
		hi := value.String(1<<31 | 1)
		lo := value.String(0)
		rows := []state.View{{lo, lo}, {hi, hi}, {lo, hi}}
		for _, v := range rows {
			if _, fresh, err := s.Intern(v); err != nil || !fresh {
				t.Fatal(v, err)
			}
		}
		if err := s.convert(); err != nil || s.fields == nil {
			t.Fatal(err)
		}
		for i, v := range rows {
			id, fresh, err := s.Intern(v)
			got, e := s.Lookup(id)
			if err != nil || e != nil || fresh || int(id) != i+1 || !slices.Equal(got, v) {
				t.Fatal(i, got, id, err, e)
			}
		}
		for _, v := range []state.View{{hi, lo}, {value.False, lo}} {
			if id, fresh, err := s.Intern(v); err != ErrCapacity || id != 0 || fresh || s.suffix != nil {
				t.Fatal(id, fresh, err)
			}
		}
	})
	t.Run("wide sample stays unpacked", func(t *testing.T) {
		s := WithPacking(WithPool(New(t.Context(), 2, 0), new(value.Pool)))
		for i := range packThreshold + 1 {
			if _, fresh, err := s.Intern(state.View{value.Int(i - 1), value.Int(i)}); !fresh || err != nil {
				t.Fatal(i, err)
			}
		}
		if !s.tried || s.fields != nil || s.base.width != 2 {
			t.Fatal("unrepresentable sample packed")
		}
	})
	t.Run("interrupted conversion keeps old IDs", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		s := WithPacking(WithPool(New(ctx, 2, 0), new(value.Pool)))
		for i := range packThreshold {
			if _, _, err := s.Intern(state.View{value.Int(i), value.True}); err != nil {
				t.Fatal(err)
			}
		}
		cancel()
		if _, _, err := s.Intern(state.View{0, value.True}); err != context.Canceled {
			t.Fatal(err)
		}
		got, err := s.Lookup(packThreshold)
		if err != nil || got[0] != value.Int(packThreshold-1) || s.base.width != 2 {
			t.Fatal(got, err)
		}
	})
}

func compactFixture(b *testing.B) (*Compact, state.View) {
	b.Helper()
	s := WithPacking(WithPool(New(b.Context(), 5, 0), new(value.Pool)))
	row := compactRow()
	for i := range packThreshold + 1 {
		row[0] = value.Int(i)
		if _, fresh, err := s.Intern(row); err != nil || !fresh {
			b.Fatal(i, err)
		}
	}
	if s.fields == nil || s.suffix != nil {
		b.Fatal("expected packed rows")
	}
	return s, row
}

func compactRow() state.View {
	return state.View{0, value.True, value.String(3), value.Int(17), value.False}
}

func BenchmarkCompact(b *testing.B) {
	s, row := compactFixture(b)
	b.ReportAllocs()
	for b.Loop() {
		for i := range 4096 {
			row[0] = value.Int(i)
			id, fresh, err := s.Intern(row)
			if err != nil || fresh || id != state.ID(i+1) {
				b.Fatal(i, id, err)
			}
			got, err := s.Lookup(id)
			if err != nil || !slices.Equal(got, row) {
				b.Fatal(i, got, err)
			}
		}
	}
}

func BenchmarkCompactHit(b *testing.B) {
	s, row := compactFixture(b)
	b.ReportAllocs()
	for b.Loop() {
		for i := range 4096 {
			row[0] = value.Int(i)
			if id, fresh, err := s.Intern(row); err != nil || fresh || id != state.ID(i+1) {
				b.Fatal(i, id, fresh, err)
			}
		}
	}
}

func BenchmarkCompactLookup(b *testing.B) {
	s, _ := compactFixture(b)
	b.ReportAllocs()
	for b.Loop() {
		for i := range 4096 {
			if row, err := s.Lookup(state.ID(i + 1)); err != nil || row[0] != value.Int(i) {
				b.Fatal(i, row, err)
			}
		}
	}
}

func BenchmarkCompactInsert(b *testing.B) { benchCompactGrowth(b, false) }
func BenchmarkCompactMixed(b *testing.B)  { benchCompactGrowth(b, true) }

func benchCompactGrowth(b *testing.B, mixed bool) {
	const count = 2 * packThreshold
	for _, mode := range []string{"flat", "packed", "spill"} {
		b.Run(mode, func(b *testing.B) {
			row := compactRow()
			var base *Composite
			var packed *Compact
			b.ReportAllocs()
			for b.Loop() {
				base = WithPool(New(b.Context(), len(row), 0), new(value.Pool))
				insert := base.Intern
				if mode != "flat" {
					packed = WithPacking(base)
					insert = packed.Intern
				}
				for i := range count {
					row[0] = value.Int(i)
					if mode == "spill" && i == packThreshold+1 {
						row[0] = value.Int(-1)
					}
					if id, fresh, err := insert(row); err != nil || !fresh || id != state.ID(i+1) {
						b.Fatal(i, id, fresh, err)
					}
					if mixed && i%2 == 1 {
						// The repeated key always belongs to the original prefix.
						row[0] = value.Int(i / 2)
						if id, fresh, err := insert(row); err != nil || fresh || id != state.ID(i/2+1) {
							b.Fatal(i, id, fresh, err)
						}
					}
				}
			}
			bytes := storePayload(base.Store)
			if packed != nil {
				if packed.fields == nil || (packed.suffix != nil) != (mode == "spill") {
					b.Fatal("unexpected storage layout")
				}
				if packed.suffix != nil {
					if base.count != packThreshold+1 || packed.suffix.count != count-base.count {
						b.Fatal("unexpected spill boundary")
					}
					bytes += storePayload(packed.suffix)
				}
			}
			b.ReportMetric(float64(bytes)/count, "payload-B/state")
		})
	}
}
