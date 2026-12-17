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
