package compile

import (
	p "github.com/korya/gotla/internal/program"
	s "github.com/korya/gotla/internal/syntax"
)

// An ENABLED expression can occur inside another action. Skip the probe
// during ordinary execution and enter it only when the predicate is used.
func (c *compiler) enabled(n node, phase mode, depth int) int {
	skip := c.emit(p.Instr{Op: p.Jump})
	outer := c.enabling
	c.enabling = true
	a := c.resolve(n.first(), depth)
	if a.kind() == s.Action {
		v := a.last()
		if a.name() == "<<" {
			c.action(a.first(), transition, depth+1)
			same := c.add(v, p.Instr{Op: p.Equal, A: c.expr(v, transition, depth+1), B: c.expr(v, seed, depth+1)})
			c.emit(p.Instr{Op: p.Guard, B: c.add(a, p.Instr{Op: p.Not, A: same})})
		} else {
			// [A]_v also admits the unchanged state.
			stutter := c.emit(p.Instr{Op: p.Split})
			c.action(a.first(), transition, depth+1)
			c.out.Flow[stutter].A = len(c.out.Flow)
		}
	} else {
		c.action(a, transition, depth+1)
	}
	c.emit(p.Instr{Op: p.TestEnabled})
	c.enabling = outer
	c.out.Flow[skip].A = len(c.out.Flow)
	source := p.Current
	if phase == seed {
		source = p.Candidate
	}
	if phase == post {
		source = p.After
	}
	return c.add(n, p.Instr{Op: p.Probe, A: skip + 1, B: int(source)})
}
