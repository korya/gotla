package value

import (
	"slices"
	"testing"
)

func TestWords(t *testing.T) {
	for _, n := range []int64{MinInt, -42, 0, 1, MaxInt} {
		v, ok := Integer(n)
		if !ok || v.Boolean() || v.SameType(String(0)) {
			t.Fatal(n)
		}
		if got, num := v.Int(); !num || got != n {
			t.Fatal(got, n)
		}
	}
	for _, n := range []int64{MinInt - 1, MaxInt + 1} {
		if _, ok := Integer(n); ok {
			t.Fatal(n)
		}
	}
	if Bool(true).Text(nil) != "TRUE" || Bool(false).Text(nil) != "FALSE" || String(0).Text([]string{"a\"b"}) != `"a\"b"` {
		t.Fatal("spelling")
	}
	if Hash([]Word{False, True}) == Hash([]Word{True, False}) {
		t.Fatal("lost order")
	}
}

func BenchmarkHashEqual(b *testing.B) {
	a := []Word{4, 8, True, String(0)}
	other := slices.Clone(a)
	h := Hash(a)
	for b.Loop() {
		if Hash(other) != h || !slices.Equal(a, other) {
			b.Fatal("different row")
		}
	}
}
