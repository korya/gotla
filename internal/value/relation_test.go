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
	p.index[h] = hi
	lo := p.Keep(p.Set(pairs[:8]))
	if lo == hi || p.Keep(p.Set(pairs[:8])) != lo || !slices.Equal(p.Items(lo), pairs[:8]) {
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
