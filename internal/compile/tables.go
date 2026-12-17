package compile

import (
	"cmp"
	"slices"

	p "github.com/korya/gotla/internal/program"
	r "github.com/korya/gotla/internal/resolved"
	"github.com/korya/gotla/internal/source"
	s "github.com/korya/gotla/internal/syntax"
)

func (c *compiler) table(f node) int {
	if f.env != nil {
		return 0
	}
	return c.tables[f.key()]
}

// TLC tries finite module constants before checking assumptions. For a
// pure function the attempt is unobservable, so only plan functions that
// can print. Instances and LET expressions belong to their own scopes.
func (c *compiler) prepareFunctions(m *r.Module) {
	output := false
	for _, ref := range m.Refs {
		if x := ref.Target; x != nil && x.Module == nil && (x.Name == "Print" || x.Name == "PrintT") {
			output = true
			break
		}
	}
	if !output {
		return
	}
	var functions []node
	for _, x := range m.Exports {
		if x.Module != m || x.Context != nil || x.Arity != 0 || x.Level != r.Constant {
			continue
		}
		if _, overridden := c.assignments[x]; overridden {
			continue
		}
		f := node{m, x.ID, nil}
		if x.Kind == s.Definition {
			f = f.last()
		}
		if f.kind() == s.Function && !m.RecursiveFunctions[f.i] {
			functions = append(functions, f)
		}
	}
	slices.SortFunc(functions, func(a, b node) int { return cmp.Compare(a.i, b.i) })
	for _, f := range functions {
		if !c.printsTable(f) {
			continue
		}
		id := c.bound(f, predicate, 0, false)
		c.out.Code[id].Effect = true
		fixed := c.add(f, p.Instr{Op: p.Fixed, A: id, B: c.out.Fixed, Effect: true})
		c.out.Fixed++
		c.out.Precompute = append(c.out.Precompute, fixed)
		if c.tables == nil {
			c.tables = make(map[key]int)
		}
		c.tables[f.key()] = fixed
	}
}

// Probe in isolation. An unused definition may contain unsupported syntax
// or an infinite domain. Neither may prevent a valid lookup elsewhere.
func (c *compiler) printsTable(f node) (ok bool) {
	defer func() {
		if v := recover(); v != nil {
			if e, expected := v.(*source.Error); !expected || e.Kind != "unsupported" {
				panic(v)
			}
		}
	}()
	probe := compiler{ctx: c.ctx, slots: c.slots, assignments: c.assignments, budget: c.budget, prior: -1}
	probe.bound(f, predicate, 0, false)
	// Configuration overrides may introduce state reads after resolution.
	for _, i := range probe.out.Code {
		switch i.Op {
		case p.Current, p.After, p.Candidate, p.Probe:
			return false
		}
	}
	return probe.out.Effects
}

// Reuse the existing fixed lookup and dependency paths for small closed
// tables. Only a single ordinary parameter can use the scalar fallback.
func (c *compiler) lookupTable(a node, f functionUse, phase mode, d int) int {
	if f.local != 0 || f.env != nil || f.m.Levels[f.i] != r.Constant || f.m.RecursiveFunctions[f.i] || c.table(f.node) != 0 {
		return 0
	}
	x := c.symbol(a)
	if !cacheable(a, x) {
		return 0
	}
	b := f.first()
	if b.next().i != f.last().i || b.name() == "<<" || b.first().next().i != b.last().i {
		return 0
	}
	if c.literalKeys(b.last(), d, 32) < 0 {
		return 0
	}
	id := c.expr(a, phase, d)
	i := c.out.Code[id]
	if i.Op != p.Fixed || i.Effect || c.out.Code[i.A].Op != p.Function {
		return 0
	}
	fn := c.out.Code[i.A]
	if !c.simpleValue(c.out.Args[fn.B-1], 16) {
		return 0
	}
	return id
}

// Never speculate on a loop, recursive call or large derived collection.
// Nested lookups must themselves have passed the small table checks.
func (c *compiler) simpleValue(id, depth int) bool {
	if depth == 0 {
		return false
	}
	i := c.out.Code[id]
	switch i.Op {
	case p.Literal, p.Local:
		return true
	case p.Fixed:
		return c.simpleValue(i.A, depth-1)
	case p.Apply:
		return i.Value != 0 && c.simpleValue(i.B, depth-1)
	case p.Conditional, p.Set, p.Tuple:
		if i.B-i.A > 64 {
			return false
		}
		for _, a := range c.out.Args[i.A:i.B] {
			if !c.simpleValue(a, depth-1) {
				return false
			}
		}
		return true
	case p.Equal, p.NotEqual, p.Add, p.Sub, p.Div:
		return c.simpleValue(i.A, depth-1) && c.simpleValue(i.B, depth-1)
	}
	return false
}

// Count an upper bound without enumerating ranges or derived sets.
func (c *compiler) literalKeys(n node, d, left int) int {
	n = c.resolve(n, d)
	switch n.kind() {
	case s.Set:
		for k := n.first(); k.i != 0; k = k.next() {
			if k.kind() != s.Literal || left == 0 {
				return -1
			}
			left--
		}
		return left
	case s.Binary:
		if n.name() == `\cup` {
			left = c.literalKeys(n.first(), d+1, left)
			if left >= 0 {
				return c.literalKeys(n.last(), d+1, left)
			}
		}
	}
	return -1
}
