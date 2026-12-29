package compile

import (
	"cmp"
	"slices"

	p "github.com/korya/gotla/internal/program"
	s "github.com/korya/gotla/internal/syntax"
	"github.com/korya/gotla/internal/value"
)

// Test membership inside the call scope when a definition returns a
// symbolic set. Evaluating it as a value would enumerate an infinite set.
func (c *compiler) symbolicCall(n node, depth int) bool {
	if n.kind() != s.Call {
		return false
	}
	op := c.operator(n.first())
	x := op.symbol
	if op.literal != nil || x.Module == nil || x.Kind != s.Definition || x.Recursive || op.captured != nil {
		return false
	}
	body := node{x.Module, x.Module.Unit.Tree.Last(x.ID), op.env, nil}
	return c.domainShape(body, depth+1).symbolic
}

// Only inspect constructors in predicate position. Looking through a
// reference must honor both configuration overrides and INSTANCE bindings.
type domainShape struct {
	node
	op       p.Op
	parts    []domainShape
	symbolic bool
	bound    binding
}

func (c *compiler) domainShape(n node, depth int) domainShape {
	d := domainShape{node: n, op: p.Contains}
	add := func(arg node) {
		part := c.domainShape(c.resolve(arg, depth+1), depth+1)
		d.parts = append(d.parts, part)
		d.symbolic = d.symbolic || part.symbolic
	}
	a := n.first()
	switch n.kind() {
	case s.Literal:
		if c.infiniteDomain(n) {
			d.op, d.symbolic = p.InString, true
		}
	case s.Call:
		if c.sequenceCall(n) {
			d.op, d.symbolic = p.InSequence, true
		}
	case s.FunctionSet:
		d.op = p.FunctionSpace
		add(n.last())
	case s.Record:
		if n.tree().Text(n.tree().Nodes[a.i].Head+1) == ":" {
			d.op = p.RecordSpace
			for f := a; f.i != 0; f = f.next() {
				add(f.first())
			}
		}
	case s.Unary:
		switch n.name() {
		case "UNION":
			// A singleton union denotes the set itself.
			if a.kind() == s.Set && a.first().i != 0 && a.first().next().i == 0 {
				return c.domainShape(c.resolve(a.first(), depth+1), depth+1)
			}
		case "SUBSET":
			d.op = p.Power
			add(a)
		}
	case s.Binary:
		switch op := binary[n.name()]; op {
		case p.Union, p.Difference:
			d.op = op
			add(a)
			add(n.last())
		}
	case s.Filter:
		if a.first().kind() == s.Ref {
			d.op = p.Filter
			add(a.last())
		}
	case s.Ref, s.Qualified:
		if x := c.symbol(n); x != nil {
			if b := c.bindings[key{x.Module, x.ID}]; b.domain != nil {
				d.bound, d.symbolic = b, true
				return d
			}
		}
		if c.infiniteDomain(n) {
			d.op = p.InInt
			if c.symbol(n).Name == "Nat" {
				d.op = p.InNat
			}
			d.symbolic = true
		}
	}
	return d
}

func (c *compiler) symbolicMembership(d domainShape, subset bool, phase mode, depth int) (p.Op, int) {
	// Scalar membership already has a direct integer test.
	if !subset && (d.op == p.InInt || d.op == p.InNat) {
		return d.op, 0
	}
	c.out.Composite = true
	test := c.domain(d, phase, depth, false)
	if subset {
		test = p.DomainTest{Op: p.Power, Parts: []p.DomainTest{test}}
	}
	c.out.DomainTests = append(c.out.DomainTests, test)
	return p.InDomain, len(c.out.DomainTests) - 1
}

func (c *compiler) domain(d domainShape, phase mode, depth int, shared bool) p.DomainTest {
	if b := d.bound; b.domain != nil {
		if phase != b.phase {
			d.unsupported("symbolic domain across state contexts")
		}
		if b.effect {
			c.effects++
		}
		return *b.domain
	}
	if !d.symbolic && d.op != p.FunctionSpace && d.op != p.RecordSpace && d.op != p.Power {
		d.op = p.Contains
		d.parts = nil
	}
	t := p.DomainTest{Op: d.op}
	if d.op == p.InSequence {
		// Retain the specialized sequence test for plain element domains.
		var ok bool
		t.Expr, ok = c.sequenceTest(d.node, false, phase, depth+1)
		if !ok {
			element := c.domainShape(c.resolve(d.last(), depth+1), depth+1)
			t.Parts = []p.DomainTest{c.domain(element, phase, depth+1, shared)}
			return t
		}
		seq := &c.out.SequenceTests[t.Expr]
		if shared && seq.Element >= 0 {
			seq.Element = c.add(d.node, p.Instr{Op: p.Save, A: c.local(), B: seq.Element, Effect: c.out.Code[seq.Element].Effect})
		}
		return t
	}
	if d.op == p.Contains || d.op == p.FunctionSpace {
		operand := d.node
		if d.op == p.FunctionSpace {
			operand = d.first()
		}
		t.Expr, t.Slot = c.expr(operand, phase, depth+1), c.local()
		// LET shares finite operands across demands in the same scope.
		// Each filter still runs separately for every candidate.
		if shared {
			t.Expr = c.add(operand, p.Instr{Op: p.Save, A: t.Slot, B: t.Expr, Effect: c.out.Code[t.Expr].Effect})
		}
	}
	for _, part := range d.parts {
		t.Parts = append(t.Parts, c.domain(part, phase, depth+1, shared))
	}
	switch d.op {
	case p.RecordSpace:
		f := d.first()
		for i := range t.Parts {
			t.Parts[i].Key = value.String(c.intern(f.name()))
			f = f.next()
			t.Order = append(t.Order, i)
		}
		// Prepare operands in source order, then test fields in intern order.
		slices.SortFunc(t.Order, func(i, j int) int { return cmp.Compare(t.Parts[i].Key, t.Parts[j].Key) })
	case p.Filter:
		// The candidate supplies the binding. Never iterate the base set.
		if c.bindings == nil {
			c.bindings = map[key]binding{}
		}
		k := d.first().first().key()
		old, ok := c.bindings[k]
		t.Slot = c.local()
		c.bindings[k] = binding{slot: t.Slot, expr: -1, target: -1}
		t.Expr = c.expr(d.last(), phase, depth+1)
		if ok {
			c.bindings[k] = old
		} else {
			delete(c.bindings, k)
		}
	}
	return t
}
