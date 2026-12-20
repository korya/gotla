package optimize

import p "github.com/korya/gotla/internal/program"

// For an existential over i,j the first successful i suffices to generate
// every result if guards never read j and assignments never read i.
// Later i values still need their guards checked for evaluation errors.
func (a *analysis) quantifiedActions() {
	c := a.plan.Program
	if c.Locals < 2 || len(c.Variables) == 0 || len(c.Variables) > 64 || c.Effects || c.PostArgs ||
		len(c.Generators)+len(c.Actions)+len(c.ActionConstraints)+len(c.Constraints)+len(c.Symmetry)+len(c.View) != 0 || c.ComputedView != nil {
		return
	}
	// Most models have no shared two-variable action bound.
	candidate := false
	for j, b := range c.Bounds {
		if j%128 == 0 && a.ctx.Err() != nil {
			return
		}
		if !b.Tuple && len(b.Slots) == 2 {
			candidate = true
			break
		}
	}
	if !candidate {
		return
	}
	// An observer in a different expression could see duplicate emissions.
	for id, x := range c.Code {
		if id%128 == 0 && a.ctx.Err() != nil {
			return
		}
		switch x.Op {
		case p.Print, p.PrintValue, p.RandomElement, p.Diameter, p.GetRegister, p.SetRegister:
			return
		}
	}
	// Follow only the outer disjunction. Reject jumps into any candidate
	// arm, including paths that already have assignments on the stack.
	targets := make([]uint8, len(c.Flow))
	for pc, x := range c.Flow {
		if pc%128 == 0 && a.ctx.Err() != nil {
			return
		}
		switch x.Op {
		case p.Compose:
			return
		case p.Branch, p.Jump, p.Split:
			if x.A < 0 || x.A >= len(targets) {
				return
			}
			if targets[x.A] < 2 {
				targets[x.A]++
			}
		}
	}
	budget := 64 * len(c.Code)
	for pc := c.Next; pc < len(c.Flow) && budget > 0 && len(a.plan.Witnesses) < maxSites; {
		if a.ctx.Err() != nil {
			return
		}
		budget--
		var incoming uint8
		if pc != c.Next {
			incoming = 1
		}
		next := len(c.Flow)
		if c.Flow[pc].Op == p.Split {
			if targets[pc] != incoming {
				return
			}
			incoming = 0
			next = c.Flow[pc].A
			if next <= pc || next > len(c.Flow) {
				return
			}
			pc++
		}
		// A final arm has one incoming Split. Earlier arms begin by
		// fallthrough and must have no other incoming jumps.
		if pc < next && c.Flow[pc].Op == p.Each && targets[pc] == incoming {
			start := min(512, budget)
			var inputs actionInputs
			var q p.Projection
			d := dependencies{plan: a.plan, object: true, projection: &q, action: &inputs, left: start}
			if bind := d.witness(pc, next, targets); bind != 0 {
				if a.plan.Witnesses == nil {
					a.plan.Witnesses = make(map[int]int)
				}
				a.plan.Witnesses[pc] = bind
			}
			budget -= start - d.left
		}
		pc = next
	}
}

type actionInputs struct{ first, end int }

// Inspect named definitions too. Treating Fixed as an opaque constant
// could hide an effect. Do not evaluate even a constant at planning time.
func (d *dependencies) constantRange(id int, root bool) bool {
	if id < 0 || d.left == 0 {
		return false
	}
	d.left--
	i := d.plan.Program.Code[id]
	if i.Effect {
		return false
	}
	switch i.Op {
	case p.Fixed:
		return d.constantRange(i.A, root)
	case p.Range:
		return root && d.constantRange(i.A, false) && d.constantRange(i.B, false)
	case p.Add, p.Sub:
		return !root && d.constantRange(i.A, false) && d.constantRange(i.B, false)
	case p.Literal:
		return !root
	}
	return false
}

func (d *dependencies) independent(id, slot int, update bool) bool {
	c := d.plan.Program
	x := c.Code[id]
	d.projection.Count = 0
	if update && x.Op == p.Update {
		if x.Effect || x.B-x.A != 4 {
			return false
		}
		// Base, key and value. The third operand is the local for @.
		args := c.Args[x.A:x.B]
		if args[2] == slot || !d.visit(args[0], nil) || !d.visit(args[1], nil) || !d.visit(args[3], nil) {
			return false
		}
	} else if !d.visit(id, nil) {
		return false
	}
	for _, v := range d.projection.Inputs[:d.projection.Count] {
		if v.Op != p.Current && (v.Op != p.Local || v.Slot != slot) {
			return false
		}
	}
	return true
}

func (d *dependencies) witness(pc, end int, targets []uint8) int {
	c := d.plan.Program
	b := c.Bounds[c.Flow[pc].A]
	if b.Tuple || len(b.Slots) != 2 || b.Slots[0] == b.Slots[1] || !d.constantRange(b.Domain, true) {
		return 0
	}
	pc++
	if pc < end && c.Flow[pc].Op == p.Reset {
		if targets[pc] != 0 {
			return 0
		}
		d.action.first, d.action.end = c.Flow[pc].A, c.Flow[pc].B
		pc++
	}
	guards := pc
	for pc < end && c.Flow[pc].Op == p.Guard {
		if targets[pc] != 0 || !d.independent(c.Flow[pc].B, b.Slots[0], false) {
			return 0
		}
		pc++
	}
	if guards == pc {
		return 0
	}
	bind := pc
	var assigned uint64
	for pc < end && c.Flow[pc].Op == p.Bind {
		i := c.Flow[pc]
		if targets[pc] != 0 || i.A < 0 || i.A >= len(c.Variables) || assigned&(1<<i.A) != 0 {
			return 0
		}
		if !d.independent(i.B, b.Slots[1], true) {
			return 0
		}
		assigned |= 1 << i.A
		pc++
	}
	if pc-bind != len(c.Variables) || pc >= end {
		return 0
	}
	if c.Flow[pc].Op == p.Jump {
		pc = c.Flow[pc].A
		if pc <= bind || pc >= len(c.Flow) {
			return 0
		}
	}
	if c.Flow[pc].Op != p.Emit {
		return 0
	}
	return bind
}
