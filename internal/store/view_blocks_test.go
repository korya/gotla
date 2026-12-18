package store

import (
	"math"
	"testing"

	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

func TestProjectedBlocks(t *testing.T) {
	// Stop exactly at the end of a block. A rejected fresh key must
	// allocate neither another block nor a retained value.
	const count = 4*4096 - 16
	t.Run("concrete block too wide", func(t *testing.T) {
		// Exercise admission without constructing an impossibly wide row.
		s := New(t.Context(), 1, 0)
		s.concreteWidth = math.MaxInt/8/16 + 1
		if _, fresh, err := s.Intern(state.View{value.Int(0)}); err != ErrCapacity || fresh || s.count != 0 || len(s.blocks) != 0 {
			t.Fatal("admitted a key without room for its representative", err)
		}
	})
	for _, mode := range []string{"slots", "computed"} {
		t.Run(mode, func(t *testing.T) {
			var pool value.Pool
			c := WithPool(New(t.Context(), 3, count), &pool)
			s := WithView(c, []int{2})
			if mode == "computed" {
				s = WithComputedView(c, func(row state.View) (value.Word, error) {
					return pool.Tuple(row[2:]), nil
				})
			}
			var first state.View
			for i := range count {
				row := state.View{value.Int(i), nested(&pool, i), value.Int(i)}
				id, fresh, err := s.Intern(row)
				if err != nil || !fresh || int(id) != i+1 {
					t.Fatal(i, id, err)
				}
				pool.Reset(0)
				if i == 0 {
					first, err = s.Lookup(id)
					if err != nil {
						t.Fatal(err)
					}
				}
			}
			if cap(first) != len(first) || first[0] != value.Int(0) {
				t.Fatal("first borrowed row changed")
			}
			_ = append(first, value.Int(-1))
			for i := range count {
				row, err := s.Lookup(state.ID(i + 1))
				if err != nil || len(row) != 3 || cap(row) != 3 || row[0] != value.Int(i) ||
					!pool.Equal(row[1], nested(&pool, i)) || row[2] != value.Int(i) {
					t.Fatal("wrong concrete representative", i, err)
				}
				pool.Reset(0)
			}
			mark := pool.Retained()
			if _, fresh, err := s.Intern(state.View{0, 0, value.Int(count)}); err != ErrCapacity || fresh {
				t.Fatal("expected capacity error", err)
			}
			if len(s.concrete) != len(s.blocks) || pool.Retained() != mark {
				t.Fatal("expected one concrete block per key block", len(s.concrete), len(s.blocks))
			}
			s.Policy = RejectMerge
			row := state.View{0, nested(&pool, count), value.Int(count - 1)}
			if _, _, err := s.Intern(row); err != ErrViewCollision {
				t.Fatal(err)
			}
			s.Policy = RetainTarget
			id, fresh, err := s.Intern(row)
			if err != nil || fresh || id != count || !s.Merged {
				t.Fatal(id, err)
			}
			pool.Reset(0)
			got, err := s.Lookup(id)
			if err != nil || len(s.Target) != 3 || !pool.Equal(s.Target[1], nested(&pool, count)) ||
				!pool.Equal(got[1], nested(&pool, count-1)) {
				t.Fatal("merged target replaced the first representative", err)
			}
		})
	}
}

func BenchmarkProjectedBlocks(b *testing.B) {
	const count = 16384
	ctx := b.Context()
	fill := func(b *testing.B) *Projected {
		s := WithView(WithPool(New(ctx, 4, count), &value.Pool{}), []int{2, 3})
		row := make(state.View, 4)
		for i := range count {
			row[0], row[2] = value.Int(i), value.Int(i)
			if _, fresh, err := s.Intern(row); err != nil || !fresh {
				b.Fatal(i, err)
			}
		}
		return s
	}
	b.Run("admit", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			fill(b)
		}
	})
	b.Run("lookup", func(b *testing.B) {
		s := fill(b)
		b.ReportAllocs()
		for b.Loop() {
			for i := range count {
				if row, err := s.Lookup(state.ID(i + 1)); err != nil || row[0] != value.Int(i) {
					b.Fatal(i, err)
				}
			}
		}
	})
}
