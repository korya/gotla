package value

import "testing"

func TestTokenRankLifetime(t *testing.T) {
	p := renderPool(t.Context())
	check := func(id uint32, want int, known bool) {
		t.Helper()
		n, ok := p.tokenRank(String(id))
		if n != want || ok != known {
			t.Fatalf("rank(%d) = %d, %t, want %d, %t", id, n, ok, want, known)
		}
	}
	check(0, 0, true)
	check(0, 0, true)
	// A display pool may acquire a different string table with the same IDs.
	src := &Pool{Strings: []string{"a", "z", "unknown"}}
	if _, _, err := p.CopyDisplay(src, nil, nil); err != nil {
		t.Fatal(err)
	}
	check(0, 1, true)
	check(1, 0, true)
	check(2, 0, false)
	p.Track(map[string]int{"a": 2}, t.Context())
	check(0, 2, true)
	check(1, 0, false)
}

func TestTokenRankCollisions(t *testing.T) {
	p := renderPool(t.Context())
	p.Strings = append(p.Strings, make([]string, 1024)...)
	p.Strings[1024] = "a"
	for _, id := range []uint32{0, 1024, 0, 1024} {
		if n, ok := p.tokenRank(String(id)); !ok || n != int(id/1024) {
			t.Fatal(id, n, ok)
		}
	}
	if _, ok := p.tokenRank(String(1025)); ok {
		t.Fatal("unknown text acquired a rank")
	}
	if _, ok := p.tokenRank(Int(1)); ok {
		t.Fatal("number acquired a rank")
	}
}

func BenchmarkTokenRank(b *testing.B) {
	p := renderPool(b.Context())
	for b.Loop() {
		if n, ok := p.tokenRank(String(1)); !ok || n != 1 {
			b.Fatal(n, ok)
		}
	}
}
