package value

import (
	"context"
	"errors"
	"testing"
)

func renderPool(ctx context.Context) *Pool {
	p := &Pool{Strings: []string{"z", "a"}}
	p.Track(map[string]int{"z": 0, "a": 1}, ctx)
	return p
}

func renderPair(p *Pool) Word {
	a := []Word{Int(1), Int(2)}
	return p.Tuple([]Word{p.MarkForm(p.Set(a), Interval, nil), p.Set(a)})
}

func TestOccurrence(t *testing.T) {
	p := renderPool(t.Context())
	save := func(x Word) Word {
		v, err := p.RetainOccurrence(x)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	check := func(x Word, want string) {
		t.Helper()
		if text, ok, err := p.ModelText(x, 1<<20, false); err != nil || !ok || text != want {
			t.Fatal(text, err)
		}
	}
	x := renderPair(p)
	check(x, "<<1..2, {1, 2}>>")
	v := save(x)
	p.Reset(0)
	check(v, "<<1..2, {1, 2}>>")
	a, b := p.Items(v)[1], p.Items(v)[3]
	if a == b || !p.Equal(a, b) || p.Compare(a, b) != 0 || p.Keep(a) != p.Keep(b) || Hash([]Word{p.Keep(a)}) != Hash([]Word{p.Keep(b)}) {
		t.Fatal(a, b)
	}
	if i, ok := p.Ordinal(a); !ok || i != stableIndex(b) {
		t.Fatal(i, ok)
	}
	updated := save(p.WithValue(v, 1, b))
	if !p.Equal(v, updated) || p.SameOccurrence(v, updated) {
		t.Fatal("lost equal replacement")
	}
	check(updated, "<<{1, 2}, {1, 2}>>")
	check(v, "<<1..2, {1, 2}>>")
	for _, n := range []int{-1, -12345, 1 << 59} {
		if p.Keep(Int(n)) != Int(n) || Int(n).decorated() {
			t.Fatal(n)
		}
	}
	// Scratch at the same ordinal must not inherit an interval tag.
	p.Reset(0)
	check(p.Set([]Word{Int(1), Int(2)}), "{1, 2}")
	var pairs []Word
	for j := 0; j < 12; j++ {
		pairs = append(pairs, p.Tuple([]Word{Int(j), a}))
	}
	rel := save(p.Set(pairs))
	p.Reset(0)
	if p.Keep(rel)&relationFlag == 0 {
		t.Fatal("not packed")
	}
	for _, pair := range p.Items(rel) {
		if member, known := p.RelationMember(rel, pair); !known || !member {
			t.Fatal(member, known)
		}
		check(p.Items(pair)[3], "1..2")
	}
}

func TestRenderLimits(t *testing.T) {
	p := renderPool(t.Context())
	v := renderPair(p)
	if _, ok, err := p.ModelText(v, 5, false); ok || err != nil {
		t.Fatal(ok, err)
	}
	if _, err := p.Enumeration([]Word{String(0), String(1)}); err != nil {
		t.Fatal(err)
	}
	word, _ := p.InternText("runtime")
	if _, err := p.Enumeration([]Word{String(0), word}); !errors.Is(err, ErrRenderingEvidence) {
		t.Fatal(err)
	}
	if p.Charge(p.rendering.remaining) != nil || p.Charge(1) != ErrRenderingStorage {
		t.Fatal("metadata budget")
	}
	if _, err := p.RetainOccurrence(v); err != ErrRenderingStorage {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	p = renderPool(ctx)
	v = renderPair(p)
	cancel()
	if _, err := p.RetainOccurrence(v); err != context.Canceled {
		t.Fatal(err)
	}
}

func TestRenderSharing(t *testing.T) {
	p := renderPool(t.Context())
	pairs := []Word{String(1), Int(2), String(0), Int(1)}
	x, items := p.Alloc(Mapping, 4)
	copy(items, []Word{String(0), Int(1), String(1), Int(2)})
	p.MarkForm(x, Record, pairs)
	copyPool := renderPool(t.Context())
	from, to, err := copyPool.CopyDisplay(p, []Word{x}, []Word{x})
	if err != nil {
		t.Fatal(err)
	}
	copyPool.Normalize(from[0])
	a, _, _ := copyPool.ModelText(to[0], 1024, false)
	b, _, _ := p.ModelText(x, 1024, false)
	if a != "[z |-> 1, a |-> 2]" || b != "[a |-> 2, z |-> 1]" {
		t.Fatal(a, b)
	}
	if _, ok := copyPool.InternText("generated"); !ok || len(p.Strings) != 2 {
		t.Fatal("shared string mutation")
	}
}

func BenchmarkRenderValue(b *testing.B) {
	p := renderPool(b.Context())
	v, err := p.RetainOccurrence(renderPair(p))
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if text, ok, err := p.ModelText(v, 1024, false); !ok || err != nil || text != "<<1..2, {1, 2}>>" {
			b.Fatal(text, err)
		}
	}
}

func BenchmarkRenderPromotion(b *testing.B) {
	p := renderPool(b.Context())
	b.ReportAllocs()
	for b.Loop() {
		if p.rendering.remaining < 1<<18 {
			p = renderPool(b.Context())
		}
		if _, err := p.RetainOccurrence(renderPair(p)); err != nil {
			b.Fatal(err)
		}
		p.Reset(0)
	}
}

func TestOccurrenceSharedChildren(t *testing.T) {
	p := renderPool(t.Context())
	a, b := renderPair(p), renderPair(p)
	for range 50 {
		a = p.Tuple([]Word{a, a})
		b = p.Tuple([]Word{b, b})
	}
	p.Normalize(a)
	p.Normalize(b)
	if !p.SameOccurrence(a, b) {
		t.Fatal("different forms for the same shared tree")
	}
	p.slot(a).unknown = true
	if _, err := p.RetainOccurrence(a); err != ErrRenderingEvidence {
		t.Fatal(err)
	}
}

func BenchmarkRenderDepth(b *testing.B) {
	p := renderPool(b.Context())
	x := Int(17)
	for range 128 {
		x = p.Tuple([]Word{x})
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, ok, err := p.ModelText(x, 1024, false); err != nil || !ok {
			b.Fatal(err)
		}
	}
}
