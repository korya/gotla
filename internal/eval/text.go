package eval

import (
	"strconv"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

func (w *Worker) toString(id, arg int, from state.View) value.Word {
	var text string
	// TLC prints intervals in source notation, except for empty intervals.
	if r := w.code.Code[arg]; r.Op == p.Range {
		lo := w.integer(id, w.get(r.A, from))
		hi := w.integer(id, w.get(r.B, from))
		if lo > hi {
			return w.intern(id, "{}")
		}
		text = strconv.FormatInt(lo, 10) + ".." + strconv.FormatInt(hi, 10)
	} else {
		x := w.get(arg, from)
		// Decimal integers always fit. Avoid copying through a second
		// rendering buffer when a model uses them to build identifiers.
		if n, ok := x.Int(); ok {
			return w.intern(id, strconv.FormatInt(n, 10))
		}
		var ok bool
		var err error
		text, ok, err = w.Pool.ModelText(x, 8<<20, false)
		w.renderError(id, err)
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

func (w *Worker) normalizeComparison(x, y value.Word) {
	if w.code.Rendering != nil {
		w.Pool.Normalize(x)
		w.Pool.Normalize(y)
	}
}

func (w *Worker) retain(id int, x value.Word) value.Word {
	v, err := w.Pool.RetainOccurrence(x)
	w.renderError(id, err)
	return v
}

func (w *Worker) renderError(id int, err error) {
	if err != nil {
		w.checkNow()
		w.unsupported(id, err.Error())
	}
}
