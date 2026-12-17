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
	if x.Name == "TLCGet" {
		// TLC gates action composition behind this option. Gotla always
		// enables it, and rejects unsupported uses during lowering.
		key := c.resolve(n.last(), depth+1)
		if key.kind() == s.Literal && key.name() == `"-Dtlc2.tool.impl.Tool.cdot"` {
			return c.add(n, p.Instr{Value: value.String(c.intern("true"))})
		}
	}
	if x.Name == "TLCGet" || x.Name == "TLCSet" {
		// Register writes during exploration can change the successors of
		// an already visited state. Only setup assumptions may use them.
		if !c.assuming && !(c.finishing && x.Name == "TLCGet") {
			n.unsupported(x.Name)
		}
		c.effects++
		c.out.Composite = true
		ins := p.Instr{Op: p.GetRegister, A: c.expr(a.next(), phase, depth+1), Effect: true}
		if x.Name == "TLCSet" {
			ins.Op, ins.B = p.SetRegister, c.expr(n.last(), phase, depth+1)
		}
		return c.add(n, ins)
	}
	if x.Name == "SetToBag" {
		// Bags are functions whose values count the occurrences of each key.
		c.out.Composite = true
		domain := c.expr(n.last(), phase, depth+1)
		group := c.group(domain, []int{c.local()}, false)
		one := c.add(n, p.Instr{Value: value.Int(1)})
		return c.list(n, p.Function, []int{group, one})
	}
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
	// A formal operator can denote an infix standard operator. Its
	// arguments are in call order, unlike the children of a Binary node.
	if x.Arity == 2 && op == 0 {
		switch b := binary[x.Name]; b {
		case p.Add, p.Sub, p.Mul, p.Exp, p.Mod, p.Div,
			p.Less, p.Greater, p.LessEqual, p.GreaterEqual, p.Range, p.Concat, p.Override:
			op = b
		}
	}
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

// Resolve individual fields without fabricating a complete TLC record.
// The native engine runs breadth first with one worker. Deadlock checking
// reflects both the configuration and any command-line override.
func (c *compiler) configField(call node, field string, depth int) (int, bool) {
	if call.kind() != s.Call {
		return 0, false
	}
	x := call.first().ref().Target
	if x == nil || x.Module != nil || x.Name != "TLCGet" || c.assignments[x].Target != nil {
		return 0, false
	}
	key := c.resolve(call.last(), depth+1)
	if c.finishing && key.kind() == s.Literal && key.name() == `"stats"` && field == "diameter" {
		c.effects++
		return c.add(call, p.Instr{Op: p.Diameter, Effect: true}), true
	}
	if key.kind() != s.Literal || key.name() != `"config"` {
		return 0, false
	}
	var v value.Word
	switch field {
	case "mode":
		v = value.String(c.intern("bfs"))
	case "worker":
		v = value.Int(1)
	case "deadlock":
		v = value.Bool(c.out.Deadlock != "")
	default:
		call.unsupported("TLCGet config field " + field)
	}
	return c.add(call, p.Instr{Value: v}), true
}
