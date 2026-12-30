package optimize

import p "github.com/korya/gotla/internal/program"

// Short expressions often cost less to interpret than to cache. Count
// instructions and binders visited, including repeated argument uses.
const minProjectionWork = 96

// Use a separate allowance so a large projection cannot displace existing
// proofs. A failed walk publishes no inputs, even for untaken branches.
func (a *analysis) projection(id, limit int) (p.Projection, bool) {
	var q p.Projection
	start := min(a.projectionBudget, limit)
	d := dependencies{plan: a.plan, object: true, projection: &q, left: start}
	if a.plan.Program.Rendering != nil {
		c := a.plan.Program
		d.tracked = a
		d.outer = c.Bounds[c.Args[c.Code[id].A]].Slots[0]
	}
	ok := d.visit(id, nil)
	cost := start - d.left
	a.projectionBudget -= cost
	return q, ok && cost >= minProjectionWork && q.Count > 0
}

func (a *analysis) filters() {
	c := a.plan.Program
	// Output elsewhere does not affect a pure set. The projection walk
	// rejects effects in the filter, its domain and every predicate branch.
	if !c.Composite {
		return
	}
	for id, i := range c.Code {
		if a.projectionBudget <= 0 || len(a.plan.FilterInputs)+len(a.plan.InvariantInputs) >= maxSites || id%128 == 0 && a.ctx.Err() != nil {
			return
		}
		if i.Op != p.Filter || i.B-i.A != 2 || i.ObjectSlot != 0 {
			continue
		}
		b := c.Bounds[c.Args[i.A]]
		if b.Tuple || len(b.Slots) != 1 || b.Domain < 0 || c.Code[b.Domain].Op == p.Power {
			continue
		}
		if c.Rendering != nil && c.Code[b.Domain].Op != p.Product {
			continue
		}
		if q, ok := a.projection(id, 512); ok {
			if a.plan.FilterInputs == nil {
				a.plan.FilterInputs = make(map[int]p.Projection)
			}
			a.plan.FilterInputs[id] = q
		}
	}
}

// Whole invariant results can cross successor checks only if the entire
// expression depends on the current row. Split clauses retain their own
// evaluation order, and indexed universals keep the cheaper pair delta.
func (a *analysis) invariantProjection(clause *p.InvariantClause) bool {
	if !a.plan.Program.Composite || clause.Expr != clause.Rule.Expr || clause.Indexed != [2]uint64{} || a.projectionBudget <= 0 {
		return false
	}
	q, ok := a.projection(clause.Expr, 4096)
	if !ok || q.Count < 2 {
		return false
	}
	var reads uint64
	for _, k := range q.Inputs[:q.Count] {
		if k.Op != p.Current || k.Slot >= 64 {
			return false
		}
		reads |= 1 << k.Slot
	}
	if a.plan.InvariantInputs == nil {
		a.plan.InvariantInputs = make(map[int]p.Projection)
	}
	a.plan.InvariantInputs[clause.Expr] = q
	clause.Reads = reads
	return true
}
