package eval

import (
	"errors"

	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

// Project evaluates only a reported witness. Each row gets fresh frames so
// a fault in a recursive expression cannot corrupt subsequent projections.
func (w *Worker) Project(from, to state.View) (fields map[string]string, err error) {
	a := w.code.Alias
	if a.Error != "" {
		return nil, errors.New(a.Error)
	}
	v := New(a.Code)
	v.Context = w.Context
	if w.Pool != nil {
		if a.Code.Rendering != nil || w.Pool.Tracking() {
			if !v.Pool.Tracking() {
				v.Pool.Track(w.code.Rendering.Ranks, w.Context)
			}
			v.Pool.SetRenderContext(w.Context)
			from, to, err = v.Pool.CopyDisplay(w.Pool, from, to)
			if err != nil {
				return nil, err
			}
		} else {
			v.Pool = w.Pool
		}
	}
	v.after = state.BorrowTarget(to, nil)
	defer v.Pool.Reset(v.Pool.Mark())
	defer catch(&err)
	x := v.get(a.Expr, from)
	if value.KindOf(x) != value.Mapping {
		return nil, nil
	}
	items := v.Pool.Items(x)
	// A small shared value can expand exponentially when printed.
	remaining := 8 << 20
	fields = make(map[string]string, len(items)/2)
	for j := 0; j < len(items); j += 2 {
		if value.KindOf(items[j]) != value.Text {
			return nil, nil
		}
		key := v.Pool.Strings[items[j]>>2]
		text, ok := v.Pool.BoundedText(items[j+1], remaining-len(key))
		if !ok {
			return nil, errors.New("ALIAS exceeds 8 MiB for one state")
		}
		remaining -= len(key) + len(text)
		fields[key] = text
	}
	return fields, nil
}
