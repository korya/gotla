package eval

import (
	"strconv"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

func (w *Worker) toString(id, arg int, from state.View) value.Word {
	var text string
	// TLC prints intervals in source notation, including empty intervals.
	if r := w.code.Code[arg]; r.Op == p.Range {
		lo := w.integer(id, w.get(r.A, from))
		hi := w.integer(id, w.get(r.B, from))
		text = strconv.FormatInt(lo, 10) + ".." + strconv.FormatInt(hi, 10)
	} else {
		x := w.get(arg, from)
		// Decimal integers always fit. Avoid copying through a second
		// rendering buffer when a model uses them to build identifiers.
		if n, ok := x.Int(); ok {
			return w.intern(id, strconv.FormatInt(n, 10))
		}
		var ok bool
		text, ok = w.Pool.BoundedText(x, 8<<20)
		if !ok {
			w.unsupported(id, "ToString size")
		}
	}
	return w.intern(id, text)
}

func (w *Worker) intern(id int, text string) value.Word {
	v, ok := w.Pool.InternText(text)
	if !ok {
		w.unsupported(id, "generated string storage")
	}
	return v
}
