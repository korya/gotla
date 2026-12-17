package compile

import (
	p "github.com/korya/gotla/internal/program"
	s "github.com/korya/gotla/internal/syntax"
)

// Recognize existence of a nonempty finite walk, with no length or
// intermediate-node constraints. Only this exact predicate permits
// replacing enumeration of Seq(S) with ordinary reachability.
func (c *compiler) pathQuery(n node, phase mode, depth int) (int, bool) {
	if n.kind() != s.Quantifier || n.name() != `\E` || !singleBinder(n) {
		return 0, false
	}
	b := n.first()
	path, domain := b.first(), ungroup(b.last())
	if domain.kind() != s.Call {
		return 0, false
	}
	terms := pathTerms(n.last())
	var filter node
	switch {
	case c.sequenceCall(domain):
		if len(terms) != 4 || !nonEmptyPath(terms[0], path) {
			return 0, false
		}
		terms = terms[1:]
	default:
		if len(terms) != 2 {
			return 0, false
		}
		x := domain.first().ref().Target
		if x == nil || x.Module == nil || x.Kind != s.Definition || x.Recursive || c.assignments[x].Target != nil {
			return 0, false
		}
		filter = ungroup(node{x.Module, x.Module.Unit.Tree.Last(x.ID), domain.env})
		if filter.kind() != s.Filter || !c.sequenceCall(filter.first().last()) {
			return 0, false
		}
	}
	if !c.pathEndpoint(terms[0], path, false) || !c.pathEndpoint(terms[1], path, true) {
		return 0, false
	}
	before := c.effects
	emit := func(sequence, walk, bound node, d int) int {
		edge := c.pathStep(walk, bound)
		if edge.i == 0 {
			n.unsupported("Seq")
		}
		op := p.DirectedPath
		if edge.first().kind() == s.Set {
			op = p.UndirectedPath
		}
		c.out.Composite = true
		return c.list(n, op, []int{
			c.expr(sequence.last(), phase, d+1), c.expr(edge.last(), phase, d+1),
			c.expr(terms[0].last(), phase, d+1), c.expr(terms[1].last(), phase, d+1),
		})
	}
	var id int
	if filter.i == 0 {
		id = emit(domain, terms[2], path, depth)
	} else {
		id = c.scoped(domain, phase, depth+1, false, func(body node, d int) int {
			f := ungroup(body)
			if f.kind() != s.Filter || !c.sequenceCall(f.first().last()) {
				n.unsupported("Seq")
			}
			inner := f.first().first()
			parts := pathTerms(f.last())
			if inner.kind() != s.Ref || len(parts) != 2 || !nonEmptyPath(parts[0], inner) {
				n.unsupported("Seq")
			}
			return emit(f.first().last(), parts[1], inner, d)
		}, nil)
	}
	if c.effects != before {
		n.unsupported("effects in path query")
	}
	return id, true
}

func singleBinder(q node) bool {
	b := q.first()
	return b.kind() == s.Bound && b.next().i == q.last().i && b.name() != "<<" && b.first().next().i == b.last().i
}

func pathTerms(n node) []node {
	n = ungroup(n)
	if (n.kind() != s.List && n.kind() != s.Binary) || n.name() != `/\` {
		return nil
	}
	var out []node
	for _, v := range children(n) {
		if parts := pathTerms(v); parts != nil {
			out = append(out, parts...)
		} else {
			out = append(out, ungroup(v))
		}
	}
	return out
}

func boundRef(n, b node) bool {
	x := n.ref().Target
	return n.kind() == s.Ref && x != nil && x.Module == b.m && x.ID == b.i
}
func nonEmptyPath(n, b node) bool {
	return n.kind() == s.Binary && (n.name() == "#" || n.name() == "/=") && boundRef(n.first(), b) && n.last().kind() == s.Tuple && n.last().first().i == 0
}
func one(n node) bool { return n.kind() == s.Literal && n.name() == "1" }
func (c *compiler) pathLength(n, b node) bool {
	if n.kind() != s.Call || !boundRef(n.last(), b) {
		return false
	}
	op := n.first().ref().Target
	return op != nil && op.Module == nil && op.Name == "Len" && c.assignments[op].Target == nil
}
func pathIndex(n, b node) bool {
	return n.kind() == s.Index && n.first().next().i == n.last().i && boundRef(n.first(), b)
}
func (c *compiler) pathEndpoint(test, b node, last bool) bool {
	index := test.first()
	if test.kind() != s.Binary || test.name() != "=" || !pathIndex(index, b) || test.last().kind() != s.Ref || boundRef(test.last(), b) {
		return false
	}
	if last {
		return c.pathLength(index.last(), b)
	}
	return one(index.last())
}

// Match every adjacent pair against the same edge set. Resolve both
// binders by identity so shadowed names cannot accidentally match.
func (c *compiler) pathStep(q, b node) node {
	if q.kind() != s.Quantifier || q.name() != `\A` || !singleBinder(q) {
		return node{}
	}
	index := q.first().first()
	span := ungroup(q.first().last())
	hi := ungroup(span.last())
	if span.kind() != s.Binary || span.name() != ".." || !one(span.first()) || hi.kind() != s.Binary || hi.name() != "-" || !one(hi.last()) || !c.pathLength(hi.first(), b) {
		return node{}
	}
	test := ungroup(q.last())
	if test.kind() != s.Binary || test.name() != `\in` {
		return node{}
	}
	edge := test.first()
	if (edge.kind() != s.Set && edge.kind() != s.Tuple) || edge.first().next().i != edge.last().i || !pathIndex(edge.first(), b) || !pathIndex(edge.last(), b) {
		return node{}
	}
	next := edge.last().last()
	if !boundRef(edge.first().last(), index) || next.kind() != s.Binary || next.name() != "+" || !boundRef(next.first(), index) || !one(next.last()) {
		return node{}
	}
	edges := test.last()
	if edges.kind() == s.Select {
		edges = edges.first()
	}
	if edges.kind() != s.Ref || boundRef(edges, index) || boundRef(edges, b) {
		return node{}
	}
	return test
}
