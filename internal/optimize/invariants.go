package optimize

import p "github.com/korya/gotla/internal/program"

// Only exact parent states can certify an unchanged invariant. Keep every
// clause in source order, including those whose dependencies are unknown.
func (a *analysis) invariants() {
	c := a.plan.Program
	if c.Effects || len(c.Variables) > 64 || len(c.Symmetry) > 0 || len(c.View) > 0 || c.ComputedView != nil {
		return
	}
	// A single canonical lookup is cheaper than comparing every input.
	if memo := a.plan.InvariantMemo; memo != nil && len(c.Invariants) == 1 && memo.Expr == c.Invariants[0].Expr {
		return
	}
	a.budget = 32 * len(c.Code)
	var clauses []p.InvariantClause
	useful := false
	for _, rule := range c.Invariants {
		ids := []int{rule.Expr}
		if i := c.Code[rule.Expr]; i.Op == p.And {
			ids = c.Args[i.A:i.B]
		}
		for _, id := range ids {
			if a.budget <= 0 || len(clauses) >= maxSites || a.ctx.Err() != nil {
				a.plan.InvariantInputs = nil
				return
			}
			// Use the size threshold to decide whether to track changes at
			// all. Once tracking, even a short membership test may scan
			// a large set, so retain every proven dependency.
			before := a.budget
			clause := a.invariantClause(rule, id)
			if a.invariantProjection(&clause) {
				useful = true
			}
			useful = useful || (clause.Reads != 0 && before-a.budget >= 7)
			clauses = append(clauses, clause)
		}
	}
	if useful {
		a.plan.InvariantClauses = clauses
	}
}

func (a *analysis) invariantClause(rule p.Rule, id int) p.InvariantClause {
	clause := p.InvariantClause{Rule: rule, Expr: id}
	limit := min(512, a.budget)
	d := dependencies{plan: a.plan, left: limit, object: true, invariant: true}
	ok := d.visit(id, nil)
	a.budget -= limit - d.left
	if !ok {
		return clause
	}
	var reads uint64
	for _, k := range d.inputs.Keys[:d.inputs.Count] {
		if k.Op != p.Current {
			return clause
		}
		reads |= 1 << k.Slot
	}
	clause.Reads = reads
	c := a.plan.Program
	i := c.Code[id]
	if !c.Composite || reads == 0 || i.Op != p.ForAll || i.B-i.A != 2 || a.budget <= 0 {
		return clause
	}
	// Keep single-input rules on the ordinary predicate path so whole
	// predicate memoization can answer them without comparing mappings.
	if id == rule.Expr && reads&(reads-1) == 0 {
		return clause
	}
	b := c.Bounds[c.Args[i.A]]
	if b.Tuple || len(b.Slots) != 2 || b.Domain < 0 || c.Code[b.Domain].Op != p.Fixed {
		return clause
	}
	// The visitor appends nested binders. Never allow it to reuse a
	// program-owned backing array beyond the two original slots.
	d.indices = b.Slots
	limit = min(512, a.budget)
	d.left = limit
	if d.visit(c.Args[i.B-1], b.Slots[:len(b.Slots):len(b.Slots)]) && d.maps[0]|d.maps[1] == reads {
		clause.Indexed = d.maps
	}
	a.budget -= limit - d.left
	return clause
}
