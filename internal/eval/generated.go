package eval

import (
	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/value"
)

// Generated returns a synchronous observation for the search recorder.
// Only read it during emission, before the assignment frame unwinds.
// No borrowed argument or scratch value survives that call.
func (w *Worker) Generated(t *p.Temporal) func(bool) (uint32, bool) {
	if w.exec == nil || !w.exec.plan.Generation || len(t.Actions) < 2 || len(t.Actions) > 32 {
		return nil
	}
	var tags []value.Word
	groups := map[int]uint32{}
	for i, a := range t.Actions {
		if a.Generation == 0 {
			return nil
		}
		groups[a.Generation] |= 1 << i
	}
	return func(initial bool) (uint32, bool) {
		// The compiler requires a complete assignment tail. A different
		// type on any emitted row could expose a pair-only equality error.
		if tags == nil {
			tags = append([]value.Word(nil), w.row...)
		}
		for j, x := range w.row {
			if !x.SameType(tags[j]) {
				return 0, false
			}
		}
		if initial {
			return 0, true
		}
		// Every successful path writes slot zero exactly once after its
		// final choice. Recursive probes use a separate worker.
		site, ok := w.code.Generators[w.firstBind]
		if !ok {
			return 0, true
		}
		mask := groups[site.Group]
		if mask == 0 || site.Slot < 0 {
			return mask, true
		}
		x := w.locals[site.Slot]
		var found uint32
		for i, a := range t.Actions {
			if mask&(1<<i) != 0 && len(a.Values) == 1 && w.equal(x, a.Values[0]) {
				found |= 1 << i
			}
		}
		return found, found != 0
	}
}
