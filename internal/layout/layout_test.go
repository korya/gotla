package layout

import (
	"context"
	"strings"
	"testing"
)

func tuple(n int) []Piece {
	nest := Gap{Group: 1, Lines: 1, Indent: 4}
	return []Piece{{Text: "<<"}, {Gap: nest, Text: strings.Repeat("x", n)}, {Gap: Gap{Group: 1, Lines: 1}, Text: ">>"}, {Text: "'"}}
}

func TestLayout(t *testing.T) {
	for _, n := range []int{74, 75, 76} {
		b, e := Render(t.Context(), tuple(n), 80, "\r\n")
		if e != nil || strings.Contains(string(b), "\r\n    ") != (n > 75) {
			t.Fatal(string(b), e)
		}
	}
	if advance(0, "a\t😀") != 10 {
		t.Fatal("columns")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, e := Render(ctx, tuple(1), 80, "\n"); e == nil {
		t.Fatal("cancel")
	}
}

func BenchmarkLayout(b *testing.B) {
	d := tuple(80)
	ctx := b.Context()
	for b.Loop() {
		Render(ctx, d, 80, "\n")
	}
}
