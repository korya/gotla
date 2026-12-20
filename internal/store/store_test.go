package store

import (
	"context"
	"slices"
	"testing"

	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

func TestStore(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	s := New(ctx, 2, 5000)
	s.hash = func([]value.Word) uint64 { return 7 }
	scratch := state.View{0, value.True}
	first, ok, err := s.Intern(scratch)
	if first != 1 || !ok || err != nil {
		t.Fatal(first, ok, err)
	}
	borrowed, _ := s.Lookup(first)
	for i := 1; i < 5000; i++ {
		scratch[0] = value.Word(i * 4)
		id, ok, err := s.Intern(scratch)
		if err != nil || !ok || int(id) != i+1 {
			t.Fatal(i, id, ok, err)
		}
	}
	if borrowed[0] != 0 {
		t.Fatal("lookup invalidated")
	}
	for i := 0; i < 5000; i++ {
		scratch[0] = value.Word(i * 4)
		id, ok, err := s.Intern(scratch)
		if err != nil || ok || int(id) != i+1 {
			t.Fatal(i, id, ok, err)
		}
	}
	if _, _, err := s.Intern(state.View{0, value.False}); err != ErrCapacity {
		t.Fatal(err)
	}
	if _, _, err := s.Intern(nil); err == nil {
		t.Fatal("accepted wrong width")
	}
	for _, id := range []state.ID{0, 5001} {
		if _, err := s.Lookup(id); err == nil {
			t.Fatal(id)
		}
	}
	cancel()
	if _, _, err := s.Intern(scratch); err != context.Canceled {
		t.Fatal(err)
	}
}

func TestBlocks(t *testing.T) {
	for _, i := range []uint32{0, 15, 16, 47, 48, 4079, 4080, 8175, 8176, 1<<32 - 2} {
		b, offset, n := address(i)
		if offset >= n || offset < 0 || n > 4096 {
			t.Fatal(i, b, offset, n)
		}
		start := n - 16
		if b >= 8 {
			start += (b - 8) * 4096
		}
		if start+offset != int(i) {
			t.Fatal(i, b, offset, n)
		}
	}
}

func benchStore(b *testing.B, hit, mix bool) {
	ctx := b.Context()
	rows := make([][2]value.Word, 4096)
	for i := range rows {
		rows[i] = [2]value.Word{value.Word(i * 4), value.True}
	}
	build := func(s *Store, fresh bool) {
		for i := range rows {
			id, ok, err := s.Intern(rows[i][:])
			if ok != fresh || err != nil || int(id) != i+1 {
				b.Fatal(id, ok, err)
			}
		}
	}
	s := New(ctx, 2, 0)
	build(s, true)
	for b.Loop() {
		if !hit {
			s = New(ctx, 2, 0)
			build(s, true)
		}
		if hit || mix {
			build(s, false)
		}
	}
	b.ReportMetric(float64(storePayload(s))/float64(s.count), "payload-B/state")
}

func storePayload(s *Store) int {
	bytes := 4 * cap(s.slots)
	for _, row := range s.blocks {
		bytes += 8 * cap(row)
	}
	return bytes
}

func BenchmarkInsert(b *testing.B) { benchStore(b, false, false) }
func BenchmarkHit(b *testing.B)    { benchStore(b, true, false) }
func BenchmarkMixed(b *testing.B)  { benchStore(b, false, true) }

// A deliberately different implementation of the two-slot contract.
type mapStore struct {
	index map[[2]value.Word]state.ID
	rows  [][2]value.Word
}

func (m *mapStore) Intern(row state.View) (state.ID, bool, error) {
	key := [2]value.Word(row)
	if id, ok := m.index[key]; ok {
		return id, false, nil
	}
	m.rows = append(m.rows, key)
	id := state.ID(len(m.rows))
	m.index[key] = id
	return id, true, nil
}

func (m *mapStore) Lookup(id state.ID) (state.View, error) {
	return m.rows[id-1][:], nil
}

func TestStoreContract(t *testing.T) {
	type visited interface {
		Intern(state.View) (state.ID, bool, error)
		Lookup(state.ID) (state.View, error)
	}
	const prefix = packThreshold + 1
	for name, s := range map[string]visited{
		"map":     &mapStore{index: make(map[[2]value.Word]state.ID)},
		"flat":    New(t.Context(), 2, 0),
		"compact": WithPacking(WithPool(New(t.Context(), 2, 0), new(value.Pool))),
	} {
		t.Run(name, func(t *testing.T) {
			candidate := state.View{0, value.True}
			intern := func(n, want int, newRow bool) {
				t.Helper()
				candidate[0] = value.Int(n)
				id, fresh, err := s.Intern(candidate)
				if err != nil || fresh != newRow || int(id) != want {
					t.Fatalf("Intern(%d) = (%d, %t, %v), want (%d, %t, nil)", n, id, fresh, err, want, newRow)
				}
			}
			lookup := func(id int) state.View {
				t.Helper()
				row, err := s.Lookup(state.ID(id))
				if err != nil {
					t.Fatal(id, err)
				}
				return row
			}
			intern(0, 1, true)
			first := lookup(1)
			for i := 1; i < prefix; i++ {
				intern(i, i+1, true)
			}
			if !slices.Equal(first, state.View{0, value.True}) {
				t.Fatal("conversion invalidated first row", first)
			}
			if c, ok := s.(*Compact); ok && (c.fields == nil || c.suffix != nil) {
				t.Fatal("expected packed prefix")
			}

			// Keep a decoded source alive across overflow and both kinds of hit.
			source := lookup(2)
			intern(-1, prefix+1, true)
			intern(prefix, prefix+2, true)
			intern(1, 2, false)
			intern(-1, prefix+1, false)
			intern(prefix, prefix+2, false)
			if !slices.Equal(source, state.View{value.Int(1), value.True}) {
				t.Fatal("insertion invalidated decoded source", source)
			}
			if c, ok := s.(*Compact); ok && (c.base.count != prefix || c.suffix == nil || c.suffix.count != 2) {
				t.Fatal("unexpected prefix or suffix length")
			}

			for id := prefix + 2; id >= 1; id-- {
				n := id - 1
				switch id {
				case prefix + 1:
					n = -1
				case prefix + 2:
					n = prefix
				}
				intern(n, id, false)
				if row := lookup(id); !slices.Equal(row, candidate) {
					t.Fatal(id, row, candidate)
				}
			}
		})
	}
}
