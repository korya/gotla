package compile

import (
	p "github.com/korya/gotla/internal/program"
	r "github.com/korya/gotla/internal/resolved"
	s "github.com/korya/gotla/internal/syntax"
	"github.com/korya/gotla/internal/value"
)

// A local function has one slot for its whole value, a flag recording
// the first application and one slot per domain. Scope resets all of them.
type functionUse struct {
	node
	local int // first slot plus one, or zero outside a local scope
}

func (c *compiler) bindFunction(k key, f node) {
	entry := c.bindings[k]
	entry.function = &f
	c.bindings[k] = entry
	c.local()
	for b := f.first(); b.i != f.last().i; b = b.next() {
		c.local()
	}
}

func (c *compiler) functionTarget(a node, phase mode, depth int) functionUse {
	f := c.resolve(a, depth)
	if x := c.symbol(f); x != nil {
		if b := c.bindings[key{x.Module, x.ID}]; b.function != nil {
			if b.phase != phase {
				// A primed lookup cannot share the current state's domain.
				return functionUse{node: *b.function}
			}
			return functionUse{*b.function, b.slot + 1}
		}
	}
	return functionUse{node: f}
}

// Nested expansions of a LET definition can have different captured arguments.
type indexKey struct {
	key
	local int
}

type indexFrame struct {
	id    int
	phase mode
}

// Compile the definition once per lexical use. Self applications refer
// back to the open frame. A whole function still requires enumeration.
func (c *compiler) indexed(use functionUse, site node, arg int, phase mode, d int) int {
	f := use.node
	k := indexKey{f.key(), use.local}
	open, active := c.functions[k]
	frame := open.id
	if !active {
		if c.functions == nil {
			c.functions = make(map[indexKey]indexFrame)
		}
		frame = len(c.out.Indexed)
		c.functions[k] = indexFrame{frame, phase}
		c.out.Indexed = append(c.out.Indexed, p.IndexedFunction{})
		first := c.out.Locals
		var lookup *functionUse
		if arg >= 0 {
			lookup = &use
		}
		groups, restore := c.bindGroups(f, f.first(), f.last(), phase, d, lookup)
		body := c.expr(f.last(), phase, d+1)
		restore()
		delete(c.functions, k)
		fn := p.IndexedFunction{Frame: p.Frame{First: first, End: c.out.Locals, Body: body}, Groups: groups,
			Recursive: f.m.RecursiveFunctions[f.i], Table: c.table(f), Local: use.local}
		for _, g := range groups {
			b := c.out.Bounds[g]
			if b.Tuple {
				fn.Width++
			} else {
				fn.Width += len(b.Slots)
			}
		}
		c.out.Indexed[frame] = fn
		if arg < 0 {
			return c.list(f, p.Function, append(groups, body))
		}
	} else if open.phase != phase {
		site.unsupported("recursive function across state contexts")
	} else if arg < 0 {
		site.unsupported("recursive function value")
	}
	return c.add(site, p.Instr{Op: p.IndexCall, A: frame, B: arg})
}

// An effectful domain is evaluated when the function is first demanded.
// A state-dependent module function is constructed afresh on each use.
func (c *compiler) keyDomain(use functionUse, b node, phase mode, d, group int) int {
	f := use.node
	id := c.elementDomain(b.last(), phase, d)
	if id < 0 || !c.out.Code[id].Effect {
		return id
	}
	if use.local != 0 {
		return c.add(b, p.Instr{Op: p.Save, A: use.local + 1 + group, B: id, Effect: true})
	}
	x := f.m.Exports[f.name()]
	if c.table(f) != 0 || f.env != nil || f.m.Levels[f.i] != r.Constant || x == nil || x.ID != f.i {
		return id
	}
	if c.fixedDomains == nil {
		c.fixedDomains = make(map[key]int)
	}
	if old, ok := c.fixedDomains[b.key()]; ok {
		return old
	}
	saved := c.add(b, p.Instr{Op: p.Fixed, A: id, B: c.out.Fixed, Effect: true})
	c.out.Fixed++
	c.fixedDomains[b.key()] = saved
	return saved
}

func (c *compiler) apply(n node, key int, phase mode, depth int) int {
	a := n.first()
	f := c.functionTarget(a, phase, depth+1)
	if f.kind() == s.Function {
		if table := c.lookupTable(a, f, phase, depth+1); table != 0 {
			return c.add(n, p.Instr{Op: p.Apply, A: table, B: key, Value: 1})
		}
		return c.indexed(f, n, key, phase, depth+1)
	}
	if f.kind() == s.Call {
		if k := c.out.Code[key]; k.Op == p.Literal && value.KindOf(k.Value) == value.Text {
			if id, ok := c.configField(f.node, c.out.Strings[k.Value>>2], depth+1); ok {
				return id
			}
		}
		x := f.first().ref().Target
		if x != nil && x.Module != nil && x.Kind == s.Definition && !x.Recursive && c.assignments[x].Replacement == nil {
			t := x.Module.Unit.Tree
			if t.Nodes[t.Last(x.ID)].Kind == s.Function {
				return c.scoped(f.node, phase, depth+1, false, func(body node, d int) int {
					f := c.functionTarget(body, phase, d)
					if f.kind() != s.Function {
						n.unsupported("function result")
					}
					return c.indexed(f, n, key, phase, d)
				}, nil)
			}
		}
	}
	return c.add(n, p.Instr{Op: p.Apply, A: c.expr(a, phase, depth+1), B: key})
}

// A local function forced by an earlier lookup retains the key domain.
// Otherwise DOMAIN requests the entire function, including its effects.
func (c *compiler) functionDomain(n node, phase mode, depth int) int {
	a := n.first()
	whole := c.expr(a, phase, depth+1)
	f := c.functionTarget(a, phase, depth+1)
	if f.local != 0 && f.first().next().i == f.last().i {
		b := f.first()
		if b.name() == "<<" || b.first().next().i == b.last().i {
			dom := c.keyDomain(f, b, phase, depth+1, 0)
			if dom >= 0 {
				return c.add(n, p.Instr{Op: p.LocalDomain, A: whole, B: dom, Value: value.Word(f.local)})
			}
		}
	}
	return c.add(n, p.Instr{Op: p.Domain, A: whole})
}
