package value

import (
	"cmp"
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
	for _, n := range []int{0, 1, 3, 2} {
		q, pairs := scratch.Alloc(Mapping, 6)
		for j := 0; j < n; j++ {
			pairs[2*j], pairs[2*j+1] = Int(j+1), Int(j)
		}
		v := scratch.Keep(scratch.FinishMapping(q, n))
		scratch.Reset(0)
		if !scratch.Sequence(v) || len(scratch.Items(v)) != 2*n {
			t.Fatal("wrong tuple length", n, scratch.Items(v))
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
	forceHash(t, &p, other, h)
	mark := p.Retained()
	id := p.Keep(p.Set(target))
	if id == other || p.Keep(p.Set(target)) != id {
		t.Fatal("collision")
	}
	p.Rollback(mark)
	if p.index.head(h) != other {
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

func TestCompositeOrder(t *testing.T) {
	p := Pool{Strings: []string{"z", "a"}}
	lo, _ := Integer(MinInt)
	hi, _ := Integer(MaxInt)
	// The expected order is independent of handle allocation and string IDs.
	ordered := []Word{
		lo, Int(-1), Int(0), Int(1), hi, False, True, String(1), String(0), Model(1), Model(0),
		p.Set(nil), p.Set([]Word{Int(-1)}), p.Set([]Word{Int(0)}),
		p.Tuple(nil), p.Tuple([]Word{Int(-1)}), p.Tuple([]Word{Int(0)}),
	}
	prefix := p.Keep(p.Set([]Word{True}))
	for i, a := range ordered {
		left := p.Keep(p.Tuple([]Word{prefix, a, Int(1)}))
		for j, b := range ordered {
			// Test both equal handles and structurally equal nested values.
			for _, first := range []Word{prefix, p.Set([]Word{True})} {
				right := p.Tuple([]Word{first, b, Int(1)})
				if got := p.Compare(left, right); got != cmp.Compare(i, j) || p.Equal(left, right) != (i == j) {
					t.Fatalf("pair (%d, %d) compared as %d", i, j, got)
				}
			}
		}
	}
	// Equal nested values with different handles must not hide a later difference.
	a := p.Set([]Word{p.Tuple([]Word{Int(-1)}), p.Tuple([]Word{hi})})
	b := p.Set([]Word{p.Tuple([]Word{Int(0)}), p.Tuple([]Word{Int(-1)})})
	if p.Compare(a, b) != 1 || p.Compare(b, a) != -1 {
		t.Fatal("wrong order after equal prefix")
	}
}

func BenchmarkTupleCompare(b *testing.B) {
	var p Pool
	x := p.Keep(p.Tuple([]Word{Int(1), Int(-1)}))
	y := p.Tuple([]Word{Int(1), Int(0)})
	b.ReportAllocs()
	for b.Loop() {
		if p.Compare(x, y) != -1 {
			b.Fatal("wrong tuple order")
		}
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

func TestInternText(t *testing.T) {
	shared := make([]string, 1, 3)
	shared[0] = "literal"
	a, b := Pool{Strings: shared}, Pool{Strings: shared}
	if id, ok := a.InternText("literal"); !ok || id != String(0) {
		t.Fatal(id)
	}
	x, ok := a.InternText("A")
	if !ok || x != String(1) {
		t.Fatal(x)
	}
	a.Reset(0)
	y, ok := b.InternText("B")
	if !ok || y != x || a.Text(x) != `"A"` || b.Text(y) != `"B"` || shared[:2][1] != "" {
		t.Fatal("shared generated text")
	}
	a.textBytes = 64 << 20
	if _, ok := a.InternText("new"); ok {
		t.Fatal("missed budget")
	}
	if id, ok := a.InternText("A"); !ok || id != x {
		t.Fatal("lost existing value")
	}
}

func TestUnion(t *testing.T) {
	var p Pool
	words := []Word{Int(-1), Int(0), Int(4), p.Tuple([]Word{Int(1)}), p.Set([]Word{Int(2)})}
	domain := func(mask int) []Word {
		var a []Word
		for i, x := range words {
			if mask&(1<<i) != 0 {
				a = append(a, x)
			}
		}
		return p.Items(p.Set(a))
	}
	mark := p.Mark()
	for i := range 1 << len(words) {
		for j := range 1 << len(words) {
			a, b := domain(i), domain(j)
			left, right := slices.Clone(a), slices.Clone(b)
			got := p.Union(a, b)
			want := p.Set(slices.Concat(left, right))
			if !p.Equal(got, want) || !slices.Equal(a, left) || !slices.Equal(b, right) {
				t.Fatal(i, j)
			}
			p.Reset(mark)
		}
	}
}

func BenchmarkUnion(b *testing.B) {
	var p Pool
	var left, right []Word
	for i := range 24 {
		left = append(left, Int(2*i))
		right = append(right, Int(3*i))
	}
	b.ReportAllocs()
	for b.Loop() {
		if len(p.Items(p.Union(left, right))) != 40 {
			b.Fatal("wrong cardinality")
		}
		p.Reset(0)
	}
}

func BenchmarkInternText(b *testing.B) {
	var p Pool
	p.InternText("generated")
	b.ReportAllocs()
	for b.Loop() {
		if v, ok := p.InternText("generated"); !ok || v != String(0) {
			b.Fatal(v, ok)
		}
	}
}
