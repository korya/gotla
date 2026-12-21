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

// Cancel between measuring and emitting a document without a timing race.
type cancelAfterMeasure struct {
	context.Context
	remaining int
}

func (c *cancelAfterMeasure) Err() error {
	c.remaining--
	if c.remaining < 0 {
		return context.Canceled
	}
	return c.Context.Err()
}

func TestParagraphs(t *testing.T) {
	head := Piece{Text: "A", Paragraph: true, Boundary: true}
	next := Piece{Text: "B", Gap: Gap{Lines: 1}, Paragraph: true, Boundary: true}
	doc := []Piece{head, next, {Gap: Gap{Lines: 1, Indent: 4}, Text: "one"}, {Gap: Gap{Space: true}, Text: "two"}, next}
	got, err := Render(t.Context(), doc, 80, "\n")
	if err != nil || string(got) != "A\n\nB\n    one two\n\nB" {
		t.Fatalf("%q %v", got, err)
	}
	if got, err := Render(&cancelAfterMeasure{t.Context(), len(doc)}, doc, 80, "\n"); err != context.Canceled || got != nil {
		t.Fatal(got, err)
	}
}

func TestGroupLookahead(t *testing.T) {
	for _, tc := range []struct {
		suffix Piece
		want   string
	}{
		{Piece{Gap: Gap{Lines: 1}, Text: "long suffix"}, "a b\nlong suffix"},
		{Piece{Text: "\r\nx"}, "a\nb\r\nx"},
		{Piece{Text: "!"}, "a\nb!"},
	} {
		doc := []Piece{{Text: "a"}, {Gap: Gap{Space: true, Lines: 1, Group: 1}, Text: "b"}, tc.suffix}
		got, err := Render(t.Context(), doc, 3, "\n")
		if err != nil || string(got) != tc.want {
			t.Fatal(string(got), err)
		}
	}
	doc := []Piece{{Text: "a"}, {Gap: Gap{Lines: 1, Group: 1, Through: 2}, Text: "b"}, {Gap: Gap{Lines: 1}, Text: "c"}}
	if got, err := Render(t.Context(), doc, 80, "\n"); err != nil || string(got) != "a\nb\nc" {
		t.Fatal(string(got), err)
	}
}
