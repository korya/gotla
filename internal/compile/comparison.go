package compile

import (
	p "github.com/korya/gotla/internal/program"
	s "github.com/korya/gotla/internal/syntax"
	"github.com/korya/gotla/internal/value"
)

// Record the few distinctions hidden by expansion before discarding syntax.
// In particular, a reference to a module constant and its inline body can
// otherwise compile to identical instructions.
type comparisonInputs struct {
	hasAlias                       bool
	normalized, tentative, unknown map[int]bool
	sites                          map[int]p.Binding
}

func (c *compiler) rememberSet(operand node, id int) {
	n := ungroup(operand)
	if cacheable(n, c.symbol(n)) {
		if c.normalized == nil {
			c.normalized = map[int]bool{}
		}
		c.normalized[id] = true
	}
}
func (c *compiler) tentativeBind(pc int) {
	if c.tentative == nil {
		c.tentative = map[int]bool{}
	}
	c.tentative[pc] = true
}
func (c *compiler) unknownRead(id int) {
	if c.unknown == nil {
		c.unknown = map[int]bool{}
	}
	c.unknown[id] = true
}
func (c *compiler) bindingSite(pc int, b p.Binding) {
	if c.sites == nil {
		c.sites = map[int]p.Binding{}
	}
	c.sites[pc] = b
}

// The expression tape is topological except for reads of bound slots and
// state variables. Follow their producers on demand. A cycle with no proof,
// an unknown writer or a spent analysis budget all yield unknown origin.
type origins struct {
	*compiler
	facts    *p.Comparisons
	writers  [][]int
	local    []int
	seen     []bool
	repeated []bool
	budget   int
}

var (
	scalarShape   = &p.Shape{}
	textShape     = &p.Shape{Text: true}
	functionShape = &p.Shape{OtherMapping: true}
	tupleShape    = &p.Shape{Tuple: true}
	emptyShape    = &p.Shape{} // no elements, the identity for joins
)

func (c *compiler) comparisons(parent []*p.Shape) {
	code := &c.out
	if !code.Composite {
		return
	}
	// Do not allocate analysis tables for models without a possible mixed pair.
	hasText, hasMapping := c.hasAlias, len(parent) > 0
	for _, i := range code.Code {
		switch i.Op {
		case p.Literal:
			hasText = hasText || value.KindOf(i.Value) == value.Text
		case p.ToString, p.GetRegister:
			hasText = true
		case p.Tuple, p.Record, p.Function, p.Update, p.Override, p.SelectSeq, p.SortSeq, p.Append, p.Concat, p.Tail, p.SubSeq, p.Product, p.Cartesian, p.RecordSpace, p.FunctionSpace:
			hasMapping = true
		}
	}
	if !hasMapping || !hasText && len(parent) == 0 {
		return
	}
	facts := &p.Comparisons{Code: make([]*p.Shape, len(code.Code)), Mixed: make([]bool, len(code.Code)), Flow: c.sites, State: make([]*p.Shape, len(code.Variables))}
	a := origins{compiler: c, facts: facts, writers: make([][]int, len(code.Variables)), local: make([]int, code.Locals),
		seen: make([]bool, len(code.Code)), repeated: make([]bool, len(code.Code)), budget: 32*len(code.Code) + 256}
	for _, b := range code.Bounds {
		if b.Domain >= 0 && !b.Tuple {
			for _, slot := range b.Slots {
				a.local[slot] = b.Domain + 1
			}
		}
	}
	for pc, i := range code.Flow {
		if i.Op != p.Bind || c.tentative[pc] {
			continue
		}
		rhs := code.Code[i.B]
		if rhs.Op == p.Current && rhs.A == i.A {
			continue
		}
		// A union with the old set adds only the other operand's
		// elements. Include every such writer alongside the initial seed.
		writer := i.B
		if rhs.Op == p.Union {
			if x := code.Code[rhs.A]; x.Op == p.Current && x.A == i.A {
				writer = rhs.B
			} else if x := code.Code[rhs.B]; x.Op == p.Current && x.A == i.A {
				writer = rhs.A
			}
		}
		a.writers[i.A] = append(a.writers[i.A], writer)
	}
	// An earlier use of a lazy binding might have normalized its set.
	used := make([]bool, code.Locals)
	for id, i := range code.Code {
		if i.Op == p.Save {
			a.repeated[id] = used[i.A]
			used[i.A] = true
		}
	}
	for slot := range facts.State {
		if slot < len(parent) {
			facts.State[slot] = parent[slot]
		} else {
			facts.State[slot] = a.state(slot, 0)
		}
	}
	for id := range code.Code {
		if id%256 == 0 {
			if err := c.ctx.Err(); err != nil {
				panic(err)
			}
		}
		a.shape(id, 0)
	}
	for id, i := range code.Code {
		get := func(j int) *p.Shape { return facts.Code[j] }
		var left, right *p.Shape
		switch i.Op {
		case p.Equal, p.NotEqual:
			left, right = get(i.A), get(i.B)
		case p.Contains:
			left, right = get(i.A), get(i.B).Member()
			if code.Code[i.B].Op == p.Power {
				left = left.Member()
				right = get(code.Code[i.B].A).Member()
			}
		case p.Subset, p.Intersect, p.Difference, p.Union:
			left, right = get(i.A).Member(), get(i.B).Member()
		case p.Set, p.Image:
			left = get(id).Member()
			right = left
		default:
			continue
		}
		facts.Mixed[id] = p.MayCompare(left, right)
	}
	code.Comparisons = facts
	// Both fairness optimizations bypass pair evaluation. A shared outer
	// mapping tag alone cannot prove equality of nested tuple components.
	if code.Temporal != nil {
		for _, s := range facts.State {
			if p.MayCompare(s, s) {
				for j := range code.Temporal.Actions {
					code.Temporal.Actions[j].FullNext = false
				}
				code.Generators = nil
				break
			}
		}
	}
}

func (a *origins) state(slot, depth int) *p.Shape {
	if slot >= len(a.writers) || depth > 256 {
		return nil
	}
	if s := a.facts.State[slot]; s != nil {
		return s
	}
	src := a.writers[slot]
	if len(src) == 0 {
		return nil
	}
	a.writers[slot] = nil
	s := emptyShape
	for _, id := range src {
		s = a.join(s, a.shape(id, depth+1), 0)
	}
	s = ordered(s, p.Normalized)
	a.facts.State[slot] = s
	return s
}

func ordered(s *p.Shape, order p.SetOrder) *p.Shape {
	if s == nil || s.Order == order || s.Element == nil && s.Order == p.UnknownOrder {
		return s
	}
	copy := *s
	copy.Order = order
	return &copy
}

func (a *origins) join(l, r *p.Shape, depth int) *p.Shape {
	if l == r || r == emptyShape {
		return l
	}
	if l == emptyShape {
		return r
	}
	if l == nil || r == nil || depth > 128 || a.budget <= 0 {
		return nil
	}
	a.budget--
	s := &p.Shape{Tuple: l.Tuple || r.Tuple, OtherMapping: l.OtherMapping || r.OtherMapping, Text: l.Text || r.Text}
	if l.Order == r.Order {
		s.Order = l.Order
	}
	if l.Element != nil && r.Element != nil {
		s.Element = a.join(l.Element, r.Element, depth+1)
	}
	switch {
	case !l.Tuple:
		s.Parts = r.Parts
	case !r.Tuple:
		s.Parts = l.Parts
	case len(l.Parts) == len(r.Parts) && len(l.Parts) <= a.budget:
		a.budget -= len(l.Parts)
		s.Parts = make([]*p.Shape, len(l.Parts))
		for j := range s.Parts {
			s.Parts[j] = a.join(l.Parts[j], r.Parts[j], depth+1)
		}
	}
	return s
}

func (a *origins) shape(id, depth int) *p.Shape {
	if id < 0 || depth > 256 {
		return nil
	}
	if a.seen[id] {
		return a.facts.Code[id]
	}
	a.seen[id] = true
	a.budget--
	if a.budget < 0 {
		return nil
	}
	if id%256 == 0 {
		if err := a.ctx.Err(); err != nil {
			panic(err)
		}
	}
	s := a.infer(id, depth+1)
	if a.normalized[id] {
		s = ordered(s, p.Normalized)
	}
	a.facts.Code[id] = s
	return s
}

func (a *origins) infer(id, depth int) *p.Shape {
	i := a.out.Code[id]
	get := func(j int) *p.Shape { return a.shape(j, depth) }
	args := func() []int { return a.out.Args[i.A:i.B] }
	switch i.Op {
	case p.Literal:
		if value.KindOf(i.Value) == value.Text {
			return textShape
		}
		return scalarShape
	case p.Current, p.After, p.Candidate:
		if a.unknown[id] {
			return nil
		}
		return a.state(i.A, depth)
	case p.Local:
		if domain := a.local[i.A]; domain != 0 {
			return get(domain - 1).Member()
		}
	case p.Save:
		s := get(i.B)
		if a.repeated[id] {
			return ordered(s, p.UnknownOrder)
		}
		return s
	case p.Scope:
		return get(int(i.Value))
	case p.Fixed:
		return ordered(get(i.A), p.Normalized)
	case p.Conditional:
		xs := args()
		s := emptyShape
		for len(xs) > 1 {
			s = a.join(s, get(xs[1]), 0)
			xs = xs[2:]
		}
		if len(xs) == 1 {
			s = a.join(s, get(xs[0]), 0)
		}
		return s
	case p.Tuple:
		s := &p.Shape{Tuple: true, Parts: make([]*p.Shape, len(args()))}
		for j, k := range args() {
			s.Parts[j] = get(k)
		}
		return s
	case p.Record, p.Function, p.Override, p.Update:
		return functionShape
	case p.Apply:
		target, key := a.out.Code[i.A], a.out.Code[i.B]
		if target.Op == p.Record && key.Op == p.Literal {
			for j := target.A; j < target.B; j += 2 {
				k := a.out.Code[a.out.Args[j]]
				if k.Op == p.Literal && k.Value == key.Value {
					return get(a.out.Args[j+1])
				}
			}
		}
	case p.Set:
		s := emptyShape
		for _, k := range args() {
			s = a.join(s, get(k), 0)
		}
		return &p.Shape{Element: s, Order: p.Fresh}
	case p.Image:
		return &p.Shape{Element: get(a.out.Args[i.B-1]), Order: p.Fresh}
	case p.Filter, p.Choose:
		domain := get(a.out.Bounds[a.out.Args[i.A]].Domain)
		if i.Op == p.Choose {
			return domain.Member()
		}
		return ordered(domain, p.Normalized)
	case p.Union:
		return &p.Shape{Element: a.join(get(i.A).Member(), get(i.B).Member(), 0)}
	case p.BigUnion:
		return &p.Shape{Element: get(i.A).Member().Member(), Order: p.Fresh}
	case p.Intersect, p.Difference:
		return get(i.A)
	case p.Power:
		return &p.Shape{Element: get(i.A)}
	case p.Range:
		return &p.Shape{Element: scalarShape}
	case p.Product, p.Cartesian:
		return &p.Shape{Element: tupleShape}
	case p.FunctionSpace, p.RecordSpace:
		return &p.Shape{Element: functionShape}
	case p.ToString:
		return textShape
	case p.SelectSeq, p.SortSeq:
		return tupleShape
	case p.Append, p.Tail, p.SubSeq, p.Concat:
		return &p.Shape{Tuple: true, Text: true}
	case p.Add, p.Sub, p.Mul, p.Div, p.Mod, p.Size, p.Length, p.Equal, p.NotEqual, p.Less, p.LessEqual, p.Greater, p.GreaterEqual, p.Contains, p.Boolean, p.Not, p.And, p.Or, p.Print, p.Probe, p.ForAll, p.Exists:
		return scalarShape
	}
	return nil
}

// Reuse TLC token order without enabling rendering or changing storage.
// Configured values and user imports can introduce strings before the
// root literals. Leave these searches incomplete without ordering proof.
func (c *compiler) lookupRanks(root *s.Unit) {
	f := c.out.Comparisons
	if f == nil {
		return
	}
	needed := false
	for _, b := range f.Flow {
		if b.Membership != 0 {
			needed = true
			break
		}
	}
	for id, i := range c.out.Code {
		switch i.Op {
		case p.Contains, p.Subset, p.Intersect, p.Difference, p.Union:
			needed = needed || f.Mixed[id]
		}
	}
	if !needed {
		return
	}
	// A producer may be in a helper or feed a saved argument. Only
	// choices and images need this view, never all program quantifiers.
	for _, i := range c.out.Code {
		if i.Op != p.Image && i.Op != p.Choose {
			continue
		}
		for _, g := range c.out.Args[i.A : i.B-1] {
			d := c.out.Bounds[g].Domain
			if d < 0 || c.out.Code[d].Op == p.Range {
				continue
			}
			if f.Ordered == nil {
				f.Ordered = make([]p.BoundOrder, len(c.out.Bounds))
			}
			f.Ordered[g] = p.ProbeOrder
			if i.Op == p.Choose || i.Effect {
				f.Ordered[g] = p.ObserveOrder
			}
		}
	}
	if len(c.assignments.Assignments()) > 0 || len(root.Nested) > 0 || len(root.Tree.Companions) > 0 {
		return
	}
	for _, unit := range root.Imports {
		if unit != nil {
			return
		}
	}
	if c.out.Rendering != nil {
		f.Ranks = c.out.Rendering.Ranks
	} else {
		f.Ranks = c.tokenRanks(root)
	}
}
