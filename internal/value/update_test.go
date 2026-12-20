package value

import "testing"

func TestUpdateCache(t *testing.T) {
	var p Pool
	base := p.Keep(p.Tuple([]Word{Int(1), Int(2)}))
	mark := p.Mark()
	n := p.Retained()
	original := p.WithValue(base, 1, Int(-3))
	if !original.Temporary() || p.Retained() != n || p.Items(base)[1] != Int(1) {
		t.Fatal("eager promotion or mutated base")
	}
	// Scratch does not survive Reset, even if its handle is reused.
	p.Reset(mark)
	reused := p.Tuple([]Word{Int(9)})
	if reused != original {
		t.Fatal("expected scratch reuse")
	}
	p.Keep(reused)
	x := p.WithValue(base, 1, Int(-3))
	if x == reused || p.Items(x)[1] != Int(-3) {
		t.Fatal("reused an uncommitted result")
	}
	id := p.Keep(x)
	p.Reset(mark)
	if p.WithValue(base, 1, Int(-3)) != id || p.Mark() != mark {
		t.Fatal("missed stable update")
	}
	if p.Items(p.WithValue(base, 3, Int(-3)))[1] != Int(1) {
		t.Fatal("ignored offset")
	}
	p.Reset(mark)
	p.Rollback(n)
	p.Keep(p.Tuple([]Word{Int(4)}))
	if p.Keep(p.Tuple([]Word{Int(5)})) != id {
		t.Fatal("expected ordinal reuse")
	}
	got := p.WithValue(base, 1, Int(-3))
	if got == id || p.Items(got)[1] != Int(-3) {
		t.Fatal("stale result after rollback")
	}
}

func TestPendingUpdates(t *testing.T) {
	var p Pool
	base := p.Keep(p.Tuple([]Word{Int(0)}))
	a, b := Int(1), Int(2)
	for i := 2; updateIndex(base, 1, a) != updateIndex(base, 1, b); i++ {
		if i > 1<<20 {
			t.Fatal("no collision")
		}
		b = Int(i + 1)
	}
	x, y := p.WithValue(base, 1, a), p.WithValue(base, 1, b)
	p.Keep(x)
	if id := p.Keep(y); id != p.WithValue(base, 1, b) || p.Items(id)[1] != b {
		t.Fatal("late promotion overwrote a collision")
	}
	if p.Items(p.WithValue(base, 1, a))[1] != a {
		t.Fatal("hash treated as equality")
	}
	// Reusing a temporary replacement handle must never return its old value.
	mark := p.Mark()
	for i := range 3 {
		v := p.Set([]Word{Int(i)})
		out := p.Keep(p.WithValue(base, 1, v))
		if p.Items(p.Items(out)[1])[0] != Int(i) {
			t.Fatal("temporary replacement reused")
		}
		p.Reset(mark)
	}
}

func BenchmarkUpdateReuse(b *testing.B) {
	var p Pool
	base := p.Keep(p.Tuple([]Word{Int(1), Int(2), Int(3), Int(4)}))
	id := p.Keep(p.WithValue(base, 5, Int(9)))
	b.ReportAllocs()
	for b.Loop() {
		if p.WithValue(base, 5, Int(9)) != id {
			b.Fatal("miss")
		}
	}
}
