package eval

import (
	"unicode/utf8"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/value"
)

// This is language equality. Interning, graph identity, cache keys and
// change detection for cache invalidation continue to use exact equality.
func (w *Worker) compare(id int, x, y value.Word) bool {
	i := w.code.Code[id]
	shapes := w.code.Comparisons.Code
	return w.directional(id, x, y, shapes[i.A], shapes[i.B], 0)
}

func (w *Worker) directional(id int, x, y value.Word, left, right *p.Shape, depth int) bool {
	if depth == 0 {
		w.normalizeComparison(x, y)
	}
	if x == y {
		return true
	}
	if depth > 256 {
		w.unsupported(id, "tuple comparison depth")
	}
	a, b := value.KindOf(x), value.KindOf(y)
	if a == value.Mapping && b == value.Text {
		return w.tupleText(id, x, w.Pool.Strings[y>>2], left, depth)
	}
	if a == value.Text && b == value.Mapping {
		w.unsupported(id, "string on left of tuple comparison")
	}
	if a == value.Mapping && b == value.Mapping && p.MayCompare(left, right) {
		if !w.Pool.Sequence(x) || !w.Pool.Sequence(y) {
			return w.equal(x, y)
		}
		xs, ys := w.Pool.Items(x), w.Pool.Items(y)
		if len(xs) != len(ys) {
			return false
		}
		for j := 1; j < len(xs); j += 2 {
			w.poll()
			l, r := left.Part(j/2), right.Part(j/2)
			// Even a function indexed by 1..n can have the same keys and values
			// as a tuple. Only carry proofs through known tuple constructors.
			if !left.IsTuple() || !right.IsTuple() {
				l, r = nil, nil
			}
			if !w.directional(id, xs[j], ys[j], l, r, depth+1) {
				return false
			}
		}
		return true
	}
	if !compatible(x, y) {
		w.bad(id, "incompatible equality operands")
	}
	return w.equal(x, y)
}

// TLC checks length first. A mismatch can make a later invalid comparison
// unreachable. Slice the UTF-8 text directly without interning characters.
func (w *Worker) tupleText(id int, x value.Word, text string, shape *p.Shape, depth int) bool {
	if !shape.IsTuple() || !w.Pool.Sequence(x) {
		w.unsupported(id, "unproven tuple origin")
	}
	if depth > 256 {
		w.unsupported(id, "tuple comparison depth")
	}
	xs := w.Pool.Items(x)
	n := 0
	for range text {
		if n == len(xs)/2 {
			return false
		}
		w.poll()
		n++
	}
	if n != len(xs)/2 {
		return false
	}
	for j := 1; j < len(xs); j += 2 {
		w.poll()
		_, size := utf8.DecodeRuneInString(text)
		ch := text[:size]
		v := xs[j]
		switch value.KindOf(v) {
		case value.Mapping:
			if !w.tupleText(id, v, ch, shape.Part(j/2), depth+1) {
				return false
			}
		case value.Text:
			if w.Pool.Strings[v>>2] != ch {
				return false
			}
		case value.Atom:
			return false
		default:
			w.unsupported(id, "non-character tuple element")
		}
		text = text[size:]
	}
	return true
}
