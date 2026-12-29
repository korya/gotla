package optimize

import (
	"slices"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/value"
)

// Inspect the first step after a single binding. Later guards can depend
// on intervening assignments or effects and must retain their order.
func (a *analysis) actions() {
	c := a.plan.Program
	a.budget = 16 * len(c.Code)
	a.scalarActions()
	for pc, i := range c.Flow {
		if pc%256 == 0 && a.ctx.Err() != nil {
			return
		}
		if i.Op != p.Each || pc+1 >= len(c.Flow) {
			continue
		}
		bound := c.Bounds[i.A]
		if bound.Tuple || len(bound.Slots) != 1 {
			continue
		}
		if next := c.Flow[pc+1]; next.Op == p.Guard {
			if a.subsetGuard(bound, next.B) {
				if a.plan.SubsetGuards == nil {
					a.plan.SubsetGuards = make(map[int]bool)
				}
				a.plan.SubsetGuards[pc] = true
			}
			continue
		}
		if pc+2 >= len(c.Flow) || c.Flow[pc+1].Op != p.Reset || c.Flow[pc+2].Op != p.Split {
			continue
		}
		if table, ok := a.actionTable(pc+2, bound.Slots[0]); ok {
			if a.plan.Actions == nil {
				a.plan.Actions = make(map[int]p.ActionTable)
			}
			a.plan.Actions[pc+2] = table
		}
	}
}

// For r in SUBSET U, each element's membership in A must stay the same
// across all choices of r. Check the entire operand, including union arms.
func (a *analysis) subsetGuard(b p.Bound, id int) bool {
	code := a.plan.Program.Code
	domain, guard := code[b.Domain], code[id]
	if a.original.Mixed(id) || domain.Op != p.Power || domain.Effect || guard.Op != p.Subset || guard.Effect {
		return false
	}
	slot := b.Slots[0]
	if left := code[guard.A]; left.Op != p.Local || left.A != slot {
		return false
	}
	switch code[guard.B].Op {
	case p.Current, p.Fixed, p.Union:
		inputs, ok := a.inputs(guard.B, false, 96, 1)
		return ok && !slices.Contains(inputs.Keys[:inputs.Count], p.Input{Op: p.Local, Slot: slot})
	}
	return false
}

// Each consecutive Split queues one alternative. The fallthrough after
// the last Split is the first arm. Every arm must test the same scalar or
// indexed variable against a distinct literal. A partial table could skip a valid successor.
func (a *analysis) actionTable(start, slot int) (p.ActionTable, bool) {
	c := a.plan.Program
	t := p.ActionTable{Slot: slot, Variable: -1}
	prefix := p.Reset
	if slot == p.ScalarAction {
		prefix = p.Mark
	}
	for pc := start; pc < len(c.Flow); pc++ {
		if pc%256 == 0 && a.ctx.Err() != nil {
			return t, false
		}
		arm := pc
		split := c.Flow[pc].Op == p.Split
		if split {
			arm = c.Flow[pc].A
		}
		if arm < pc || arm >= len(c.Flow)-1 || c.Flow[arm].Op != prefix || c.Flow[arm+1].Op != p.Guard {
			return t, false
		}
		eq := c.Code[c.Flow[arm+1].B]
		if eq.Op != p.Equal || eq.Effect {
			return t, false
		}
		read, label := c.Code[eq.A], c.Code[eq.B]
		if read.Effect || label.Op != p.Literal || label.Effect || value.KindOf(label.Value) != value.Text {
			return t, false
		}
		variable := read.A
		if slot == p.ScalarAction {
			if read.Op != p.Current {
				return t, false
			}
		} else {
			if read.Op != p.Apply || read.Path != p.CurrentLocal || c.Code[read.B].A != slot {
				return t, false
			}
			variable = c.Code[read.A].A
		}
		if t.Variable < 0 {
			t.Variable = variable
			t.Targets = make(map[value.Word]int)
		}
		if variable != t.Variable || t.Targets[label.Value] != 0 {
			return t, false
		}
		t.Targets[label.Value] = arm
		if !split {
			return t, true
		}
	}
	return t, false
}

func (a *analysis) scalarActions() {
	c := a.plan.Program
	if c.Next >= 0 && c.Next < len(c.Flow) && c.Flow[c.Next].Op == p.Split {
		if table, ok := a.actionTable(c.Next, p.ScalarAction); ok {
			a.plan.Actions = map[int]p.ActionTable{c.Next: table}
		}
	}
}
