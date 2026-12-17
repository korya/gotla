package value

import (
	"slices"
	"testing"
)

func TestPool(t *testing.T) {
	var scratch Pool
	for _, tc := range []struct{ size, want int }{{12, 12}, {5, 12}, {15, 15}} {
		scratch.Alloc(Set, tc.size)
		scratch.Reset(0)
		if scratch.ScratchWords() != tc.want {
			t.Fatal("reserved scratch", scratch.ScratchWords(), tc.want)
		}
	}
	p := Pool{Strings: []string{"x", "Blue", "Red", "Green", "Yellow"}}
	for i, s := range p.Strings {
		m := Model(uint32(i))
		if KindOf(m) != Atom || p.Text(m) != s || p.Equal(m, String(uint32(i))) {
			t.Fatal(m)
		}
	}
	// A Go map is an independent oracle for keys, iteration order and multiplicity.
	for mask := 0; mask < 256; mask++ {
		ref := map[int]bool{}
		var words []Word
		for i := 7; i >= 0; i-- {
			if mask&(1<<i) != 0 {
				ref[i-4] = true
				words = append(words, Int(i-4), Int(i-4))
			}
		}
		a := p.Set(words)
		mark := p.Mark()
		slices.Reverse(words)
		b := p.Set(words)
		if a.BorrowedSince(mark) || !b.BorrowedSince(mark) || p.Keep(b).BorrowedSince(0) || Int(-1).BorrowedSince(0) {
			t.Fatal("wrong scratch lifetime", mark, a, b)
		}
		if !p.Equal(a, b) || p.Keep(a) != p.Keep(b) || len(p.Items(a)) != len(ref) || p.Equal(a, p.Tuple(words)) {
			t.Fatal(mask)
		}
		prev := -5
		for _, v := range p.Items(a) {
			i, _ := v.Int()
			if int(i) <= prev || !ref[int(i)] {
				t.Fatal(mask, i)
			}
			prev = int(i)
		}
		p.Reset(0)
	}
	if p.Retained() != 256 {
		t.Fatal(p.Retained())
	}
	// Simulate a different set at the head of the same hash chain.
	target := []Word{Int(42)}
	h := Hash(target) ^ uint64(Set)
	other := p.Keep(p.Set([]Word{Int(41)}))
	p.index[h] = other
	mark := p.Retained()
	id := p.Keep(p.Set(target))
	if id == other || p.Keep(p.Set(target)) != id {
		t.Fatal("collision")
	}
	p.Rollback(mark)
	if p.index[h] != other {
		t.Fatal("lost bucket")
	}
	key := p.Set([]Word{Int(2), Int(1)})
	f, pairs := p.Alloc(Mapping, 2)
	pairs[0], pairs[1] = key, True
	if v, ok := p.Lookup(f, p.Set([]Word{Int(1), Int(2)})); !ok || v != True {
		t.Fatal(v)
	}
	for range 40 {
		f = p.Tuple([]Word{f, f})
	}
	if text, ok := p.BoundedText(f, 1024); ok || text != "" {
		t.Fatal("unbounded expansion")
	}
}

func BenchmarkCollections(b *testing.B) {
	var p Pool
	for b.Loop() {
		s := p.Set([]Word{Int(3), Int(2), Int(1), Int(3)})
		x := p.Tuple([]Word{False, s})
		if v, ok := p.Lookup(x, Int(2)); !ok || v != s {
			b.Fatal(v)
		}
		p.Reset(0)
	}
	b.ReportMetric(2, "collections/op")
}

func TestLookupHints(t *testing.T) {
	var pool Pool
	pairs, a := pool.Alloc(Mapping, 4)
	copy(a, []Word{Int(-1), True, Int(1), False})
	pool.Hint(2, Int(1), 0)
	if got, ok := pool.Lookup(pairs, Int(1)); !ok || got != False {
		t.Fatal("mismatched key", got, ok)
	}
	pool.Hint(2, Int(1), 123)
	if got, ok := pool.Lookup(pairs, Int(1)); !ok || got != False {
		t.Fatal("stale offset", got, ok)
	}
	if _, ok := pool.Lookup(pairs, Int(2)); ok {
		t.Fatal("absent key")
	}
	words := make([]Word, 300)
	words[299] = True
	if v, ok := pool.Lookup(pool.Tuple(words), Int(300)); !ok || v != True {
		t.Fatal("long sequence")
	}
	composite, a := pool.Alloc(Mapping, 2)
	a[0], a[1] = pool.Set([]Word{Int(2), Int(3)}), True
	if v, ok := pool.Lookup(composite, pool.Set([]Word{Int(3), Int(2)})); !ok || v != True {
		t.Fatal("structural key")
	}
	if !composite.Temporary() || pool.Keep(composite).Temporary() || Int(-1).Temporary() {
		t.Fatal("borrowed value test")
	}
}
