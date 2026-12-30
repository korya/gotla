package eval

import (
	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

type temporalBudget struct {
	stateGoal       bool
	work, instances int
	at              source.Location
}

func (b *temporalBudget) fail(why string) {
	label := "fairness"
	if b.stateGoal {
		label = "temporal"
		if why == "action" {
			why = "goal"
		}
	}
	panic(fault{&source.Error{Kind: "unsupported", Location: b.at, Message: "unsupported:" + label + " " + why + " limit"}})
}
func (b *temporalBudget) charge(n int) {
	if n > b.work {
		b.fail("expansion")
	}
	b.work -= n
}

// PrepareTemporal instantiates templates before model output. Only the returned
// program can reference values in this worker's pool.
func (w *Worker) PrepareTemporal(code *p.Program) (*p.Program, error) {
	return w.prepareTemporal(code, temporalBudget{work: 1 << 20, instances: 65535})
}

func (w *Worker) prepareTemporal(code *p.Program, b temporalBudget) (_ *p.Program, err error) {
	if len(code.TemporalDomains) == 0 {
		return code, nil
	}
	defer catch(&err)
	w.checkNow()
	t := code.Temporal
	if t == nil {
		for _, d := range code.TemporalDomains {
			w.expandDomain(d, &b, nil)
		}
		return code, nil
	}
	out := &p.Temporal{}
	expand := func(act p.FairAction, record func(int)) {
		emit := func(values []value.Word) {
			act.Values = values
			out.Actions = append(out.Actions, act)
			record(len(out.Actions) - 1)
		}
		if act.Domain == nil {
			emit(nil)
			return
		}
		b.stateGoal = false
		w.expandDomain(act.Domain, &b, emit)
	}
	for _, index := range t.RequiredOnLoop {
		expand(t.Actions[index], func(bound int) {
			out.RequiredOnLoop = append(out.RequiredOnLoop, bound)
		})
	}
	for _, f := range t.Assumptions {
		expand(t.Actions[f.Action], func(index int) {
			f.Action = index
			out.Assumptions = append(out.Assumptions, f)
		})
	}
	for _, g := range t.Goals {
		if g.Kind == p.Fair || g.Kind == p.RecurringAction {
			expand(t.Actions[g.Fairness.Action], func(index int) {
				g.Fairness.Action = index
				out.Goals = append(out.Goals, g)
			})
			continue
		}
		if g.Kind == p.SomeStabilizes {
			// One counterexample must refute every choice on the same
			// behavior. Keep these as a single goal, including empty sets.
			start := len(out.Predicates)
			w.expandDomain(g.Domain, &b, func(values []value.Word) {
				for _, id := range []int{g.Trigger, g.Target} {
					test := t.Predicates[id]
					test.Values = values
					out.Predicates = append(out.Predicates, test)
				}
				g.Alternatives++
			})
			g.Trigger, g.Target = start, start+1
			out.Goals = append(out.Goals, g)
			continue
		}
		// Each binding needs independent trigger and target columns. A
		// response for one participant cannot discharge another's goal.
		emit := func(values []value.Word) {
			bind := func(id int) int {
				test := t.Predicates[id]
				test.Values = values
				out.Predicates = append(out.Predicates, test)
				return len(out.Predicates) - 1
			}
			bound := g
			switch g.Kind {
			case p.LeadsTo, p.InitialEventually, p.InitialAlways, p.AlwaysAfter, p.StabilizesAfter:
				bound.Trigger = bind(g.Trigger)
			}
			bound.Target = bind(g.Target)
			out.Goals = append(out.Goals, bound)
		}
		if g.Domain == nil {
			emit(nil)
		} else {
			b.stateGoal = true
			w.expandDomain(g.Domain, &b, emit)
		}
	}
	if len(out.Goals) == 0 {
		g := t.Goals[0]
		msg := "unsupported:empty quantified temporal property"
		if g.Kind == p.Fair {
			msg = "unsupported:empty quantified fairness property"
		}
		return nil, &source.Error{Kind: "unsupported", Location: g.At, Property: g.Name, Message: msg}
	}
	prepared := *code
	prepared.Temporal = out
	return &prepared, nil
}

// A nil callback validates a safety-only run without retaining bindings.
func (w *Worker) expandDomain(d *p.TemporalDomain, b *temporalBudget, emit func([]value.Word)) {
	b.at = d.At
	var walk func(int)
	walk = func(i int) {
		w.poll()
		if i < len(d.Groups) {
			b.charge(1)
			defer w.Pool.Reset(w.Pool.Mark())
			w.iterate(d.Groups[i], nil, b, false, func(value.Word) bool { walk(i + 1); return true })
			return
		}
		if b.instances == 0 {
			b.fail("action")
		}
		b.instances--
		if d.Guard != nil && !w.yes(*d.Guard, nil) {
			return
		}
		if emit == nil {
			return
		}
		b.charge(len(d.Slots))
		values := make([]value.Word, len(d.Slots))
		for j, slot := range d.Slots {
			x := w.locals[slot]
			w.chargeValue(b, x)
			values[j] = w.retain(w.code.Bounds[d.Groups[0]].Domain, x)
		}
		emit(values)
	}
	w.bindTemporal(d, nil)
	defer w.unbindTemporal(d)
	walk(0)
}

func (w *Worker) chargeValue(b *temporalBudget, x value.Word) {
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
func (w *Worker) bindTemporal(domain *p.TemporalDomain, values []value.Word) {
	w.temporalScratch = w.temporalScratch[:0]
	for i, slot := range domain.Slots {
		w.temporalScratch = append(w.temporalScratch, w.locals[slot])
		if values != nil {
			w.locals[slot] = values[i]
		}
	}
}
func (w *Worker) unbindTemporal(domain *p.TemporalDomain) {
	for i, slot := range domain.Slots {
		w.locals[slot] = w.temporalScratch[i]
	}
}

func (w *Worker) TemporalPredicate(a p.StatePredicate, row state.View) (bool, error) {
	if a.Domain != nil {
		w.bindTemporal(a.Domain, a.Values)
		defer w.unbindTemporal(a.Domain)
	}
	return w.Predicate(a.Expr, row)
}

func (w *Worker) Occurs(a p.FairAction, from, to state.View) (bool, error) {
	return w.occurs(a, from, state.BorrowTarget(to, nil))
}

func (w *Worker) occurs(a p.FairAction, from state.View, to state.Target) (bool, error) {
	if a.Domain != nil {
		w.bindTemporal(a.Domain, a.Values)
		defer w.unbindTemporal(a.Domain)
	}
	return w.pair(a.Occurs, from, to)
}
