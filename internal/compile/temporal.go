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
	for _, ob := range m.Behavior {
		if ob.Kind == "fairness" || ob.Kind == "quantified fairness" {
			t.Assumptions = append(t.Assumptions, c.fairness(&t, root(ob.Expr)))
		}
	}
	fact := func(n node) int {
		if n.m.Levels[n.i] > r.State {
			n.unsupported("temporal operand")
		}
		before := c.effects
		id := c.expr(n, predicate, 0)
		if c.effects != before {
			n.unsupported("temporal effect")
		}
		t.Predicates = append(t.Predicates, id)
		return len(t.Predicates) - 1
	}
	for _, ob := range m.Obligations {
		if ob.Kind != "fairness" && ob.Kind != "quantified fairness" && ob.Kind != "temporal" {
			continue
		}
		n := root(ob.Expr)
		g := p.Goal{Name: strings.Clone(ob.Request.Name), At: n.at().Location()}
		switch {
		case n.kind() == s.Fair || ob.Kind == "quantified fairness":
			g.Kind = p.Fair
			g.Fairness = c.fairness(&t, n)
		case n.kind() == s.Unary && n.name() == "<>":
			g.Kind = p.Eventually
			g.Target = fact(n.first())
		case n.kind() == s.Binary && n.name() == "~>":
			g.Kind = p.LeadsTo
			g.Trigger = fact(n.first())
			g.Target = fact(n.last())
		default:
			n.unsupported("temporal formula")
		}
		t.Goals = append(t.Goals, g)
	}
	if len(t.Goals) > 0 {
		c.out.Temporal = &t
	}
}

func (c *compiler) fairness(t *p.Temporal, n node) p.Fairness {
	var domain *p.FairDomain
	if n.kind() == s.Quantifier {
		domain = &p.FairDomain{At: n.at().Location()}
		c.out.FairDomains = append(c.out.FairDomains, domain)
		firstLocal := c.out.Locals
		for n.kind() == s.Quantifier {
			if n.name() != `\A` || n.first().next().i != n.last().i {
				n.unsupported("fairness group")
			}
			if len(domain.Groups) >= 256 {
				n.unsupported("fairness nesting limit")
			}
			start, before := len(c.out.Code), c.effects
			groups, restore := c.bindGroups(n, n.first(), n.last(), predicate, len(domain.Groups))
			defer restore()
			if c.effects != before || !independent(c.out.Code[start:], firstLocal) {
				n.unsupported("fairness domain")
			}
			slots := c.out.Bounds[groups[0]].Slots
			if len(domain.Slots)+len(slots) > 256 {
				n.unsupported("fairness width limit")
			}
			domain.Groups = append(domain.Groups, groups[0])
			domain.Slots = append(domain.Slots, slots...)
			n = n.last()
			for n.kind() == s.Group {
				n = n.first()
			}
		}
	}
	if n.kind() != s.Fair || n.name() != "WF_" && n.name() != "SF_" {
		n.unsupported("fairness")
	}
	before := c.effects
	v, a := n.first(), n.last()
	// A pair must satisfy A and change the value of the subscript.
	test := c.expr(a, pair, 0)
	same := c.add(v, p.Instr{Op: p.Equal, A: c.expr(v, pair, 0), B: c.expr(v, post, 0)})
	change := c.add(v, p.Instr{Op: p.Not, A: same})
	act := p.FairAction{Domain: domain, Occurs: c.list(n, p.And, []int{test, change})}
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
			act.Projection = append(act.Projection, c.expr(node{x.Module, x.ID, n.env}, predicate, 0))
		}
		if len(slots) == 0 {
			n.unsupported("fairness projection")
		}
		c.slots = slots
	}
	c.enabling = true
	act.Changed = c.variables(v, 0)
	act.Entry = len(c.out.Flow)
	c.action(a, transition, 0)
	c.emit(p.Instr{Op: p.TestEnabled})
	c.enabling = false
	c.slots = outer
	if c.effects != before {
		n.unsupported("fairness effect")
	}
	t.Actions = append(t.Actions, act)
	return p.Fairness{Action: len(t.Actions) - 1, Strong: n.name() == "SF_"}
}
