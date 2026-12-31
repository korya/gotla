package optimize

import (
	"slices"

	p "github.com/korya/gotla/internal/program"
)

// A predicate cache lasts only for one source state. An object may be
// retained across states, so its key must include every state dependency.
// Reject undiscovered reads, effects and recursion, even in lazy branches.
type dependencies struct {
	formals    []bool
	outer      int // first slot local to the tracked expression
	action     *actionInputs
	plan       *p.Plan
	object     bool
	filter     bool
	invariant  bool
	indices    []int
	maps       [2]uint64
	inputs     p.ObjectInputs
	projection *p.Projection
	left       int
}

func (d *dependencies) visit(id int, bound []int) bool {
	if d.left <= 0 {
		return false
	}
	d.left--
	c := d.plan.Program
	i := c.Code[id]
	if i.Effect {
		return false
	}
	// A saved argument is safe here only when this arm resets it and
	// its entire definition is a direct read of a bound local.
	if d.action != nil {
		switch i.Op {
		case p.Fixed:
			return d.visit(i.A, bound)
		case p.Save:
			if i.Value != 0 || i.A < d.action.first || i.A >= d.action.end || c.Code[i.B].Op != p.Local {
				return false
			}
		case p.Literal, p.Current, p.Local, p.Apply, p.Not, p.Boolean, p.And, p.Or, p.Add, p.Sub, p.Mul, p.Div, p.Mod, p.Equal, p.NotEqual, p.Less, p.LessEqual, p.Greater, p.GreaterEqual, p.Conditional, p.Forward:
		default:
			return false
		}
	}
	// For a two-key universal, every state read must be an application
	// indexed by one of the original keys. Collect the mappings per key.
	if d.indices != nil {
		if i.Op == p.Current {
			return false
		}
		if i.Op == p.Apply && c.Code[i.A].Op == p.Current && c.Code[i.B].Op == p.Local {
			key := slices.Index(d.indices, c.Code[i.B].A)
			if key < 0 {
				return false
			}
			d.maps[key] |= 1 << c.Code[i.A].A
			return true
		}
	}
	switch i.Op {
	case p.Literal, p.Fixed:
		return true
	case p.Local, p.Field, p.Current, p.After, p.Candidate:
		// Candidate slots change during backtracking. Only powerset filters
		// can snapshot their values before the next alternative.
		if i.Op == p.Candidate && !d.filter {
			return false
		}
		op := i.Op
		if op == p.Field {
			op = p.Local
		}
		if op == p.Local && slices.Contains(bound, i.A) {
			return true
		}
		if op != p.Local && !d.object {
			return op == p.Current
		}
		input := p.Input{Op: op, Slot: i.A}
		keys, count := d.inputs.Keys[:], &d.inputs.Count
		if q := d.projection; q != nil {
			keys, count = q.Inputs[:], &q.Count
		}
		if slices.Contains(keys[:*count], input) {
			return true
		}
		if *count == len(keys) {
			return false
		}
		keys[*count] = input
		*count++
		return true
	case p.Save:
		// The argument expression on the tape belongs to the first call.
		// Recursive entry replaces the formal with the live value. Only
		// enclosing frames may supply an argument before the target resets.
		// A captured application can also depend on a caller's frame.
		// Use it only after the caller has already materialized the result.
		if d.formals != nil && (d.formals[i.A] || i.A < d.outer && c.Code[i.B].Op == p.Apply) {
			if i.A >= d.outer || i.Value != 0 {
				return false
			}
			q := d.projection
			k := p.Input{Op: p.Save, Slot: i.A}
			if slices.Contains(q.Inputs[:q.Count], k) {
				return true
			}
			if q.Count == len(q.Inputs) {
				return false
			}
			q.Inputs[q.Count] = k
			q.Count++
			return true
		}
		// Skipping a computation must not skip an observable outer lazy evaluation.
		if c.Rendering != nil && d.projection != nil && i.A < d.outer {
			switch c.Code[i.B].Op {
			case p.Local, p.Current, p.After, p.Fixed, p.Literal, p.Save:
			default:
				return false
			}
		}
		// Priming a direct lexical local leaves its value unchanged. Other
		// arguments can switch state reads and need the ordinary evaluator.
		if i.Value != 0 && (d.projection == nil || i.Value != 1 || c.Code[i.B].Op != p.Local) {
			return false
		}
		return d.visit(i.B, bound)
	case p.Scope:
		return (!d.object || d.invariant || d.projection != nil) && d.visit(int(i.Value), bound)
	case p.CachedCall:
		// closedLoop already proved that the body depends only on these arguments.
		args := d.plan.Calls[id]
		if !d.object || len(args) == 0 {
			return false
		}
		for _, arg := range args {
			if !d.visit(arg, bound) {
				return false
			}
		}
		return true
	case p.SortSeq:
		// The two elements are bound only while comparing. The sequence
		// and captures still contribute to the enclosing object's key.
		return d.object && i.B >= 0 && d.visit(i.A, bound) &&
			d.visit(i.B, append(bound, int(i.Value), int(i.Value)+1))
	case p.SelectSeq:
		// The filter parameter is in scope only for the predicate. Capture
		// the sequence and all outer reads, even for an empty sequence.
		return d.object && i.B >= 0 && d.visit(i.A, bound) &&
			d.visit(i.B, append(bound, int(i.Value)))
	case p.InSequence:
		test := c.SequenceTests[i.B]
		return d.visit(i.A, bound) && (test.Keys < 0 || d.visit(test.Keys, bound)) &&
			(test.Element < 0 || d.visit(test.Element, bound))
	case p.Not, p.Size, p.IsFiniteSet, p.IsFiniteSeq, p.Forward, p.Boolean, p.InNat, p.InInt, p.Domain, p.Length, p.Head, p.Tail, p.BigUnion, p.Power:
		return d.visit(i.A, bound)
	case p.And, p.Or, p.Set, p.Tuple, p.Record, p.Conditional, p.RecordSpace:
		for _, arg := range c.Args[i.A:i.B] {
			if !d.visit(arg, bound) {
				return false
			}
		}
		return true
	case p.Apply, p.Contains, p.Less, p.LessEqual, p.Greater, p.GreaterEqual, p.Implies, p.Equivalent, p.Equal, p.NotEqual, p.Add, p.Sub, p.Mul, p.Div, p.Mod, p.Union, p.Intersect, p.Difference, p.Product, p.Range, p.Subset, p.FunctionSpace:
		return d.visit(i.A, bound) && d.visit(i.B, bound)
	case p.IndexCall:
		f := &c.Indexed[i.A]
		// Recursive calls, local functions and prepared tables carry state
		// outside the expression tree. Keep their original demand order.
		if f.Recursive || f.Local != 0 || f.Table != 0 || !d.visit(i.B, bound) {
			return false
		}
		// indexed prepares every domain before binding any key component.
		// Negative domain IDs denote the built-in infinite domains.
		for _, g := range f.Groups {
			b := c.Bounds[g]
			if len(b.Slots) > d.left {
				return false
			}
			d.left -= len(b.Slots)
			if b.Domain >= 0 && !d.visit(b.Domain, bound) {
				return false
			}
		}
		for _, g := range f.Groups {
			bound = append(bound, c.Bounds[g].Slots...)
		}
		return d.visit(f.Body, bound)
	case p.ForAll, p.Exists, p.Choose, p.Image, p.Filter, p.Function:
		if i.B <= i.A {
			return false
		}
		for _, g := range c.Args[i.A : i.B-1] {
			b := c.Bounds[g]
			if b.Domain < 0 || !d.visit(b.Domain, bound) || len(b.Slots) > d.left {
				return false
			}
			d.left -= len(b.Slots)
			bound = append(bound, b.Slots...)
		}
		return d.visit(c.Args[i.B-1], bound)
	}
	return false
}

const maxSites = 4096

func (a *analysis) dependencies() {
	// Every pass has a bounded cost per candidate and a program-wide limit.
	a.budget = 64 * len(a.original.Code)
	for id := range a.plan.Program.Code {
		if a.budget <= 0 || id%128 == 0 && a.ctx.Err() != nil {
			return
		}
		i := a.plan.Program.Code[id]
		if i.Effect {
			continue
		}
		switch i.Op {
		case p.Record, p.Function, p.IndexCall, p.Choose, p.Filter:
			limit := 128
			if i.Op == p.Filter {
				c := a.plan.Program
				if i.B-i.A != 2 || c.Code[c.Bounds[c.Args[i.A]].Domain].Op != p.Power {
					continue
				}
				// A relation filter can include several nested quantifiers.
				limit = 256
			}
			if i.Op == p.IndexCall {
				// Only cache calls that construct a collection. Scalar
				// lookups can still qualify an enclosing predicate.
				switch a.plan.Program.Code[a.plan.Program.Indexed[i.A].Body].Op {
				case p.Image, p.Filter, p.Set, p.Tuple, p.Record, p.Function:
				default:
					continue
				}
			}
			if len(a.plan.Objects) >= maxSites {
				continue
			}
			inputs, ok := a.inputs(id, true, limit, 10)
			if !ok || inputs.Count == 0 {
				continue
			}
			a.plan.Objects = append(a.plan.Objects, inputs)
			i.ObjectSlot = uint16(len(a.plan.Objects))
			a.replace(id, i)
		case p.And, p.Or, p.Implies, p.Exists, p.ForAll, p.Scope, p.Equal, p.NotEqual, p.Contains:
			if i.Op == p.Exists {
				a.guards(id, i)
			}
			if len(a.plan.Tests) >= maxSites {
				continue
			}
			inputs, ok := a.inputs(id, false, 384, 8)
			if !ok || inputs.Count > 2 {
				continue
			}
			slots := [2]int{-1, -1}
			for j, k := range inputs.Keys[:inputs.Count] {
				slots[j] = k.Slot
			}
			a.plan.Tests = append(a.plan.Tests, slots)
			i.TestSlot = uint16(len(a.plan.Tests))
			a.replace(id, i)
		}
	}
}

func (a *analysis) inputs(id int, object bool, limit, minimum int) (p.ObjectInputs, bool) {
	start := min(limit, a.budget)
	d := dependencies{plan: a.plan, left: start, object: object}
	d.filter = object && a.plan.Program.Code[id].Op == p.Filter
	ok := d.visit(id, nil)
	used := start - d.left
	a.budget -= used
	return d.inputs, ok && used >= minimum
}

// In a disjunction each arm must have a nonempty prefix independent of
// the final bound variable. Leave evaluation of every prefix lazy.
func (a *analysis) guards(id int, i p.Instr) {
	if i.B-i.A < 3 {
		return
	}
	c := a.plan.Program
	b := c.Bounds[c.Args[i.B-2]]
	if b.Tuple || len(b.Slots) != 1 {
		return
	}
	unwrap := func(id int) p.Instr {
		x := c.Code[id]
		if x.Op == p.Forward {
			return c.Code[x.A]
		}
		return x
	}
	body := c.Args[i.B-1]
	branches := []int{body}
	if x := unwrap(body); x.Op == p.Or {
		branches = c.Args[x.A:x.B]
	}
	if len(branches) == 0 || len(branches) > 8 {
		return
	}
	var arms []p.GuardArm
	for _, branch := range branches {
		x := unwrap(branch)
		if x.Op != p.And {
			return
		}
		parts := c.Args[x.A:x.B]
		n := 0
		for _, part := range parts {
			inputs, ok := a.inputs(part, false, 96, 1)
			if !ok || slices.Contains(inputs.Keys[:inputs.Count], p.Input{Op: p.Local, Slot: b.Slots[0]}) {
				break
			}
			n++
		}
		if n == 0 {
			return
		}
		arms = append(arms, p.GuardArm{Prefix: parts[:n], Tail: parts[n:]})
	}
	if a.plan.Guards == nil {
		a.plan.Guards = make(map[int][]p.GuardArm)
	}
	a.plan.Guards[id] = arms
}

// Spend at most one bitset on the first sufficiently expensive invariant
// with exactly one current-state input. The dependency walk rejects effects,
// recursion and unknown operations even in branches not yet reached.
func (a *analysis) invariantMemo() {
	c := a.plan.Program
	if !c.Composite || c.Effects || len(c.View) != 0 || c.ComputedView != nil || len(c.Symmetry) != 0 {
		return
	}
	a.budget = 32 * len(c.Code)
	for index, r := range c.Invariants {
		if a.budget <= 0 || index%128 == 0 && a.ctx.Err() != nil {
			return
		}
		in, ok := a.inputs(r.Expr, true, 192, 10)
		if ok && in.Count == 1 && in.Keys[0].Op == p.Current {
			a.plan.InvariantMemo = &p.InvariantMemo{Expr: r.Expr, Variable: in.Keys[0].Slot}
			return
		}
	}
}
