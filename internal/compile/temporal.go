package compile

import (
	"cmp"
	"slices"
	"strings"

	"github.com/korya/gotla/internal/model"
	p "github.com/korya/gotla/internal/program"
	r "github.com/korya/gotla/internal/resolved"
	s "github.com/korya/gotla/internal/syntax"
)

func (c *compiler) temporal(m *model.Model) {
	var t p.Temporal
	end := len(c.out.Flow)
	for _, ob := range m.Behavior {
		if ob.Kind == "suffix action" {
			c.temporalScope(root(ob.Expr), "temporal", func(n node, domain *p.TemporalDomain) {
				always := ungroup(n.first())
				box := ungroup(always.first())
				before := c.effects
				test := c.expr(box, pair, 0)
				if c.effects != before {
					box.unsupported("temporal effect")
				}
				t.RequiredOnLoop = append(t.RequiredOnLoop, len(t.Actions))
				t.Actions = append(t.Actions, p.FairAction{Domain: domain, OccurrenceOnly: true, Occurs: test})
			})
		}
		if ob.Kind == "fairness" || ob.Kind == "quantified fairness" {
			c.temporalScope(root(ob.Expr), "fairness", func(n node, domain *p.TemporalDomain) {
				t.Assumptions = append(t.Assumptions, c.fairness(&t, n, domain))
			})
		}
	}
	for _, ob := range m.Obligations {
		if ob.Kind != "fairness" && ob.Kind != "quantified fairness" && ob.Kind != "temporal" {
			continue
		}
		n := root(ob.Expr)
		g := p.Goal{Name: strings.Clone(ob.Request.Name), At: n.at().Location()}
		label := "temporal"
		if ob.Kind == "quantified fairness" {
			label = "fairness"
		}
		c.temporalScope(n, label, func(body node, domain *p.TemporalDomain) {
			g.Domain = domain
			c.goal(&t, g, body)
		})
	}
	if len(t.Goals) > 0 {
		if slices.ContainsFunc(t.Actions, func(a p.FairAction) bool { return a.FullNext }) && !uniformAssignments(&c.out, end) {
			for i := range t.Actions {
				t.Actions[i].FullNext = false
			}
		}
		c.out.Temporal = &t
		if g := c.generation; g != nil {
			g.finish(&c.out, end)
		}
	}
}

func ungroup(n node) node {
	for n.kind() == s.Group {
		n = n.first()
	}
	return n
}

// Keep one slot per variable. Multiple groups in a single quantifier see
// only enclosing scopes, while nested quantifiers can read outer slots.
func (c *compiler) temporalScope(n node, label string, emit func(node, *p.TemporalDomain)) {
	if n.kind() != s.Quantifier {
		temporalConjuncts(n, nil, emit)
		return
	}
	c.temporalBindings(n, label, `\A`, func(body node, d *p.TemporalDomain) {
		temporalConjuncts(body, d, func(clause node, domain *p.TemporalDomain) {
			if label == "fairness" && clause.kind() == s.Binary && clause.name() == "=>" {
				guard := clause.first()
				start, before := len(c.out.Code), c.effects
				id := c.expr(guard, predicate, 0)
				if c.effects != before || !independent(c.out.Code[start:], 0) {
					guard.unsupported("fairness guard")
				}
				// A guard on one conjunct must not filter its siblings.
				clone := *domain
				clone.Guard = &id
				domain = &clone
				clause = ungroup(clause.last())
			}
			emit(clause, domain)
		})
	})
}

func (c *compiler) temporalBindings(n node, label, quantifier string, emit func(node, *p.TemporalDomain)) {
	d := &p.TemporalDomain{At: n.at().Location()}
	if g := c.generation; g != nil {
		g.domains[d] = n.first()
	}
	c.out.TemporalDomains = append(c.out.TemporalDomains, d)
	firstLocal := c.out.Locals
	for n.kind() == s.Quantifier {
		if n.name() != quantifier {
			n.unsupported("temporal formula")
		}
		siblings := len(d.Slots)
		for b := n.first(); b.i != n.last().i; b = b.next() {
			if len(d.Groups) >= 256 {
				n.unsupported(label + " nesting limit")
			}
			start, before := len(c.out.Code), c.effects
			groups, restore := c.bindGroups(n, b, b.next(), predicate, len(d.Groups), nil)
			defer restore()
			code := c.out.Code[start:]
			if c.effects != before || !independent(code, firstLocal) {
				n.unsupported(label + " domain")
			}
			for _, op := range code {
				if op.Op == p.Local && slices.Contains(d.Slots[siblings:], op.A) {
					b.unsupported(label + " sibling domain")
				}
			}
			slots := c.out.Bounds[groups[0]].Slots
			if len(d.Slots)+len(slots) > 256 {
				n.unsupported(label + " width limit")
			}
			d.Groups = append(d.Groups, groups[0])
			d.Slots = append(d.Slots, slots...)
		}
		n = ungroup(n.last())
	}
	emit(n, d)
}

// Universal quantification distributes over conjunction. Give each
// leaf its own action and strength with the same bound slots.
func temporalConjuncts(n node, d *p.TemporalDomain, emit func(node, *p.TemporalDomain)) {
	n = ungroup(n)
	if (n.kind() == s.List || n.kind() == s.Binary) && n.name() == `/\` {
		for _, child := range children(n) {
			temporalConjuncts(child, d, emit)
		}
		return
	}
	emit(n, d)
}

func (c *compiler) goal(t *p.Temporal, g p.Goal, n node) {
	state := func(v node) int {
		if v.m.Levels[v.i] > r.State {
			v.unsupported("temporal operand")
		}
		return c.expr(v, predicate, 0)
	}
	fact := func(id int) int {
		t.Predicates = append(t.Predicates, p.StatePredicate{Expr: id, Domain: g.Domain})
		return len(t.Predicates) - 1
	}
	before := c.effects
	a := ungroup(n.first())
	switch {
	case n.kind() == s.Fair:
		g.Kind = p.Fair
		g.Fairness = c.fairness(t, n, g.Domain)
	case n.kind() == s.Unary && n.name() == "<>" && a.kind() == s.Unary && a.name() == "[]":
		g.Kind, g.Target = p.Stabilizes, fact(state(a.first()))
	case n.kind() == s.Unary && n.name() == "<>":
		g.Kind, g.Target = p.Eventually, fact(state(a))
	case n.kind() == s.Binary && n.name() == "~>":
		g.Kind, g.Trigger, g.Target = p.LeadsTo, fact(state(a)), fact(state(n.last()))
	case n.kind() == s.Unary && n.name() == "[]" && a.kind() == s.Unary && a.name() == "<>":
		target := ungroup(a.first())
		if target.kind() == s.Action && target.name() == "<<" {
			g.Kind = p.RecurringAction
			g.Fairness.Action = len(t.Actions)
			t.Actions = append(t.Actions, p.FairAction{Domain: g.Domain, OccurrenceOnly: true, Occurs: c.occurrence(target, target.last(), target.first())})
		} else {
			g.Kind, g.Target = p.Recurs, fact(state(target))
		}
	case (n.kind() == s.List || n.kind() == s.Binary) && n.name() == `\/`:
		// []<>P \/ []<><<A>>_v has exactly the weak fairness loop
		// condition with P in place of disabledness. Test P even on
		// implicit stutters, where no changing action can occur.
		if n.first().next().i != n.last().i {
			n.unsupported("temporal formula")
		}
		target := func(term node) node {
			term = ungroup(term)
			if term.kind() != s.Unary || term.name() != "[]" {
				n.unsupported("temporal formula")
			}
			event := ungroup(term.first())
			if event.kind() != s.Unary || event.name() != "<>" {
				n.unsupported("temporal formula")
			}
			return ungroup(event.first())
		}
		left, right := target(a), target(n.last())
		if left.kind() == s.Action {
			left, right = right, left
		}
		if right.kind() != s.Action || right.name() != "<<" {
			n.unsupported("temporal formula")
		}
		disabled := state(left)
		g.Kind, g.Fairness.Action = p.Fair, len(t.Actions)
		t.Actions = append(t.Actions, p.FairAction{Domain: g.Domain, Disabled: &disabled, Occurs: c.occurrence(right, right.last(), right.first())})
	case n.kind() == s.If:
		// Select the obligation at each initial state. Keep it through
		// the entire behavior even if the condition changes later.
		yes, no := ungroup(n.first().next()), ungroup(n.last())
		if yes.kind() != s.Unary || yes.name() != "<>" || no.kind() != s.Unary || no.name() != "<>" {
			n.unsupported("temporal formula")
		}
		cond := state(a)
		g.Kind = p.InitialEventually
		g.Trigger, g.Target = fact(cond), fact(state(yes.first()))
		t.Goals = append(t.Goals, g)
		g.Trigger, g.Target = fact(c.add(a, p.Instr{Op: p.Not, A: cond})), fact(state(no.first()))
	case n.kind() == s.Binary && n.name() == "=>":
		b := ungroup(n.last())
		if b.kind() != s.Unary || b.name() != "<>" && b.name() != "[]" {
			n.unsupported("temporal formula")
		}
		if a.kind() == s.Unary && a.name() == "[]" && b.name() == "<>" {
			// ([]P => <>Q) is equivalent to <>(~P \/ Q).
			notP := c.add(a, p.Instr{Op: p.Not, A: state(a.first())})
			g.Kind, g.Target = p.Eventually, fact(c.list(n, p.Or, []int{notP, state(b.first())}))
		} else {
			g.Kind = p.InitialEventually
			if b.name() == "[]" {
				g.Kind = p.InitialAlways
			}
			g.Trigger, g.Target = fact(state(a)), fact(state(b.first()))
		}
	case n.kind() == s.Unary && n.name() == "[]" && a.kind() == s.Quantifier && a.name() == `\E` && g.Domain == nil:
		c.temporalBindings(a, "temporal", `\E`, func(body node, d *p.TemporalDomain) {
			if body.kind() != s.Binary || body.name() != "=>" {
				body.unsupported("temporal formula")
			}
			eventual := ungroup(body.last())
			if eventual.kind() != s.Unary || eventual.name() != "<>" {
				body.unsupported("temporal formula")
			}
			always := ungroup(eventual.first())
			if always.kind() != s.Unary || always.name() != "[]" {
				body.unsupported("temporal formula")
			}
			g.Kind, g.Domain = p.SomeStabilizes, d
			g.Trigger, g.Target = fact(state(body.first())), fact(state(always.first()))
		})
	case n.kind() == s.Unary && n.name() == "[]" && a.kind() == s.Binary && a.name() == "=>":
		b := ungroup(a.last())
		if b.kind() != s.Unary || b.name() != "[]" && b.name() != "<>" {
			n.unsupported("temporal formula")
		}
		target := ungroup(b.first())
		g.Kind = p.AlwaysAfter
		if b.name() == "<>" {
			// [](P => <>Q) is P ~> Q. An inner [] requires persistence.
			g.Kind = p.LeadsTo
			if target.kind() == s.Unary && target.name() == "[]" {
				g.Kind, target = p.StabilizesAfter, target.first()
			}
		}
		g.Trigger, g.Target = fact(state(a.first())), fact(state(target))
	default:
		n.unsupported("temporal formula")
	}
	if c.effects != before {
		n.unsupported("temporal effect")
	}
	t.Goals = append(t.Goals, g)
}

// A pair must satisfy A and change the value of the subscript.
func (c *compiler) occurrence(n, v, a node) int {
	test := c.expr(a, pair, 0)
	same := c.add(v, p.Instr{Op: p.Equal, A: c.expr(v, pair, 0), B: c.expr(v, post, 0)})
	change := c.add(v, p.Instr{Op: p.Not, A: same})
	return c.list(n, p.And, []int{test, change})
}

func (c *compiler) fairness(t *p.Temporal, n node, domain *p.TemporalDomain) p.Fairness {
	if n.kind() != s.Fair || n.name() != "WF_" && n.name() != "SF_" {
		n.unsupported("fairness")
	}
	before := c.effects
	v, a := n.first(), n.last()
	act := p.FairAction{Domain: domain, Occurs: c.occurrence(n, v, a)}
	if g := c.generation; g != nil && (domain == nil || len(domain.Groups) == 1 && len(domain.Slots) == 1 && domain.Guard == nil) {
		id, _ := c.generationKey(a, g.domains[domain])
		act.Generation = g.ids[id]
	}
	outer := c.slots
	if n.env != nil {
		var vars []*r.Symbol
		for _, x := range n.m.Exports {
			if x.Kind == s.Variable {
				vars = append(vars, x)
			}
		}
		slices.SortFunc(vars, func(x, y *r.Symbol) int { return cmp.Compare(x.Name, y.Name) })
		slots := make(map[*r.Symbol]int, len(vars))
		for _, x := range vars {
			slots[x] = len(slots)
			act.Projection = append(act.Projection, c.expr(node{x.Module, x.ID, n.env, nil}, predicate, 0))
		}
		if len(slots) == 0 {
			n.unsupported("fairness projection")
		}
		c.slots = slots
		c.projection = n.env
		for c.projection != nil && c.projection.Arguments {
			c.projection = c.projection.Parent
		}
	}
	c.enabling = true
	act.Changed = c.variables(v, 0)
	act.Entry = len(c.out.Flow)
	action := c.resolve(a, 0)
	// variables rejects duplicate slots. A complete subscript therefore
	// changes on every transition between distinct concrete states.
	act.FullNext = domain == nil && n.env == nil && action.env == nil && action == c.nextAction &&
		len(act.Changed) == len(outer) && len(c.out.View) == 0 && c.out.ComputedView == nil && len(c.out.Symmetry) == 0
	c.resolvedAction(action, transition, 0)
	c.emit(p.Instr{Op: p.TestEnabled})
	c.enabling = false
	c.slots = outer
	c.projection = nil
	if c.effects != before {
		n.unsupported("fairness effect")
	}
	t.Actions = append(t.Actions, act)
	return p.Fairness{Action: len(t.Actions) - 1, Strong: n.name() == "SF_"}
}
