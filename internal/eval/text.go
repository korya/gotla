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
		var ok bool
		text, ok = w.Pool.BoundedText(w.get(arg, from), 8<<20)
		if !ok {
			w.unsupported(id, "ToString size")
		}
	}
	v, ok := w.Pool.InternText(text)
	if !ok {
		w.unsupported(id, "generated string storage")
	}
	return v
}
