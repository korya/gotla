package store

import (
	"testing"

	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

func renameUnder(s *Symmetric, x value.Word, index int) value.Word {
	clear(s.memo)
	s.permutation = index
	for dst, src := range s.permutations[index] {
		s.image[src] = s.symbols[dst]
	}
	return s.rename(x)
}

func TestRenameCache(t *testing.T) {
	t.Run("collisions and eviction", func(t *testing.T) {
		s, a := columnStore(t, 1)
		p := s.pool
		// Find two real handles that address the same slot for b <-> c.
		seen := make(map[uint64]value.Word)
		var x, y value.Word
		for i := 0; i <= 1<<renameBits; i++ {
			y = p.Keep(p.Tuple([]value.Word{a[1], value.Int(i)}))
			p.Reset(0)
			slot := renameSlot(y, 1)
			if x = seen[slot]; x != 0 {
				break
			}
			seen[slot] = y
		}
		if x == 0 {
			t.Fatal("no collision")
		}
		for _, input := range []value.Word{x, y, x} {
			out := renameUnder(s, input, 1)
			p.Reset(0)
			if out.Temporary() || p.Items(out)[1] != a[2] || p.Items(out)[3] != p.Items(input)[3] {
				t.Fatal(input, out)
			}
			before := s.cache.remaining
			if renameUnder(s, input, 1) != out || s.cache.remaining != before || p.Mark() != 0 {
				t.Fatal("missed repeated rename")
			}
			if v := renameUnder(s, input, 2); p.Items(v)[1] != a[0] {
				t.Fatal("reused a different permutation", p.Text(v))
			}
			p.Reset(0)
		}
	})
	t.Run("scratch reuse and budget exhaustion", func(t *testing.T) {
		s, a := columnStore(t, 1)
		p := s.pool
		for _, atom := range []value.Word{a[1], a[2]} {
			input := p.Set([]value.Word{atom})
			out := renameUnder(s, input, 1)
			if p.Items(out)[0] == atom || s.cache.table != nil {
				t.Fatal("cached borrowed input")
			}
			p.Reset(0)
		}
		inner := p.Keep(p.Set(a[1:2]))
		outer := p.Keep(p.Tuple([]value.Word{inner}))
		p.Reset(0)
		s.cache.table = new([1 << renameBits]renameEntry)
		s.cache.remaining = 6 // exactly one singleton
		before := p.Retained()
		for range 2 {
			out := renameUnder(s, outer, 1)
			if !out.Temporary() || p.Items(out)[1].Temporary() || p.Text(out) != "<<{c}>>" ||
				s.cache.remaining != 0 || p.Retained() != before+1 {
				t.Fatal("budget or nested rename", out, p.Retained(), s.cache.remaining)
			}
			p.Reset(0)
		}
		// A small parent may not smuggle an oversized child into the pool.
		items := make([]value.Word, maxRenameCost)
		items[0] = a[1]
		root := p.Keep(p.Tuple([]value.Word{p.Tuple(items)}))
		p.Reset(0)
		s.cache.remaining = renameBudget
		before = p.Retained()
		if out := renameUnder(s, root, 1); !out.Temporary() || p.Retained() != before || s.cache.remaining != renameBudget {
			t.Fatal("oversized child promoted")
		}
	})
	t.Run("rejected candidates and borrowed images", func(t *testing.T) {
		s, a := columnStore(t, 2)
		s.limit = 1
		p := s.pool
		input := p.Keep(p.Set(a[2:]))
		p.Reset(0)
		for i := range 3 {
			row := state.View{input, p.Tuple([]value.Word{value.Int(i)})}
			id, fresh, err := s.Intern(row)
			if i == 0 {
				if err != nil || !fresh || id != 1 {
					t.Fatal(id, fresh, err)
				}
			} else if err != ErrCapacity || fresh {
				t.Fatal(err)
			}
			p.Reset(0)
		}
		before := p.Retained()
		for _, e := range s.cache.table {
			if e.input.Temporary() || e.output.Temporary() {
				t.Fatal("borrowed cache entry")
			}
		}
		images := 0
		if err := s.Images(1, func(row state.View) error {
			images++
			if p.Text(row[1]) != "<<0>>" {
				t.Fatal(row)
			}
			return nil
		}); err != nil || images != 6 || p.Retained() != before || p.Mark() != 0 {
			t.Fatal(err, images)
		}
		row := state.View{input, p.Tuple([]value.Word{value.Int(0)})}
		if id, fresh, err := s.Intern(row); err != nil || fresh || id != 1 || p.Text(s.Store.row(id)[0]) != "{a}" {
			t.Fatal("cached image invalid after rollback", id, fresh, err)
		}
	})
}

func BenchmarkRenameCache(b *testing.B) {
	s, a := symmetryFixture(b.Context(), 1)
	shared := s.pool.Keep(s.pool.Tuple([]value.Word{s.pool.Set([]value.Word{a[2], a[4]}), a[1]}))
	row := state.View{a[2], shared}
	if _, _, err := s.Intern(row); err != nil {
		b.Fatal(err)
	}
	s.pool.Reset(0)
	for b.Loop() {
		if id, fresh, err := s.Intern(row); err != nil || fresh || id != 1 {
			b.Fatal(id, fresh, err)
		}
	}
}
