package compile

import (
	p "github.com/korya/gotla/internal/program"
	r "github.com/korya/gotla/internal/resolved"
	s "github.com/korya/gotla/internal/syntax"
	"github.com/korya/gotla/internal/value"
)

// Operator arguments are compile-time substitutions. Only the expressions
// that supply their value arguments need runtime slots.
type operator struct {
	symbol   *r.Symbol
	env      *r.Instance
	captured map[key]binding
}

func (c *compiler) operator(op node) operator {
	x := op.ref().Target
	env := r.Compose(op.ref().Env, op.env)
	for hops := 0; ; hops++ {
		if x == nil {
			op.unsupported("operator call")
		}
		if hops > 256 {
			op.unsupported("operator substitution limit")
		}
		if b := c.bindings[key{x.Module, x.ID}]; b.operator != nil {
			return *b.operator
		}
		if target := c.assignments[x].Replacement; target != nil && !c.originalDefinition(op, x) {
			x, env = target, target.Context
			continue
		}
		if env == nil || (x.Kind != s.Constant && x.Kind != s.Parameter) {
			break
		}
		sub, ok := env.Substitute(x)
		if !ok {
			break
		}
		arg := root(sub)
		x = c.symbol(arg)
		op = arg
		env = r.Compose(arg.ref().Env, arg.env)
	}
	return operator{symbol: x, env: env}
}

// Invoking a built-in through an operator argument has the same domain
// and effect rules as a direct call.
func (c *compiler) builtin(n node, x *r.Symbol, phase mode, depth int) int {
	a := n.first()
	if x.Name == "IsFiniteSet" {
		return c.finiteness(n, a.next(), phase, depth+1)
	}
	if x.Name == "RandomElement" {
		c.out.Composite = true
		// Do not memoize a call that draws from a set. A closed module
		// constant can still hold one sampled value for the entire check.
		c.effects++
		return c.add(n, p.Instr{Op: p.RandomElement, A: c.expr(a.next(), phase, depth+1)})
	}
	if x.Name == "SubSeq" || x.Name == "SelectSeq" {
		c.out.Composite = true
		seq := c.expr(a.next(), phase, depth+1)
		if x.Name == "SubSeq" {
			lo := c.expr(a.next().next(), phase, depth+1)
			hi := c.expr(n.last(), phase, depth+1)
			return c.list(n, p.SubSeq, []int{seq, lo, hi})
		}
		// TLC 2.19 can invoke a named definition or a lambda here, but not
		// a bare standard operator. An empty sequence never invokes it.
		pred := c.operator(n.last())
		ins := p.Instr{Op: p.SelectSeq, A: seq, B: -1}
		if pred.symbol.Module != nil {
			slot := c.local()
			ins.Value = value.Word(slot)
			arg := c.add(n, p.Instr{Op: p.Local, A: slot})
			ins.B = c.scoped(n.last(), phase, depth+1, false, nil, &predicateCall{pred, arg})
		}
		return c.add(n, ins)
	}
	op := standard[x.Name]
	if op == 0 {
		n.unsupported(x.Name)
	}
	if op == p.Print || op == p.PrintValue {
		c.effects++
		c.out.Effects = true
	} else {
		c.out.Composite = true
	}
	arg := a.next()
	if n.kind() == s.Binary {
		arg = a
	}
	if arg.i == 0 {
		n.unsupported("builtin arity")
	}
	ins := p.Instr{Op: op, A: c.expr(arg, phase, depth+1)}
	if second := arg.next(); second.i != 0 {
		ins.B = c.expr(second, phase, depth+1)
	}
	return c.add(n, ins)
}
