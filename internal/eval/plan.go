package eval

import (
	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

// All mutable state belongs to one worker, including lookup hints. The
// plan and the program it describes can be shared by independent workers.
type execution struct {
	invariant    invariantCache
	reuse        projectionCache
	tracked      *trackedCache
	recursion    *recursiveMemo
	objects      []objectEntry
	pairChoices  []choiceResult
	savedObjects int
	filterWords  int
	constants    []value.Word
	positions    map[int][]uint8

	unary           map[int]unarySite
	fast, recursive *memoTable
	overflow        *overflowTable
	callPool        *value.Pool
	callRevision    uint64

	results      *[256]answer
	source       *value.Word
	plan         *p.Plan
	functions    []value.Word
	active       bool
	pendingClear bool
	hints        *[64]int
	calls        map[callKey]value.Word
}

func NewPlanned(plan *p.Plan) *Worker {
	w := New(plan.Program)
	if plan.Program.Rendering != nil {
		if len(plan.Calls) > 0 || len(plan.FilterInputs) > 0 || len(plan.ScopeInputs) > 0 {
			w.exec = &execution{plan: plan, callPool: w.Pool, callRevision: w.Pool.Revision()}
			w.planCalls(plan)
			if len(plan.FilterInputs) > 0 || len(plan.ScopeInputs) > 0 {
				w.exec.tracked = new(trackedCache)
			}
		}
		return w
	}
	if !plan.Program.Composite && plan.Program.Locals == 0 && len(plan.Actions) == 0 && !plan.Generation {
		return w
	}
	w.exec = &execution{plan: plan}
	if plan.PairSlots > 0 {
		w.exec.pairChoices = make([]choiceResult, plan.PairSlots)
	}
	if len(plan.RecursiveMemo) != 0 {
		w.exec.recursion = new(recursiveMemo)
	}

	w.planStatic()
	w.planDomains()
	if len(plan.Tests) > 0 {
		w.exec.results = new([256]answer)
	}

	w.planCalls(plan)
	if plan.Slots > 0 {
		w.exec.functions = make([]value.Word, plan.Slots+1)
	}
	if plan.Fields {
		w.exec.hints = new([64]int)
	}
	return w
}

func (w *Worker) planCalls(plan *p.Plan) {
	if len(plan.Calls) > 0 {
		for _, c := range plan.Program.Calls {
			if len(c.Args) != 1 || c.Definition == 0 || plan.Program.Code[c.Site].Op != p.CachedCall {
				continue
			}
			if w.exec.unary == nil {
				w.exec.unary = make(map[int]unarySite)
				w.exec.fast = new(memoTable)
			}
			identity := c.Definition
			if plan.Program.Rendering != nil {
				// Expanded calls of the same definition can carry different
				// tuple evidence. Keep zero reserved for empty slots.
				identity = c.Site + 1
			}
			w.exec.unary[c.Site] = unarySite{identity, c.Args[0]}
		}
	}
}

func (e *execution) endPredicate() {
	e.active = false
	clear(e.functions)
}

// A successful function construction always returns a nonzero mapping.
// Borrow its handle only until the enclosing predicate resets scratch.
func (w *Worker) function(id int, i p.Instr, from state.View) value.Word {
	e := w.exec
	if e != nil && e.active && !w.post {
		if slot := e.plan.Functions[id]; slot != 0 {
			if x := e.functions[slot]; x != 0 {
				w.poll()
				return x
			}
			x := w.quantify(id, i, from)
			e.functions[slot] = x
			return x
		}
	}
	return w.quantify(id, i, from)
}

// The same instruction can see unrelated record shapes. A hint never
// establishes a match without checking both the bounds and the actual key.
func (w *Worker) field(id int, i p.Instr) value.Word {
	v := w.locals[i.A]
	if value.KindOf(v) == value.Mapping {
		a := w.Pool.Items(v)
		hint := &w.exec.hints[id%len(w.exec.hints)]
		if j := *hint; j < len(a) && a[j] == i.Value {
			return a[j+1]
		}
		for j := 0; j < len(a); j += 2 {
			if a[j] == i.Value {
				*hint = j
				return a[j+1]
			}
		}
	}
	w.bad(id, "key outside function domain")
	return 0
}
