package eval

import (
	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

type fairBudget struct {
	work, actions int
	at            source.Location
}

func (b *fairBudget) fail(why string) {
	panic(fault{&source.Error{Kind: "unsupported", Location: b.at, Message: "unsupported:fairness " + why + " limit"}})
}
func (b *fairBudget) charge(n int) {
	if n > b.work {
		b.fail("expansion")
	}
	b.work -= n
}

// PrepareFairness instantiates templates before model output. Only the returned
// program can reference values in this worker's pool.
func (w *Worker) PrepareFairness(code *p.Program) (*p.Program, error) {
	return w.prepareFairness(code, fairBudget{work: 1 << 20, actions: 65535})
}

func (w *Worker) prepareFairness(code *p.Program, b fairBudget) (_ *p.Program, err error) {
	if len(code.FairDomains) == 0 {
		return code, nil
	}
	defer catch(&err)
	w.checkNow()
	t := code.Temporal
	if t == nil {
		for _, d := range code.FairDomains {
			w.expandFair(d, &b, nil)
		}
		return code, nil
	}
	out := &p.Temporal{Predicates: t.Predicates}
	add := func(f p.Fairness, goal *p.Goal) {
		act := t.Actions[f.Action]
		emit := func(values []value.Word) {
			act.Values = values
			f.Action = len(out.Actions)
			out.Actions = append(out.Actions, act)
			if goal == nil {
				out.Assumptions = append(out.Assumptions, f)
			} else {
				g := *goal
				g.Fairness = f
				out.Goals = append(out.Goals, g)
			}
		}
		if act.Domain == nil {
			emit(nil)
			return
		}
		w.expandFair(act.Domain, &b, emit)
	}
	for _, f := range t.Assumptions {
		add(f, nil)
	}
	for _, g := range t.Goals {
		if g.Kind == p.Fair {
			add(g.Fairness, &g)
		} else {
			out.Goals = append(out.Goals, g)
		}
	}
	if len(out.Goals) == 0 {
		g := t.Goals[0]
		return nil, &source.Error{Kind: "unsupported", Location: g.At, Property: g.Name, Message: "unsupported:empty quantified fairness property"}
	}
	prepared := *code
	prepared.Temporal = out
	return &prepared, nil
}

// A nil callback validates a safety-only run without retaining bindings.
func (w *Worker) expandFair(d *p.FairDomain, b *fairBudget, emit func([]value.Word)) {
	b.at = d.At
	var walk func(int)
	walk = func(i int) {
		w.poll()
		if i < len(d.Groups) {
			b.charge(1)
			defer w.Pool.Reset(w.Pool.Mark())
			w.iterate(d.Groups[i], nil, b, func(value.Word) bool { walk(i + 1); return true })
			return
		}
		if b.actions == 0 {
			b.fail("action")
		}
		b.actions--
		if emit == nil {
			return
		}
		b.charge(len(d.Slots))
		values := make([]value.Word, len(d.Slots))
		for j, slot := range d.Slots {
			x := w.locals[slot]
			w.chargeValue(b, x)
			values[j] = w.Pool.Keep(x)
		}
		emit(values)
	}
	a := p.FairAction{Domain: d}
	w.bindFair(a)
	defer w.unbindFair(a)
	walk(0)
}

func (w *Worker) chargeValue(b *fairBudget, x value.Word) {
	if !x.Temporary() {
		return
	}
	items := w.Pool.Items(x)
	b.charge(len(items))
	for _, child := range items {
		w.poll()
		w.chargeValue(b, child)
	}
}

// Bound slots are dedicated Local instructions. Only lazy arguments have
// saved flags and they occupy distinct slots reset by their own scope.
func (w *Worker) bindFair(a p.FairAction) {
	w.fairScratch = w.fairScratch[:0]
	for i, slot := range a.Domain.Slots {
		w.fairScratch = append(w.fairScratch, w.locals[slot])
		if a.Values != nil {
			w.locals[slot] = a.Values[i]
		}
	}
}
func (w *Worker) unbindFair(a p.FairAction) {
	for i, slot := range a.Domain.Slots {
		w.locals[slot] = w.fairScratch[i]
	}
}

func (w *Worker) Occurs(a p.FairAction, from, to state.View) (bool, error) {
	if a.Domain != nil {
		w.bindFair(a)
		defer w.unbindFair(a)
	}
	return w.Pair(a.Occurs, from, to)
}
