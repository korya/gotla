package value

import "testing"

// Force the latest entry into a chosen bucket without breaking either chain.
func forceHash(t *testing.T, p *Pool, id Word, h uint64) {
	t.Helper()
	e := p.kept.At(stableIndex(id))
	if stableIndex(id) != p.Retained()-1 || p.index.head(e.hash) != id {
		t.Fatal("collision fixture must be the newest value")
	}
	p.index.heads[p.index.bucket(e.hash)] = e.next
	e.hash, e.next = h, p.index.head(h)
	p.index.heads[p.index.bucket(h)] = id
}

func TestBucketSplits(t *testing.T) {
	var p Pool
	var handles []Word
	put := func(n int) {
		t.Helper()
		for len(handles) < n {
			x := len(handles)
			id := p.Keep(p.Set([]Word{Int(x), Int(x*3 + 7)}))
			if stableIndex(id) != x {
				t.Fatal("ordinal", x)
			}
			handles = append(handles, id)
			p.Reset(0)
		}
	}
	check := func() {
		t.Helper()
		active := p.index.active
		seen := make([]bool, len(handles))
		for b, head := range p.index.heads {
			prev := len(handles)
			for id := head; id != 0; {
				j := stableIndex(id)
				if j >= prev || seen[j] || handles[j] != id {
					t.Fatal("chain order", j, prev)
				}
				seen[j] = true
				e := p.kept.At(j)
				if b >= p.index.active || p.index.bucket(e.hash) != b {
					t.Fatal("bucket", j)
				}
				id = e.next
				prev = j
			}
		}
		for i, id := range handles {
			if !seen[i] || p.Keep(p.Set([]Word{Int(i*3 + 7), Int(i)})) != id {
				t.Fatal("missing", i)
			}
			p.Reset(0)
		}
		if active != p.index.active || p.Retained() != len(handles) {
			t.Fatal("duplicate lookups advanced the index")
		}
	}
	for _, n := range []int{24, 25, 39, 40, 48, 49, 1024, 8192, 100000} {
		put(n)
		check()
	}
	for _, n := range []int{99999, 8103, 1025, 1024, 50, 0} {
		p.Rollback(n)
		handles = handles[:n]
		check()
		put(100000)
		check()
	}
}

// All of these hashes start in bucket zero. The first split sends half
// the chain to bucket 16 while keeping full-hash collisions on both sides.
func TestSplitRollback(t *testing.T) {
	var p Pool
	var ids [25]Word
	for i := range ids {
		ids[i] = p.Keep(p.Set([]Word{Int(i)}))
		forceHash(t, &p, ids[i], uint64(i%2)*16)
		p.Reset(0)
	}
	if p.index.active != 17 || len(p.index.heads) != 32 {
		t.Fatal("expected exactly one split", p.index.active)
	}
	for i := len(ids) - 1; i >= 0; i-- {
		if p.index.head(uint64(i%2)*16) != ids[i] {
			t.Fatal("wrong head after split", i)
		}
		p.Rollback(i)
	}
	if p.index.head(0) != 0 || p.index.head(16) != 0 {
		t.Fatal("rollback left a discarded handle")
	}
}
