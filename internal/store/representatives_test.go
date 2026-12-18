package store

import (
	"context"
	"testing"

	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

// Each operation admits or reads a batch spanning two full 4096-row
// blocks after the initial smaller blocks. Only the first slot can move.
func BenchmarkRepresentatives(b *testing.B) {
	const count = 16384
	ctx := b.Context()
	groups := [][]value.Word{{value.Model(0), value.Model(1)}}
	newStore := func() *Symmetric {
		pool := &value.Pool{Strings: []string{"a", "b"}}
		return WithSymmetry(WithPool(New(ctx, 2, count), pool), groups)
	}
	for _, mode := range []string{"identity", "mixed", "renamed"} {
		rows := make([][2]value.Word, count)
		for i := range rows {
			atom := groups[0][0]
			if mode == "renamed" || mode == "mixed" && i%2 == 1 {
				atom = groups[0][1]
			}
			rows[i] = [2]value.Word{atom, value.Int(i)}
		}
		fill := func(b *testing.B, s *Symmetric) {
			for i := range rows {
				if id, fresh, err := s.Intern(rows[i][:]); err != nil || !fresh || id != state.ID(i+1) {
					b.Fatal(i, id, fresh, err)
				}
			}
		}
		b.Run("admit/"+mode, func(b *testing.B) {
			for b.Loop() {
				fill(b, newStore())
			}
		})
		b.Run("lookup/"+mode, func(b *testing.B) {
			s := newStore()
			fill(b, s)
			for b.Loop() {
				for i := range rows {
					got, err := s.Lookup(state.ID(i + 1))
					if err != nil || got[0] != rows[i][0] || got[1] != rows[i][1] {
						b.Fatal(i, err)
					}
				}
			}
		})
	}
}

func TestRepresentativeAdmission(t *testing.T) {
	// At capacity both sequences are exactly full. An extra append to
	// either one would allocate a block, even if no state referenced it.
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	p := &value.Pool{Strings: []string{"a", "b"}}
	a, b := value.Model(0), value.Model(1)
	s := WithSymmetry(WithPool(New(ctx, 2, 48), p), [][]value.Word{{a, b}})
	s.hash = func([]value.Word) uint64 { return 0 }
	for i := range 48 {
		first, other := a, b
		if i >= 16 && i < 32 {
			first, other = b, a
		}
		id, fresh, err := s.Intern(state.View{first, value.Int(i)})
		if err != nil || !fresh || id != state.ID(i+1) {
			t.Fatal(i, id, fresh, err)
		}
		if i == 15 && len(s.concrete.rows) != 0 {
			t.Fatal("identity winners allocated extra rows")
		}
		if got, fresh, err := s.Intern(state.View{other, value.Int(i)}); err != nil || fresh || got != id {
			t.Fatal(i, got, fresh, err)
		}
	}

	check := func() {
		t.Helper()
		r := &s.concrete
		if s.Store.count != 48 || len(r.index) != 2 || r.saved != 16 || len(r.rows) != 1 {
			t.Fatalf("states %d, index blocks %d, saved %d, row blocks %d", s.Store.count, len(r.index), r.saved, len(r.rows))
		}
		for id := state.ID(1); id <= 48; id++ {
			var entry uint32
			want := a
			if id > 16 && id <= 32 {
				entry = uint32(id - 16)
				want = b
			}
			row, err := s.Lookup(id)
			if err != nil || r.entry(id) != entry || row[0] != want || row[1] != value.Int(int(id)-1) {
				t.Fatalf("ID %d has wrong first arrival: %v, %v", id, row, err)
			}
		}
	}
	check()
	for _, tt := range []struct {
		row  state.View
		want error
	}{
		{state.View{b, value.Int(48)}, ErrCapacity},
		{state.View{a}, errWidth},
	} {
		if id, fresh, err := s.Intern(tt.row); err != tt.want || fresh || id != 0 {
			t.Fatal(id, fresh, err)
		}
		check()
	}
	if id, fresh, err := s.Intern(state.View{a, value.Int(16)}); err != nil || fresh || id != 17 {
		t.Fatal(id, fresh, err)
	}
	check()
	cancel()
	if id, fresh, err := s.Intern(state.View{b, value.Int(48)}); err != context.Canceled || fresh || id != 0 {
		t.Fatal(id, fresh, err)
	}
	check()
}
