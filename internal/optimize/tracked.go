package optimize

import p "github.com/korya/gotla/internal/program"

// Recursive calls overwrite the original lazy formal with the current
// argument. Operator placeholders follow all value slots.
func (a *analysis) recursiveSlots() []bool {
	c := a.original
	slots := make([]bool, c.Locals)
	for id, i := range c.Code {
		if id%256 == 0 && a.ctx.Err() != nil {
			return nil
		}
		if i.Op == p.Recur {
			f := c.Frames[c.Args[i.A]]
			for k := range i.B - i.A - 1 {
				slots[f.First+k] = true
			}
		}
	}
	return slots
}

// Keep the normal argument reset and recursion limits. Only consider
// helpers whose own body passes the projection walk, including every
// branch. A Recur instruction in that body fails the walk.
func (a *analysis) trackedScopes() {
	c := a.plan.Program
	if c.Locals == 0 {
		return
	}
	formals := a.recursiveSlots()
	if formals == nil {
		return
	}
	// Smaller predicates cost less to repeat than to build a composite key.
	const minScopeWork = 22
	budget := 256 * len(c.Code)
	for id, i := range c.Code {
		if budget <= 0 || len(a.plan.ScopeInputs) >= maxSites || id%128 == 0 && a.ctx.Err() != nil {
			return
		}
		if i.Op != p.Scope && i.Op != p.CachedCall {
			continue
		}
		switch c.Code[i.Value].Op {
		case p.Set, p.Tuple, p.Record, p.Function, p.Filter, p.Image:
			continue
		}
		var q p.Projection
		start := min(budget, 1024)
		d := dependencies{plan: a.plan, object: true, projection: &q, left: start, outer: i.A, formals: formals}
		ok := d.visit(int(i.Value), nil)
		cost := start - d.left
		budget -= cost
		if !ok || q.Count == 0 || cost < minScopeWork {
			continue
		}
		if a.plan.ScopeInputs == nil {
			a.plan.ScopeInputs = make(map[int]p.Projection)
		}
		a.plan.ScopeInputs[id] = q
	}
}
