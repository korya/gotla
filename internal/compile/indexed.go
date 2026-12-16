package compile

import (
	p "github.com/korya/gotla/internal/program"
	r "github.com/korya/gotla/internal/resolved"
)

type indexFrame struct {
	id    int
	phase mode
}

// Compile the definition once per lexical use. Self applications refer
// back to the open frame. A whole function still requires enumeration.
func (c *compiler) indexed(f, site node, arg int, phase mode, d int) int {
	k := f.key()
	open, active := c.functions[k]
	frame := open.id
	if !active {
		if c.functions == nil {
			c.functions = make(map[key]indexFrame)
		}
		frame = len(c.out.Indexed)
		c.functions[k] = indexFrame{frame, phase}
		c.out.Indexed = append(c.out.Indexed, p.IndexedFunction{})
		first := c.out.Locals
		groups, restore := c.bindGroups(f, f.first(), f.last(), phase, d, arg >= 0)
		body := c.expr(f.last(), phase, d+1)
		restore()
		delete(c.functions, k)
		fn := p.IndexedFunction{Frame: p.Frame{First: first, End: c.out.Locals, Body: body}, Groups: groups}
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
func (c *compiler) keyDomain(f, b node, phase mode, d int) int {
	id := c.elementDomain(b.last(), phase, d)
	if id < 0 || !c.out.Code[id].Effect {
		return id
	}
	if local, ok := c.bindings[b.key()]; ok {
		if local.phase != phase {
			b.unsupported("function domain across state contexts")
		}
		return c.add(b, p.Instr{Op: p.Save, A: local.slot, B: id, Effect: true})
	}
	if f.env != nil || f.m.Levels[f.i] != r.Constant {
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
