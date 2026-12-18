package value

import (
	"slices"
	"testing"
)

func TestRelations(t *testing.T) {
	var p Pool
	var pairs []Word
	for i := range 130 {
		pairs = append(pairs, p.Keep(p.Tuple([]Word{Int(-2), Int(i)})))
	}
	if p.relations != nil {
		t.Fatal("unrelated tuples occupied the dictionary")
	}
	// Register the upper half first. Bit order must never govern iteration.
	hi := p.Keep(p.Set(pairs[64:128]))
	all := p.Keep(p.Set(pairs[:128]))
	held := p.Items(all)
	if hi&relationFlag == 0 || all&relationFlag == 0 || !slices.Equal(held, pairs[:128]) || cap(held) != 128 {
		t.Fatal("bad representation or iteration order")
	}
	for i, x := range pairs {
		member, known := p.RelationMember(hi, x)
		if !known || member != (i >= 64 && i < 128) {
			t.Fatal(i, member, known)
		}
	}
	for _, a := range [][]Word{pairs[:7], pairs[121:129], pairs[:129], append(slices.Clone(pairs[:8]), Int(0))} {
		id := p.Keep(p.Set(a))
		if id&relationFlag != 0 || !p.Equal(id, p.Set(a)) {
			t.Fatal("lost fallback", a)
		}
	}
	// Evict the view while its caller is still using it.
	for i := range 64 {
		id := p.Keep(p.Set(pairs[i : i+32]))
		if !slices.Equal(p.Items(id), pairs[i:i+32]) {
			t.Fatal(i)
		}
	}
	if !slices.Equal(held, pairs[:128]) || p.Keep(p.Set(held)) != all {
		t.Fatal("unstable view")
	}
	// Force an exact comparison against a different compressed relation.
	h := Hash(pairs[:8]) ^ uint64(Set)
	other := p.Keep(p.Set(pairs[1:9]))
	if other&relationFlag == 0 {
		t.Fatal("expected a packed relation")
	}
	forceHash(t, &p, other, h)
	lo := p.Keep(p.Set(pairs[:8]))
	if lo == other || p.Keep(p.Set(pairs[:8])) != lo || !slices.Equal(p.Items(lo), pairs[:8]) {
		t.Fatal("hash collision")
	}
}

func TestRelationRollback(t *testing.T) {
	var p Pool
	var pairs []Word
	for i := range 10 {
		pairs = append(pairs, p.Keep(p.Tuple([]Word{Int(1), Int(i)})))
	}
	first := p.Keep(p.Set(pairs[:8]))
	mark := p.Retained()
	borrowed := p.Set(pairs[:9])
	dropped := p.Keep(borrowed)
	p.Items(dropped)
	p.Rollback(mark)
	replacement := append(slices.Clone(pairs[:8]), pairs[9])
	id := p.Keep(p.Set(replacement))
	if id != dropped || !slices.Equal(p.Items(id), replacement) || !slices.Equal(p.Items(first), pairs[:8]) {
		t.Fatal("stale decoded view")
	}
	if ok, known := p.RelationMember(id, pairs[8]); !known || ok {
		t.Fatal("reused bit")
	}
	if p.Keep(borrowed) == id || !slices.Equal(p.Items(p.Keep(borrowed)), pairs[:9]) {
		t.Fatal("stale scratch handle")
	}
	p.Rollback(0)
	if len(p.relations.positions)+len(p.relations.rows)+len(p.relations.order) != 0 {
		t.Fatal("stale dictionary")
	}
}

func TestRelationProbes(t *testing.T) {
	var p Pool
	left := p.Tuple([]Word{Int(1)})
	var pairs, domain []Word
	for i := range 12 {
		right := p.Set([]Word{Int(i)})
		domain = append(domain, right)
		pair := p.Tuple([]Word{left, right})
		if i%3 != 0 {
			pairs = append(pairs, pair)
		}
		p.Keep(pair)
	}
	set := p.Set(pairs)
	p.Keep(set)
	for i, v := range domain {
		ok, known := p.RelationMember(set, p.Tuple([]Word{left, v}))
		if !known || ok != (i%3 != 0) {
			t.Fatal(i, ok, known)
		}
	}
	out, ok := p.FilterRelation(set, left, domain, nil)
	if !ok || !slices.Equal(out, []Word{domain[1], domain[2], domain[4], domain[5], domain[7], domain[8], domain[10], domain[11]}) {
		t.Fatal(out)
	}
	unseen := p.Set([]Word{Int(2)})
	if _, ok := p.FilterRelation(set, left, []Word{domain[1], unseen}, nil); ok {
		t.Fatal("uninterned right endpoint")
	}
	if _, ok := p.FilterRelation(set, p.Tuple([]Word{Int(1)}), domain, nil); ok {
		t.Fatal("uninterned left endpoint")
	}
	fresh := p.Tuple([]Word{left, unseen})
	if _, known := p.RelationMember(set, fresh); known || !p.Equal(fresh, pairs[1]) {
		t.Fatal("must compare structurally")
	}
	if _, known := p.RelationMember(p.Set(pairs), pairs[0]); known {
		t.Fatal("uninterned set")
	}
	if _, known := p.RelationMember(set, p.Tuple([]Word{Int(1)})); known {
		t.Fatal("unary tuple")
	}
}

func BenchmarkRelationFilter(b *testing.B) {
	var p Pool
	var domain, pairs []Word
	for j := range 16 {
		domain = append(domain, Int(j))
		pairs = append(pairs, p.Tuple([]Word{Int(j % 4), Int(j)}))
	}
	set := p.Keep(p.Set(pairs))
	var out [16]Word
	b.ReportAllocs()
	for b.Loop() {
		if xs, ok := p.FilterRelation(set, Int(1), domain, out[:0]); !ok || len(xs) != 4 {
			b.Fatal(xs)
		}
	}
}

func TestRelationFallbacks(t *testing.T) {
	var p Pool
	var singletons, pairs []Word
	for i := range 8 {
		singletons = append(singletons, p.Tuple([]Word{Int(i)}))
		pairs = append(pairs, p.Tuple([]Word{Int(0), Int(i)}))
	}
	unary := p.Keep(p.Set(singletons))
	if p.relations != nil || unary&relationFlag != 0 {
		t.Fatal("unary functions are not pairs")
	}
	if _, known := p.RelationMember(unary, singletons[0]); known {
		t.Fatal("unexpected relation")
	}
	set := p.Keep(p.Set(pairs))
	if _, known := p.RelationMember(Int(-1), pairs[0]); known {
		t.Fatal("non-set requires a diagnostic")
	}
	if _, known := p.FilterRelation(set, Int(0), make([]Word, 129), nil); known {
		t.Fatal("unbounded scan between polls")
	}
	if xs, known := p.FilterRelation(set, Int(-1), []Word{Int(1)}, nil); !known || len(xs) != 0 {
		t.Fatal("unknown row must be empty")
	}
	// A mapping with keys 1 and 3 has the same size as a pair.
	sparse, items := p.Alloc(Mapping, 4)
	copy(items, []Word{Int(1), Int(0), Int(3), Int(0)})
	mixed := append(slices.Clone(pairs), sparse)
	if id := p.Keep(p.Set(mixed)); id&relationFlag != 0 || !p.Equal(id, p.Set(mixed)) {
		t.Fatal("lost non-sequence")
	}
}

func TestRelationBlockReuse(t *testing.T) {
	var p Pool
	var pairs [10]Word
	for i := range pairs {
		pairs[i] = p.Keep(p.Tuple([]Word{Int(1), Int(i)}))
	}
	p.Reset(0)
	// Register the high pairs first so iteration cannot use bit order.
	first := p.Keep(p.Set(pairs[2:]))
	held := p.Items(first)
	fill := func(n int) {
		for p.Retained() < n {
			p.Keep(p.Set([]Word{Int(p.Retained())}))
			p.Reset(0)
		}
	}
	for _, mark := range []int{1023, 1024, 1025, 2047, 2048, 2049, 4095, 4096, 4097} {
		fill(mark)
		borrowed := p.Set(pairs[:9])
		id := p.Keep(borrowed)
		if stableIndex(id) != mark || id&relationFlag == 0 || !slices.Equal(p.Items(id), pairs[:9]) {
			t.Fatal("packed order", mark)
		}
		// Keep the borrowed handle live while evicting its decoded view.
		for p.Retained() < mark+len(p.relations.views) {
			p.Keep(p.Set([]Word{Int(p.Retained())}))
		}
		evict := p.Keep(p.Set(pairs[:8]))
		if !slices.Equal(p.Items(evict), pairs[:8]) || !slices.Equal(p.Items(id), pairs[:9]) {
			t.Fatal("view eviction", mark)
		}
		p.Rollback(mark)
		if len(p.relations.positions) != 8 || !slices.Equal(p.Items(first), held) {
			t.Fatal("dictionary rollback", mark)
		}
		replacement := p.Keep(p.Set(pairs[1:]))
		if replacement != id || !slices.Equal(p.Items(replacement), pairs[1:]) {
			t.Fatal("stale view", mark)
		}
		for i, pair := range pairs {
			if member, known := p.RelationMember(replacement, pair); !known || member != (i != 0) {
				t.Fatal("membership", mark, i)
			}
		}
		if p.Keep(borrowed) == replacement || !slices.Equal(p.Items(p.Keep(borrowed)), pairs[:9]) {
			t.Fatal("stale scratch handle", mark)
		}
		short := p.Keep(p.Set(pairs[:7]))
		if _, known := p.RelationMember(short, pairs[0]); known || !slices.Equal(p.Items(short), pairs[:7]) {
			t.Fatal("structural fallback", mark)
		}
		p.Rollback(mark)
		p.Reset(0)
	}
	if !slices.Equal(held, pairs[2:]) {
		t.Fatal("borrowed view changed")
	}
}
