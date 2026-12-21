package compile

import (
	p "github.com/korya/gotla/internal/program"
	r "github.com/korya/gotla/internal/resolved"
	s "github.com/korya/gotla/internal/syntax"
)

// A recursive body belongs to one lexical invocation. A supplied callback
// can enter the same definition with entirely different captured locals.
type recursiveFrame struct {
	id        int
	callbacks int
	phase     mode
	env       *r.Instance
}

func (c *compiler) recur(n, first node, x *r.Symbol, frame recursiveFrame, phase mode, env *r.Instance, args []int) int {
	if phase != frame.phase || env != frame.env {
		n.unsupported("recursive operator across contexts")
	}
	body := node{x.Module, x.Module.Unit.Tree.Last(x.ID), env}
	site, definition := n.tree().Nodes[n.i], body.tree().Nodes[body.i]
	if n.m != body.m || site.First < definition.First || site.End > definition.End {
		n.unsupported("mutually recursive operator arguments")
	}
	values := []int{frame.id}
	a := first
	for j, f := range x.Formals {
		if f.Arity != 0 {
			if a.ref().Target != f {
				a.unsupported("changing recursive operator argument")
			}
		} else {
			id := args[j]
			if !mentions(body, f) {
				// Keep positional slots without forcing an unused argument.
				id = c.add(a, p.Instr{Op: p.Literal})
			} else if !c.demanded(body, f, a) && c.out.Code[id].Op != p.Literal {
				a.unsupported("lazy recursive argument")
			}
			values = append(values, id)
		}
		a = a.next()
	}
	return c.list(n, p.Recur, values)
}

func mentions(n node, f *r.Symbol) bool {
	if n.kind() == s.Instance || n.ref().Target == f {
		return true
	}
	for a := n.first(); a.i != 0; a = a.next() {
		if mentions(a, f) {
			return true
		}
	}
	return false
}

// The evaluator installs all recursive values before running the body.
// Only force a changing expression if the next guard reads it first.
// Other operands of a strict comparison have already been read when
// the caller forwards them unchanged.
func (c *compiler) demanded(body node, f *r.Symbol, actual node) bool {
	for body.kind() == s.Group {
		body = body.first()
	}
	if body.kind() != s.If {
		return false
	}
	guard := body.first()
	for guard.kind() == s.Group {
		guard = guard.first()
	}
	if guard.ref().Target == f {
		return true
	}
	if guard.kind() != s.Binary || guard.ref().Target != nil {
		return false
	}
	switch binary[guard.name()] {
	case p.Less, p.LessEqual, p.Greater, p.GreaterEqual, p.Equal, p.NotEqual:
	default:
		return false
	}
	left, right := guard.first(), guard.first().next()
	if c.readsFirst(left, f) {
		return true
	}
	return (actual.ref().Target == f || left.kind() == s.Literal) && c.readsFirst(right, f)
}

func (c *compiler) readsFirst(n node, f *r.Symbol) bool {
	if n.kind() == s.Call {
		op := n.first().ref().Target
		if op == nil || op.Module != nil || op.Name != "Len" || c.assignments[op].Replacement != nil {
			return false
		}
		n = n.first().next()
	}
	return n.kind() == s.Ref && n.ref().Target == f
}
