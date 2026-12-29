package compile

import (
	p "github.com/korya/gotla/internal/program"
	r "github.com/korya/gotla/internal/resolved"
	s "github.com/korya/gotla/internal/syntax"
)

// Only entire alternatives can prove a negative result. A call under an
// extra guard, for example, may omit enabled instances of that action.
type generationAnalysis struct {
	leaves    map[node]node
	domains   map[*p.TemporalDomain]node
	ids       map[generatorKey]int
	binds     map[int]p.Generator
	codeStart int
}

type generatorKey struct{ symbol, domain *r.Symbol }

func newGeneration(c *compiler) *generationAnalysis {
	for _, a := range c.assignments.Assignments() {
		x, y := a.From.Target, a.To.Target
		if x.Kind != s.Constant || a.From.Path != nil {
			return nil
		}
		if y == nil {
			continue
		}
		if a.To.Path != nil || y.Module == nil || y.Kind != s.Definition || y.Arity != 0 || y.Context != nil || c.assignments.Has(y) {
			return nil
		}
		n := node{y.Module, y.ID, nil, nil}.last()
		if n.kind() == s.Set {
			for _, v := range children(n) {
				if v.kind() != s.Literal {
					return nil
				}
			}
		} else if n.kind() != s.Literal {
			return nil
		}
	}
	return &generationAnalysis{
		leaves: make(map[node]node), domains: make(map[*p.TemporalDomain]node),
		ids: make(map[generatorKey]int), binds: make(map[int]p.Generator),
		codeStart: len(c.out.Code),
	}
}

func (g *generationAnalysis) find(n, b node) {
	if n.env != nil {
		return
	}
	switch n.kind() {
	case s.Binary, s.List:
		if n.name() == `\/` {
			for _, child := range children(n) {
				g.find(child, b)
			}
		}
	case s.Quantifier:
		if b.i == 0 && n.name() == `\E` && n.first().next().i == n.last().i {
			g.find(n.last(), n.first())
		}
	case s.Ref, s.Call:
		g.leaves[n] = b
	}
}

// Compare binder identities within each clause, then match the declarations
// across clauses. The names chosen for the two bound variables need not agree.
func (c *compiler) generationKey(n, b node) (generatorKey, int) {
	var no generatorKey
	if n.env != nil {
		return no, 0
	}
	slot := -1
	var domain *r.Symbol
	if b.i != 0 {
		// A parameterless action under a binder applies to all its values.
		if b.first().next().i != b.last().i || b.last().kind() != s.Ref || b.name() == "<<" {
			return no, 0
		}
		domain = c.symbol(b.last())
		if domain == nil || domain.Level != r.Constant || domain.Context != nil || b.last().ref().Env != nil {
			return no, 0
		}
	}
	if n.kind() == s.Call {
		arg := n.last()
		if b.i == 0 || n.first().next().i != arg.i || arg.kind() != s.Ref {
			return no, 0
		}
		sym := c.symbol(arg)
		bound, ok := c.bindings[b.first().key()]
		if !ok || sym == nil || sym.Module != b.m || sym.ID != b.first().i {
			return no, 0
		}
		slot = bound.slot
		n = n.first()
	}
	if n.kind() != s.Ref || n.ref().Env != nil {
		return no, 0
	}
	x := c.symbol(n)
	if x == nil || x.Kind != s.Definition || x.Context != nil || x.Recursive {
		return no, 0
	}
	return generatorKey{x, domain}, slot
}

func (g *generationAnalysis) add(c *compiler, id generatorKey, slot, start int) {
	if c.generation != g {
		return
	}
	if g.ids[id] == 0 {
		g.ids[id] = len(g.ids) + 1
	}
	for pc := start; pc < len(c.out.Flow); pc++ {
		i := c.out.Flow[pc]
		if i.Op == p.Bind && i.A == 0 {
			g.binds[pc] = p.Generator{Group: g.ids[id], Slot: slot}
		}
	}
}

func (g *generationAnalysis) finish(code *p.Program, end int) {
	if len(g.binds) == 0 || len(code.Temporal.Actions) == 0 {
		return
	}
	for _, a := range code.Temporal.Actions {
		if a.Generation == 0 || a.Projection != nil || a.FullNext || a.Disabled != nil || a.OccurrenceOnly || len(a.Changed) != len(code.Variables) {
			return
		}
	}
	for _, i := range code.Code[g.codeStart:] {
		switch i.Op {
		case p.Candidate, p.RandomElement, p.Print, p.PrintValue, p.GetRegister, p.SetRegister, p.Diameter:
			return
		}
	}
	if !completeAssignments(code, end) {
		return
	}
	code.Generators = g.binds
}

// Check the forward control flow once. After the first assignment, a
// path may only finish assigning the row and emit it. Thus observed rows
// cover every RHS that pair evaluation might compare, even on other edges.
// A jump over a nested ENABLED probe keeps its assignments out of this walk.
func completeAssignments(c *p.Program, end int) bool {
	if len(c.Variables) == 0 || len(c.Variables) > 64 {
		return false
	}
	type path struct {
		mask uint64
		seen bool
	}
	paths := make([]path, end-c.Next)
	paths[0].seen = true
	merge := func(pc int, mask uint64) bool {
		if pc < c.Next || pc >= end {
			return false
		}
		t := &paths[pc-c.Next]
		if t.seen && t.mask != mask {
			return false
		}
		*t = path{mask, true}
		return true
	}
	for pc := c.Next; pc < end; pc++ {
		at := paths[pc-c.Next]
		if !at.seen {
			continue
		}
		mask := at.mask
		i := c.Flow[pc]
		switch i.Op {
		case p.Emit:
			if mask != 1<<len(c.Variables)-1 {
				return false
			}
			continue
		case p.Bind:
			bit := uint64(1) << i.A
			if mask&bit != 0 {
				return false
			}
			mask |= bit
		case p.Jump:
			if i.A <= pc || !merge(i.A, mask) {
				return false
			}
			continue
		case p.Split, p.Branch:
			if mask != 0 || i.A <= pc || !merge(i.A, 0) {
				return false
			}
		case p.Guard:
			// CASE without OTHER ends in an unconditional evaluation error.
			if guard := c.Code[i.B]; guard.Op == p.Conditional && guard.A == guard.B {
				continue
			}
			fallthrough
		case p.Each:
			if mask != 0 {
				return false
			}
		case p.Mark, p.Reset:
		default:
			return false
		}
		if !merge(pc+1, mask) {
			return false
		}
	}
	return true
}
