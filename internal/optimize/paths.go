package optimize

import (
	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/value"
)

// Lowering emits operands before their users. Keep the original instruction
// and operand IDs for errors, and attach only the paths proved here.
func (a *analysis) paths() {
	for id := range a.plan.Program.Code {
		if id%256 == 0 && a.ctx.Err() != nil {
			return
		}
		c := a.plan.Program
		i := c.Code[id]
		if i.Effect {
			continue
		}
		switch i.Op {
		case p.Apply:
			table, key := c.Code[i.A], c.Code[i.B]
			switch {
			case table.Op == p.Fixed && key.Op == p.Local:
				i.Path = p.FixedLocal
			case table.Op == p.Current && key.Op == p.Local:
				i.Path = p.CurrentLocal
			case key.Op == p.Literal:
				i.Path = p.LiteralKey
			case table.Op == p.Fixed:
				i.Path = p.FixedKey
			case key.Op == p.Local:
				i.Path = p.LocalKey
			}
		case p.Equal, p.NotEqual:
			x, y := c.Code[i.A], c.Code[i.B]
			switch {
			case x.Op == p.Local && y.Op == p.Local:
				i.Path = p.CompareLocals
			case x.Op == p.Field && y.Op == p.Literal:
				i.Path = p.CompareFieldLiteral
			case x.Op == p.Field && y.Op == p.Local:
				i.Path = p.CompareFieldLocal
			case x.Op == p.Apply && x.Path != p.Generic && y.Op == p.Set && y.A == y.B:
				i.Path = p.CompareLookupEmptySet
			case x.Op == p.Apply && x.Path != p.Generic && y.Op == p.Literal:
				i.Path = p.CompareLookupLiteral
			case y.Op == p.Literal:
				i.Path = p.CompareLiteral
			}
			if i.Path != p.Generic {
				i.Test = p.CompareTest
			}
		case p.Contains:
			x, y := c.Code[i.A], c.Code[i.B]
			if y.Op == p.Set {
				i.Value = literalMask(c, y)
			}
			if (x.Op == p.Literal || x.Op == p.Local) && y.Op == p.Apply && y.Path != p.Generic {
				i.Test = p.LookupMemberTest
			}
			if x.Op == p.CachedCall {
				i.Test = p.CallMemberTest
			}
		case p.CachedCall:
			i.Test = p.CallTest
		case p.And, p.Or:
			i.Test = p.LogicalTest
		case p.Implies:
			i.Test = p.ImplicationTest
		case p.Filter:
			if fieldFilter(c, i) {
				i.Path = p.FilterFields
			} else if a.relationFilter(i) {
				i.Path = p.FilterRelation
			}
		}
		if i != c.Code[id] {
			a.replace(id, i)
		}
	}
}

// A bit represents a complete tagged scalar value. Large or dynamic sets
// still go through the ordinary membership operation.
func literalMask(c *p.Program, set p.Instr) value.Word {
	if set.B-set.A > 64 {
		return 0
	}
	var bits value.Word
	for _, id := range c.Args[set.A:set.B] {
		i := c.Code[id]
		if i.Op != p.Literal || i.Effect || i.Value >= 64 || value.KindOf(i.Value) >= value.Set {
			return 0
		}
		bits |= 1 << i.Value
	}
	return bits
}

// Specialize only a conjunction over fields of the filtered record.
// Other scans keep their ordinary early-exit and binding semantics.
func fieldFilter(c *p.Program, i p.Instr) bool {
	if i.B-i.A != 2 {
		return false
	}
	b := c.Bounds[c.Args[i.A]]
	if b.Tuple || len(b.Slots) != 1 || c.Code[b.Domain].Op == p.Range {
		return false
	}
	body := c.Code[c.Args[i.A+1]]
	if body.Op != p.And || body.B-body.A != 2 || body.Effect {
		return false
	}
	for _, id := range c.Args[body.A:body.B] {
		test := c.Code[id]
		if (test.Path != p.CompareFieldLocal && test.Path != p.CompareFieldLiteral) || c.Code[test.A].A != b.Slots[0] {
			return false
		}
	}
	return true
}

// Recognize {y in D : <<x,y>> in R}. A single row lookup is valid only
// when both x and R are independent of the variable bound by the filter.
func (a *analysis) relationFilter(i p.Instr) bool {
	if i.B-i.A != 2 {
		return false
	}
	c := a.plan.Program
	b := c.Bounds[c.Args[i.A]]
	test := c.Code[c.Args[i.A+1]]
	if c.Mixed(c.Args[i.A+1]) || b.Tuple || len(b.Slots) != 1 || test.Op != p.Contains || test.Effect {
		return false
	}
	pair := c.Code[test.A]
	if pair.Op != p.Tuple || pair.B-pair.A != 2 {
		return false
	}
	x, y := c.Code[c.Args[pair.A]], c.Code[c.Args[pair.A+1]]
	if x.Op != p.Local || y.Op != p.Local || x.A == b.Slots[0] || y.A != b.Slots[0] {
		return false
	}
	inputs, ok := a.inputs(test.B, true, 64, 1)
	for _, key := range inputs.Keys[:inputs.Count] {
		if key.Op == p.Local && key.Slot == b.Slots[0] {
			return false
		}
	}
	return ok
}
