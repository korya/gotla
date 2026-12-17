package compile

import (
	p "github.com/korya/gotla/internal/program"
	s "github.com/korya/gotla/internal/syntax"
)

func (c *compiler) sequenceCall(n node) bool {
	if n.kind() != s.Call {
		return false
	}
	op := n.first().ref().Target
	return op != nil && op.Module == nil && op.Name == "Seq" && c.assignments[op].Replacement == nil
}

// Only lower Seq in predicate position. A bound variable still needs an
// enumerable domain, and Seq provides no finite length bound.
func (c *compiler) sequenceTest(rhs node, subset bool, phase mode, depth int) (int, bool) {
	test := p.SequenceTest{Keys: -1, Subset: subset}
	n := rhs
	if !subset {
		switch {
		case rhs.kind() == s.Unary && rhs.name() == "SUBSET":
			test.Subset = true
			n = c.resolve(rhs.first(), depth+1)
		case rhs.kind() == s.FunctionSet:
			n = c.resolve(rhs.last(), depth+1)
		}
	}
	if !c.sequenceCall(n) {
		return 0, false
	}
	var arg node
	for c.sequenceCall(n) {
		test.Depth++
		depth++
		arg = n.last()
		n = c.resolve(arg, depth)
	}
	// A union or record with an infinite member needs a recursive
	// domain test. Decide before emitting the keys or their effects.
	if !c.infiniteDomain(n) && c.domainShape(n, depth+1).symbolic {
		return 0, false
	}
	c.out.Composite = true
	if rhs.kind() == s.FunctionSet {
		test.Keys = c.expr(rhs.first(), phase, depth+1)
	}
	test.Element = c.elementDomain(arg, phase, depth)
	c.out.SequenceTests = append(c.out.SequenceTests, test)
	return len(c.out.SequenceTests) - 1, true
}

func (c *compiler) elementDomain(arg node, phase mode, depth int) int {
	n := c.resolve(arg, depth)
	switch {
	case !c.infiniteDomain(n):
		return c.expr(arg, phase, depth)
	case n.kind() == s.Literal:
		return p.DomainString
	case c.symbol(n).Name == "Nat":
		return p.DomainNat
	default:
		return p.DomainInt
	}
}
